package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/reviewlaunch"
	"github.com/mattn/go-isatty"
	"golang.org/x/sys/unix"
)

const localCredentialDir = "local"
const reviewerFile = "reviewer.token"
const cliPathFile = "cli-path"

var localReviewer = board.Principal{
	ID: "local-quickstart-reviewer", Role: board.Human, Grants: board.GrantRead | board.GrantRespond,
}

const projectRepository = "argus-foundry/" + brand.Name

func localReviewerToken(cfg config.Config) (string, error) {
	path := filepath.Join(cfg.DataDir, localCredentialDir, reviewerFile)
	file, err := openPrivate(path, unix.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 256))
	if err != nil {
		return "", err
	}
	secret := strings.TrimSpace(string(raw))
	if secret == "" {
		return "", errors.New("local reviewer credential is empty")
	}
	return secret, nil
}

func quickstartCommand(ctx context.Context, args []string, in *os.File, out, errOut io.Writer) error {
	flags := flag.NewFlagSet(brand.Name+" quickstart", flag.ContinueOnError)
	flags.SetOutput(errOut)
	yes := flags.Bool("yes", false, "accept the defaults without prompting")
	no := flags.Bool("no", false, "skip the service offer")
	offerService := flags.Bool("offer-service", false, "offer a macOS service in interactive checkout setup")
	noBrowser := flags.Bool("no-browser", false, "print the review link")
	noDemo := flags.Bool("no-demo", false, "open the project board without creating the demo")
	wantPlugin := flags.Bool("install-plugin", false, "install the Claude Code plugin at user scope")
	fromSkill := flags.Bool("offer-claude-permissions", false, "report when the Claude quickstart skill should ask about board tool permissions")
	dataDir := flags.String("data-dir", "", "data directory")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("quickstart takes no positional arguments")
	}
	if *yes && *no {
		return errors.New("use either --yes or --no")
	}
	agent, err := localAgent()
	if err != nil {
		return err
	}
	dir, err := lifecycleDir(*dataDir, agent)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	project := projectName(cwd)
	if project == "" {
		return errors.New("the current directory needs a project name with letters or digits")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	setup, err := prepareQuickstart(ctx, dir, project, out, !*noDemo)
	if err != nil {
		return err
	}

	cfg := setup.cfg
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	if err := recordCLIPath(cfg, executable); err != nil {
		return fmt.Errorf("record CLI path: %w", err)
	}
	if agent != nil && *offerService {
		installed, _, err := agentInstallation(agent)
		if err != nil {
			return err
		}
		if installed == "" && !*yes && !*no && isatty.IsTerminal(in.Fd()) &&
			confirmYes(in, out, "Keep the board running after login with launchd? [y/N] ") {
			record, err := installLocalService(ctx, agent, cfg, executable)
			if err != nil {
				return fmt.Errorf("could not install the login service: %w", err)
			}
			fmt.Fprintf(out, "Service installed and running under launchd at %s\n", record.Origin)
		}
	}
	binDir := filepath.Dir(executable)
	checkout := filepath.Dir(binDir)
	pluginInstalled := offerClaude(ctx, cfg, checkout, binDir, *wantPlugin, out)
	if pluginInstalled || *fromSkill {
		if err := offerClaudePermission(ctx, in, out, *fromSkill, !*yes); err != nil {
			fmt.Fprintf(errOut, "Could not configure Claude Code board tool permission: %v\n", err)
		}
	}

	fmt.Fprintln(out, "\nNext steps")
	fmt.Fprintf(out, "  Preferences: %s\n", setup.configFile)
	fmt.Fprintln(out, "  Open Getting started to choose your board preferences.")
	binary := shellQuote(executable)
	dirFlag := " --data-dir " + shellQuote(cfg.DataDir)
	fmt.Fprintf(out, "  Status: %s status%s\n", binary, dirFlag)
	fmt.Fprintf(out, "  Stop: %s stop%s\n", binary, dirFlag)
	fmt.Fprintf(out, "  Start: %s start%s\n", binary, dirFlag)
	fmt.Fprintf(out, "  Remove demo: %s demo --reset%s\n", binary, dirFlag)
	fmt.Fprintf(out, "  Logs: %s\n", filepath.Join(cfg.DataDir, serverLogFile))
	codexGuide := filepath.Join(checkout, "docs", "codex.md")
	if file, err := os.Stat(codexGuide); err != nil || !file.Mode().IsRegular() {
		codexGuide = "https://github.com/" + projectRepository + "/blob/main/docs/codex.md"
	}
	fmt.Fprintf(out, "  Codex setup: %s\n", codexGuide)

	link, err := setup.reviewLink(ctx)
	if err != nil {
		return err
	}
	if !*noBrowser && reviewlaunch.Open(ctx, link) {
		fmt.Fprintln(out, "Opened Decide in your browser.")
	} else {
		fmt.Fprintf(out, "Review link: %s\n", link)
		fmt.Fprintln(out, "Open the one-use link within 90 seconds.")
		fmt.Fprintln(out, reviewLinkHelp(cfg.DataDir))
	}
	return nil
}

