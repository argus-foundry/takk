package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/service"
	"github.com/mattn/go-isatty"
	"golang.org/x/sys/unix"
)

const checkoutLauncher = ".quickstart-cli"
const pluginReceiptName = ".quickstart-plugin"

func checkoutPluginReceipt(binDir string) (string, error) {
	target, err := os.Readlink(filepath.Join(binDir, checkoutLauncher))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if target != brand.Name {
		return "", errors.New("invalid quickstart launcher")
	}
	claudeDir, err := claudeConfigDir()
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(binDir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if previous, err := root.ReadFile(pluginReceiptName); err == nil && string(previous) != claudeDir {
		return "", errors.New("this checkout already manages a plugin in a different Claude configuration directory")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := writePrivateFile(root, pluginReceiptName, pluginReceiptName+".tmp", claudeDir); err != nil {
		return "", err
	}
	return filepath.Join(binDir, pluginReceiptName), nil
}

func uninstallCheckoutPlugin(ctx context.Context, binDir string, out io.Writer) error {
	receipt := filepath.Join(binDir, pluginReceiptName)
	raw, err := os.ReadFile(receipt)
	if errors.Is(err, os.ErrNotExist) {
		return manageClaudePermission(ctx, true, nil)
	}
	if err != nil {
		return err
	}
	if !filepath.IsAbs(string(raw)) {
		return errors.New("invalid quickstart plugin receipt")
	}
	claude, err := exec.LookPath("claude")
	if err != nil {
		return errors.New("Claude Code CLI is needed to remove the plugin installed by this checkout")
	}
	env := append(os.Environ(), "CLAUDE_CONFIG_DIR="+string(raw))
	id := brand.Name + "@" + brand.Name
	installed, err := claudePluginInstalled(ctx, claude, id, env)
	if err != nil {
		return fmt.Errorf("check the checkout's Claude Code plugin: %w", err)
	}
	if installed {
		cmd := exec.CommandContext(ctx, claude, "plugin", "uninstall", id, "--scope", "user")
		cmd.Env, cmd.Stdout, cmd.Stderr = env, out, out
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("remove the checkout's Claude Code plugin: %w", err)
		}
	}
	if err := manageClaudePermissionIn(ctx, string(raw), true, nil); err != nil {
		return fmt.Errorf("remove Claude Code board tool permission: %w", err)
	}
	if err := os.Remove(receipt); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func localAgent() (*service.Agent, error) {
	if runtime.GOOS != "darwin" {
		return nil, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	agent := service.NewAgent(home, os.Getuid(), service.RunLaunchctl)
	return &agent, nil
}

func agentInstallation(agent *service.Agent) (dir, binary string, err error) {
	if agent == nil {
		return "", "", nil
	}
	dir, binary, err = agent.Installation()
	if errors.Is(err, os.ErrNotExist) {
		return "", "", nil
	}
	return dir, binary, err
}

func lifecycleDir(explicit string, agent *service.Agent) (string, error) {
	if explicit == "" && os.Getenv(brand.EnvPrefix()+"DATA_DIR") == "" {
		installed, _, err := agentInstallation(agent)
		if err != nil {
			return "", err
		}
		explicit = installed
	}
	return config.DataDir(explicit)
}

func installLocalService(ctx context.Context, agent *service.Agent, cfg config.Config, binary string) (serverRecord, error) {
	if cfg.Listen != "127.0.0.1" {
		return serverRecord{}, errors.New("service installation requires listen_address = 127.0.0.1")
	}
	dir := cfg.DataDir
	if err := os.MkdirAll(dir, 0700); err != nil {
		return serverRecord{}, err
	}
	lock, err := lockFile(ctx, filepath.Join(dir, "quickstart.lock"), true)
	if err != nil {
		return serverRecord{}, err
	}
	defer lock.Close()
	installed, _, err := agentInstallation(agent)
	if err != nil {
		return serverRecord{}, err
	}
	if installed != "" && installed != dir {
		return serverRecord{}, fmt.Errorf("a launchd service is already installed for %s", installed)
	}
	if installed == dir {
		return startAgent(ctx, agent, dir)
	}
	log, err := openPrivate(filepath.Join(dir, service.LogFile), unix.O_WRONLY|unix.O_CREAT|unix.O_APPEND)
	if err != nil {
		return serverRecord{}, err
	}
	log.Close()
	overrides := make(map[string]string)
	for _, name := range []string{"CONFIG", "LISTEN_ADDRESS", "PORT"} {
		key := brand.EnvPrefix() + name
		overrides[key] = os.Getenv(key)
	}
	if key := brand.EnvPrefix() + "CONFIG"; overrides[key] != "" {
		overrides[key], err = filepath.Abs(overrides[key])
		if err != nil {
			return serverRecord{}, err
		}
	}
	if err := agent.Write(binary, dir, overrides); err != nil {
		return serverRecord{}, err
	}
	record, err := startAgent(ctx, agent, dir)
	if err == nil {
		return record, nil
	}
	// Remove the new job before restoring detached operation. A failed
	// bootout leaves launchd in control, so a detached process stays out.
	if stopErr := agent.Stop(ctx); stopErr != nil {
		return serverRecord{}, errors.Join(err, stopErr)
	}
	if removeErr := agent.Remove(); removeErr != nil {
		return serverRecord{}, errors.Join(err, removeErr)
	}
	_, _, restartErr := ensureServer(ctx, cfg)
	return serverRecord{}, errors.Join(err, restartErr)
}

func startAgent(ctx context.Context, agent *service.Agent, dir string) (serverRecord, error) {
	record, active, err := managedServer(ctx, dir)
	if err != nil {
		// At login launchd can own the listener before serve publishes
		// its runtime record. Wait for that job rather than spawning.
		target, lookupErr := agent.Loaded(ctx)
		if target == "" || !errors.Is(err, os.ErrNotExist) {
			return serverRecord{}, errors.Join(err, lookupErr)
		}
		return waitForServer(ctx, dir, nil, nil, true)
	}
	if active && !record.Launchd {
		if err := stopDetached(ctx, dir); err != nil {
			return serverRecord{}, err
		}
	}
	if err := agent.Start(ctx); err != nil {
		return serverRecord{}, err
	}
	return waitForServer(ctx, dir, nil, nil, true)
}

func serviceCommand(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintf(out, "Usage: %s service install|uninstall|start|stop|status [--data-dir DIR]\n", brand.Name)
		return nil
	}
	name := args[0]
	switch name {
	case "install", "uninstall", "start", "stop", "status":
	default:
		return fmt.Errorf("unknown service command %q", name)
	}
	flags := flag.NewFlagSet(brand.Name+" service "+name, flag.ContinueOnError)
	flags.SetOutput(errOut)
	dataDir := flags.String("data-dir", "", "data directory")
	keepServing := false
	if name == "uninstall" {
		flags.BoolVar(&keepServing, "keep-serving", false, "continue running without the login service")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("service %s takes no positional arguments", name)
	}
	agent, err := localAgent()
	if err != nil {
		return err
	}
	if agent == nil {
		fmt.Fprintln(out, "launchd is macOS-only. Use start, stop and status for the detached server.")
		return nil
	}
	dir, err := lifecycleDir(*dataDir, agent)
	if err != nil {
		return err
	}
	if name == "install" {
		cfg, err := config.LoadFor(dir)
		if err != nil {
			return err
		}
		binary, err := os.Executable()
		if err != nil {
			return err
		}
		record, err := installLocalService(ctx, agent, cfg, binary)
		if err == nil {
			fmt.Fprintf(out, "Service installed and running under launchd.\nOpen Decide at %s\n%s\n", record.browserOrigin(dir), reviewLinkHelp(dir))
		}
		return err
	}
	if err := manageInstalledService(ctx, agent, dir, name, out); err != nil {
		return err
	}
	if keepServing {
		return lifecycleCommand(ctx, "start", []string{"--data-dir", dir}, out, errOut)
	}
	return nil
}

func manageInstalledService(ctx context.Context, agent *service.Agent, dir, name string, out io.Writer) error {
	installed, _, err := agentInstallation(agent)
	if err != nil {
		return err
	}
	if installed != dir {
		fmt.Fprintln(out, "No launchd service is installed for this data directory.")
		return nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := lockFile(ctx, filepath.Join(dir, "quickstart.lock"), true)
	if err != nil {
		return err
	}
	defer lock.Close()
	installed, _, err = agentInstallation(agent)
	if err != nil || installed != dir {
		return err
	}
	switch name {
	case "start":
		record, err := startAgent(ctx, agent, dir)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Server is running under launchd.\nOpen Decide at %s\n%s\n", record.browserOrigin(dir), reviewLinkHelp(dir))
	case "status":
		return reportServer(ctx, dir, agent, out)
	case "stop", "uninstall":
		if err := stopAgent(ctx, agent, dir); err != nil {
			return err
		}
		if name == "uninstall" {
			if err := agent.Remove(); err != nil {
				return err
			}
			fmt.Fprintln(out, "LaunchAgent removed.")
		} else {
			fmt.Fprintln(out, "LaunchAgent stopped.")
		}
	}
	return nil
}

func uninstallCommand(ctx context.Context, args []string, in *os.File, out, errOut io.Writer) error {
	flags := flag.NewFlagSet(brand.Name+" uninstall", flag.ContinueOnError)
	flags.SetOutput(errOut)
	dataDir := flags.String("data-dir", "", "data directory")
	deleteData := flags.Bool("delete-data", false, "also delete local board data and configuration")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("uninstall takes no positional arguments")
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	binDir := filepath.Dir(binary)
	launcher := filepath.Join(binDir, checkoutLauncher)
	target, err := os.Readlink(launcher)
	if err != nil || target != brand.Name || filepath.Base(binary) != brand.Name || filepath.Base(binDir) != "bin" {
		return errors.New("run uninstall through uninstall.sh from a checkout installed by quickstart")
	}
	agent, err := localAgent()
	if err != nil {
		return err
	}
	dir, err := lifecycleDir(*dataDir, agent)
	if err != nil {
		return err
	}
	installed, serviceBinary, err := agentInstallation(agent)
	if err != nil {
		return err
	}
	if installed != "" && serviceBinary == binary && installed != dir {
		return fmt.Errorf("the LaunchAgent uses this checkout binary with data in %s. Run uninstall for that data directory", installed)
	}
	if !*deleteData && isatty.IsTerminal(in.Fd()) {
		*deleteData = confirmYes(in, out, fmt.Sprintf("Delete board data and local configuration in %s? [y/N] ", dir))
	}
	lock, err := lockFile(ctx, filepath.Join(dir, "quickstart.lock"), true)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if lock != nil {
		defer lock.Close()
	}
	installed, serviceBinary, err = agentInstallation(agent)
	if err != nil {
		return err
	}
	if installed != "" && serviceBinary == binary && installed != dir {
		return fmt.Errorf("the LaunchAgent uses this checkout binary with data in %s. Run uninstall for that data directory", installed)
	}
	if installed == dir {
		if err := stopAgent(ctx, agent, dir); err != nil {
			return err
		}
		if err := agent.Remove(); err != nil {
			return err
		}
	}
	if err := stopDetached(ctx, dir); err != nil {
		return err
	}
	if err := uninstallCheckoutPlugin(ctx, binDir, out); err != nil {
		return err
	}
	if *deleteData {
		if err := removeLocalData(dir); err != nil {
			return err
		}
		if err := removeMoveBackups(dir, out); err != nil {
			return err
		}
	}
	if err := os.Remove(binary); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(launcher); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fmt.Fprintln(out, "Checkout installation removed.")
	if !*deleteData {
		fmt.Fprintf(out, "Board data and configuration kept in %s.\n", dir)
	}
	return nil
}

func confirmYes(in io.Reader, out io.Writer, prompt string) bool {
	fmt.Fprint(out, prompt)
	answer, _ := bufio.NewReader(in).ReadString('\n')
	answer = strings.TrimSpace(answer)
	return strings.EqualFold(answer, "y") || strings.EqualFold(answer, "yes")
}

func removeLocalData(dir string) error {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	for _, name := range []string{"board.sqlite", "board.sqlite-wal", "board.sqlite-shm", "config.toml",
		"tokens", localCredentialDir, cliPathFile, serverPIDFile, service.LogFile} {
		if err := root.RemoveAll(name); err != nil {
			return err
		}
	}
	return nil
}