func recordCLIPath(cfg config.Config, executable string) error {
	root, err := os.OpenRoot(cfg.DataDir)
	if err != nil {
		return err
	}
	defer root.Close()
	return writePrivateFile(root, cliPathFile, ".cli-path-"+strconv.Itoa(os.Getpid()), executable+"\n")
}

func reviewLinkHelp(dir string) string {
	command, open := brand.ReviewCommand, brand.Name+" open"
	if executable, err := os.Executable(); err == nil {
		command = shellQuote(executable) + " " + brand.ReviewArgs
		open = shellQuote(executable) + " open"
	}
	return "For a fresh review link, run from your project\n  " + command + " --data-dir " + shellQuote(dir) +
		"\nTo open Decide in your browser, run from your project\n  " + open + " --data-dir " + shellQuote(dir)
}

type quickstartSetup struct {
	cfg        config.Config
	configFile string
	boardIDs   []int64
	focus      int64
}

func (setup quickstartSetup) reviewLink(ctx context.Context) (string, error) {
	return setup.reviewLinkAt(ctx, false)
}

// reviewLinkAt mints the one-use link. With loopback it points at the server's
// own loopback address instead of the preferred review origin: the Claude
// desktop browser pane blocks subresources of the puma-dev domain, so it needs
// the plain local address. The same server and one-use ticket apply.
func (setup quickstartSetup) reviewLinkAt(ctx context.Context, loopback bool) (string, error) {
	cfg, err := config.LoadFor(setup.cfg.DataDir)
	if err != nil {
		return "", err
	}
	return localReviewLinkAt(ctx, cfg, setup.boardIDs, setup.focus, loopback)
}

func prepareQuickstart(ctx context.Context, dir, project string, out io.Writer, demoEnabled bool) (quickstartSetup, error) {
	var setup quickstartSetup
	lock, err := lockFile(ctx, filepath.Join(dir, "quickstart.lock"), true)
	if err != nil {
		return setup, err
	}
	defer lock.Close()
	cfg, err := config.LoadFor(dir)
	if err != nil {
		return setup, err
	}
	if cfg.Listen != "127.0.0.1" {
		return setup, errors.New("quickstart requires listen_address = 127.0.0.1")
	}
	configPath, err := ensureLocalConfig(cfg)
	if err != nil {
		return setup, err
	}
	fmt.Fprintf(out, "Using data in %s\n", cfg.DataDir)
	s, closeDB, err := openBoardService(ctx, cfg)
	if err != nil {
		return setup, err
	}
	defer closeDB()
	p := projectPrincipal("agent-"+project, project, "default")
	agent, agentReused, err := fileCredential(ctx, cfg, s, "tokens", project+".token", p, true)
	if err != nil {
		return setup, err
	}
	human, reviewerReused, err := fileCredential(ctx, cfg, s, localCredentialDir, reviewerFile, localReviewer, true)
	if err != nil {
		return setup, err
	}
	if agentReused && reviewerReused {
		fmt.Fprintf(out, "Reusing credentials for project %q and the local reviewer.\n", project)
	} else {
		fmt.Fprintf(out, "Project %q and local reviewer are ready.\n", project)
	}
	// An upgrade leaves the old server running; replace it before reusing it.
	if err := restartOlderServer(ctx, cfg.DataDir, out); err != nil {
		return setup, err
	}
	record, started, err := ensureServer(ctx, cfg)
	if err != nil {
		return setup, err
	}
	if started {
		fmt.Fprintf(out, "Server started at %s (PID %d).\n", record.Origin, record.PID)
	} else {
		fmt.Fprintf(out, "Server already running at %s (PID %d).\n", record.Origin, record.PID)
	}
	agentCred, humanCred := board.Bearer(agent), board.Bearer(human)
	active, err := s.PrepareLocalReview(ctx, agentCred, humanCred)
	if err != nil {
		return setup, err
	}
	var ids []int64
	if demoEnabled {
		demo, created, err := s.PrepareDemo(ctx, agentCred, humanCred)
		if err != nil {
			return setup, err
		}
		ids = append(ids, demo.ID)
		if created {
			fmt.Fprintln(out, "Created the demo board with four example items.")
		} else {
			fmt.Fprintln(out, "Reusing the demo board.")
		}
	}
	onboarding, err := s.PrepareOnboarding(ctx, humanCred)
	if err != nil {
		return setup, err
	}
	focus := active.ID
	if demoEnabled {
		focus = onboarding.ID
	}
	ids = append(ids, active.ID, onboarding.ID)
	return quickstartSetup{cfg: cfg, configFile: configPath, boardIDs: ids, focus: focus}, nil
}

func localReviewLink(ctx context.Context, cfg config.Config, ids []int64, focus int64) (string, error) {
	return localReviewLinkAt(ctx, cfg, ids, focus, false)
}

// loopbackOrigin is the address the managed server listens on, spelled
// `localhost` (a name the server accepts as a browser origin) with the real
// port, whatever domain or proxy is configured: the pane must never be sent to
// the domain. A server with its own certificate is reached over https at the
// same loopback name.
func loopbackOrigin(cfg config.Config, record serverRecord) string {
	scheme, port := "http", strconv.Itoa(cfg.Port)
	if origin, err := url.Parse(record.Origin); err == nil && origin.Port() != "" {
		scheme, port = origin.Scheme, origin.Port()
	}
	if cfg.TLSCertFile != "" {
		scheme = "https"
	} else if scheme != "http" && scheme != "https" {
		scheme = "http"
	}
	return scheme + "://" + net.JoinHostPort("localhost", port)
}

func localReviewLinkAt(ctx context.Context, cfg config.Config, ids []int64, focus int64, loopback bool) (string, error) {
	token, err := localReviewerToken(cfg)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("run %s quickstart for local review, or set %sTOKEN to a human credential",
				brand.Name, brand.EnvPrefix())
		}
		return "", err
	}
	record, active, err := managedServer(ctx, cfg.DataDir)
	if err != nil {
		return "", err
	}
	if !active || record.Config != configDigest(cfg) {
		return "", fmt.Errorf("run %s quickstart with the current data directory and preferences", brand.Name)
	}
	s, closeDB, err := openBoardService(ctx, cfg)
	if err != nil {
		return "", err
	}
	defer closeDB()
	origin := cfg.ReviewOrigin()
	if loopback {
		origin = loopbackOrigin(cfg, record)
	}
	return mintLocalReview(ctx, s, record, origin, board.Bearer(token), ids, focus)
}

func mintLocalReview(ctx context.Context, s *board.Service, record serverRecord, publicOrigin string, human board.Credential, ids []int64, focus int64) (string, error) {
	if err := record.request(ctx, http.MethodGet, "/healthz"); err != nil {
		return "", err
	}
	ticket, err := s.MintHumanTicket(ctx, human, "", ids)
	if err != nil {
		return "", err
	}
	origin, err := url.Parse(publicOrigin)
	if err != nil {
		return "", err
	}
	link := reviewURL(*origin, ticket, ids)
	if focus != 0 {
		// Keep the ticket fragment and explicitly focus one of the scoped boards.
		url, err := url.Parse(link)
		if err != nil {
			return "", err
		}
		query := url.Query()
		query.Set("board", strconv.FormatInt(focus, 10))
		url.RawQuery = query.Encode()
		link = url.String()
	}
	return link, nil
}

func ensureLocalConfig(cfg config.Config) (string, error) {
	if path := os.Getenv(brand.EnvPrefix() + "CONFIG"); path != "" {
		return filepath.Abs(path)
	}
	path := cfg.ConfigPath()
	if _, err := os.Stat(path); err == nil {
		return path, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	var encoded bytes.Buffer
	if err := toml.NewEncoder(&encoded).Encode(cfg); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(cfg.DataDir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	err = writePrivateFile(root, filepath.Base(path), ".config-"+strconv.Itoa(os.Getpid()), encoded.String())
	return path, err
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func offerClaude(ctx context.Context, cfg config.Config, checkout, binDir string, requested bool, out io.Writer) bool {
	claude, err := exec.LookPath("claude")
	if err != nil {
		fmt.Fprintln(out, "Claude Code CLI unavailable.")
		return false
	}
	pluginDir := filepath.Join(checkout, "plugin")
	if manifest, err := os.Stat(filepath.Join(pluginDir, ".claude-plugin", "plugin.json")); err == nil && manifest.Mode().IsRegular() {
		prefix := brand.EnvPrefix()
		launch := fmt.Sprintf("PATH=%s:\"$PATH\" %sDATA_DIR=%s %sPORT=%d claude",
			shellQuote(binDir), prefix, shellQuote(cfg.DataDir), prefix, cfg.Port)
		fmt.Fprintf(out, "Try the Claude Code plugin for one session:\n  %s --plugin-dir %s\n", launch, shellQuote(pluginDir))
	}
	pluginID := brand.Name + "@" + brand.Name
	uninstall := "claude plugin uninstall " + pluginID + " --scope user"
	install := []string{"plugin", "install", brand.Name, "--marketplace", projectRepository, "--scope", "user"}
	fmt.Fprintf(out, "Optional persistent Claude Code plugin (user scope):\n  claude %s\n", strings.Join(install, " "))
	fmt.Fprintf(out, "Uninstall: %s\n", uninstall)
	if !requested {
		fmt.Fprintln(out, "For persistent Claude Code installation, rerun quickstart with --install-plugin.")
		return false
	}
	installed, err := claudePluginInstalled(ctx, claude, pluginID, nil)
	if err != nil {
		fmt.Fprintf(out, "Could not check Claude Code plugins: %v. Skipping installation.\n", err)
		return false
	}
	if installed {
		fmt.Fprintln(out, "The Claude Code plugin is already installed.")
	} else {
		receipt, err := checkoutPluginReceipt(binDir)
		if err != nil {
			fmt.Fprintf(out, "Could not record this checkout's Claude Code plugin installation: %v\n", err)
			return false
		}
		cmd := exec.CommandContext(ctx, claude, install...)
		cmd.Stdout, cmd.Stderr = out, out
		if err := cmd.Run(); err != nil {
			if receipt != "" {
				_ = os.Remove(receipt)
			}
			fmt.Fprintf(out, "Claude Code plugin installation failed: %v\n", err)
			return false
		}
		fmt.Fprintln(out, "Claude Code plugin installed.")
	}
	fmt.Fprintln(out, "The installed plugin is available in any project.")
	if installed {
		fmt.Fprintf(out, "  Uninstall (user scope): %s\n", uninstall)
	}
	return true
}

func claudePluginInstalled(ctx context.Context, claude, pluginID string, env []string) (bool, error) {
	cmd := exec.CommandContext(ctx, claude, "plugin", "list", "--json")
	cmd.Env = env
	raw, err := cmd.Output()
	if err != nil {
		return false, err
	}
	var plugins []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &plugins); err != nil {
		return false, err
	}
	for _, plugin := range plugins {
		if plugin.ID == pluginID {
			return true, nil
		}
	}
	return false, nil
}

func demoCommand(ctx context.Context, args []string, out, errOut io.Writer) error {
	flags := flag.NewFlagSet(brand.Name+" demo", flag.ContinueOnError)
	flags.SetOutput(errOut)
	reset := flags.Bool("reset", false, "remove the demo and its items")
	dataDir := flags.String("data-dir", "", "data directory")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if !*reset || flags.NArg() != 0 {
		return errors.New("use demo --reset to remove the example board")
	}
	cfg, err := config.LoadFor(*dataDir)
	if err != nil {
		return err
	}
	token, err := localReviewerToken(cfg)
	if errors.Is(err, os.ErrNotExist) {
		_, err := fmt.Fprintln(out, "No demo board to remove.")
		return err
	}
	if err != nil {
		return err
	}
	s, closeDB, err := openBoardService(ctx, cfg)
	if err != nil {
		return err
	}
	defer closeDB()
	removed, err := s.ResetDemo(ctx, board.Bearer(token))
	if err != nil {
		return err
	}
	if removed {
		fmt.Fprintln(out, "Removed the demo board and its items.")
	} else {
		fmt.Fprintln(out, "No demo board to remove.")
	}
	return nil
}
