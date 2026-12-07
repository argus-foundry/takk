// Package service manages the per-user launchd job for the local server.
package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/argus-foundry/takk/internal/brand"
)

const LogFile = "server.log"

func Label() string { return "io.argus-foundry." + brand.Name }

type Runner func(context.Context, ...string) ([]byte, error)

func RunLaunchctl(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "/bin/launchctl", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd.CombinedOutput()
}

type Agent struct {
	Path    string
	domains [2]string
	run     Runner
}

func NewAgent(home string, uid int, run Runner) Agent {
	user := strconv.Itoa(uid)
	return Agent{
		Path:    filepath.Join(home, "Library", "LaunchAgents", Label()+".plist"),
		domains: [2]string{"gui/" + user, "user/" + user},
		run:     run,
	}
}

type element struct {
	XMLName  xml.Name
	Text     string    `xml:",chardata"`
	Children []element `xml:",any"`
}

func value(tag, text string, children ...element) element {
	return element{XMLName: xml.Name{Local: tag}, Text: text, Children: children}
}

func (e element) property(key string) element {
	for i := 0; i+1 < len(e.Children); i += 2 {
		if e.Children[i].XMLName.Local == "key" && e.Children[i].Text == key {
			return e.Children[i+1]
		}
	}
	return element{}
}

func (a Agent) Installation() (dir, binary string, err error) {
	raw, err := os.ReadFile(a.Path)
	if err != nil {
		return "", "", err
	}
	var plist element
	if err := xml.Unmarshal(raw, &plist); err != nil {
		return "", "", fmt.Errorf("read LaunchAgent %s: %w", a.Path, err)
	}
	if plist.XMLName.Local == "plist" && len(plist.Children) == 1 {
		dict := plist.Children[0]
		dir := dict.property("EnvironmentVariables").property(brand.EnvPrefix() + "DATA_DIR").Text
		args := dict.property("ProgramArguments").Children
		if dict.property("Label").Text == Label() && filepath.IsAbs(dir) &&
			len(args) == 2 && filepath.IsAbs(args[0].Text) && args[1].Text == "serve" {
			return dir, args[0].Text, nil
		}
	}
	return "", "", fmt.Errorf("cannot identify the installation in %s", a.Path)
}

// Overrides returns the CONFIG, LISTEN_ADDRESS and PORT settings the installed
// plist passes to the server, keyed by their full variable names.
func (a Agent) Overrides() (map[string]string, error) {
	raw, err := os.ReadFile(a.Path)
	if err != nil {
		return nil, err
	}
	var plist element
	if err := xml.Unmarshal(raw, &plist); err != nil {
		return nil, fmt.Errorf("read LaunchAgent %s: %w", a.Path, err)
	}
	if plist.XMLName.Local != "plist" || len(plist.Children) != 1 {
		return nil, fmt.Errorf("cannot identify the installation in %s", a.Path)
	}
	env := plist.Children[0].property("EnvironmentVariables")
	overrides := make(map[string]string)
	for _, name := range []string{"CONFIG", "LISTEN_ADDRESS", "PORT"} {
		key := brand.EnvPrefix() + name
		if setting := env.property(key).Text; setting != "" {
			overrides[key] = setting
		}
	}
	return overrides, nil
}

// Write installs the plist and refuses to overwrite an existing one.
func (a Agent) Write(binary, dir string, overrides map[string]string) error {
	return a.write(binary, dir, overrides, false)
}

// Replace rewrites an installed plist with one rename, so a crash leaves
// either the old or the new file.
func (a Agent) Replace(binary, dir string, overrides map[string]string) error {
	return a.write(binary, dir, overrides, true)
}

func (a Agent) write(binary, dir string, overrides map[string]string, replace bool) error {
	if !filepath.IsAbs(binary) || !filepath.IsAbs(dir) {
		return errors.New("LaunchAgent requires absolute binary and data directory paths")
	}
	prefix := brand.EnvPrefix()
	env := []element{
		value("key", prefix+"DATA_DIR"), value("string", dir),
		value("key", prefix+"LAUNCHD"), value("string", "1"),
	}
	for _, name := range []string{"CONFIG", "LISTEN_ADDRESS", "PORT"} {
		key := prefix + name
		if setting := overrides[key]; setting != "" {
			env = append(env, value("key", key), value("string", setting))
		}
	}
	log := filepath.Join(dir, LogFile)
	plist := value("dict", "",
		value("key", "Label"), value("string", Label()),
		value("key", "ProgramArguments"), value("array", "", value("string", binary), value("string", "serve")),
		value("key", "EnvironmentVariables"), value("dict", "", env...),
		value("key", "RunAtLoad"), value("true", ""),
		value("key", "KeepAlive"), value("true", ""),
		value("key", "StandardOutPath"), value("string", log),
		value("key", "StandardErrorPath"), value("string", log),
	)
	raw, err := xml.MarshalIndent(plist, "  ", "  ")
	if err != nil {
		return err
	}
	raw = selfCloseBooleans(raw)
	folder := filepath.Dir(a.Path)
	if err := os.MkdirAll(folder, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(folder, ".launchagent-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := fmt.Fprintf(file, "%s<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n<plist version=\"1.0\">\n%s\n</plist>\n", xml.Header, raw)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if replace {
		return os.Rename(file.Name(), a.Path)
	}
	// Publish the complete file and keep an existing installation intact.
	return os.Link(file.Name(), a.Path)
}

// selfCloseBooleans rewrites the expanded boolean elements encoding/xml
// produces. launchd's own parser rejects <true></true> and <false></false>
// with "Invalid property list" even though plutil -lint accepts them.
func selfCloseBooleans(raw []byte) []byte {
	raw = bytes.ReplaceAll(raw, []byte("<true></true>"), []byte("<true/>"))
	return bytes.ReplaceAll(raw, []byte("<false></false>"), []byte("<false/>"))
}

func (a Agent) Remove() error {
	if err := os.Remove(a.Path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (a Agent) Loaded(ctx context.Context) (string, error) {
	for _, domain := range a.domains {
		target := domain + "/" + Label()
		output, err := a.run(ctx, "print", target)
		if err == nil {
			return target, nil
		}
		message := strings.ToLower(string(output))
		if !strings.Contains(message, "could not find service") && !strings.Contains(message, "could not find domain") {
			return "", commandError(err, output, "print", target)
		}
	}
	return "", nil
}

func (a Agent) Start(ctx context.Context) error {
	target, err := a.Loaded(ctx)
	if err != nil {
		return err
	}
	if target != "" {
		output, err := a.run(ctx, "kickstart", target)
		return commandError(err, output, "kickstart", target)
	}
	var attempts error
	for _, domain := range a.domains {
		output, err := a.run(ctx, "bootstrap", domain, a.Path)
		if err == nil {
			return nil
		}
		attempts = errors.Join(attempts, commandError(err, output, "bootstrap", domain, a.Path))
		// A simultaneous login can load the GUI agent before bootstrap does.
		if loaded, checkErr := a.Loaded(ctx); loaded != "" || checkErr != nil {
			return checkErr
		}
	}
	return attempts
}

func (a Agent) Stop(ctx context.Context) error {
	target, err := a.Loaded(ctx)
	if err != nil || target == "" {
		return err
	}
	output, err := a.run(ctx, "bootout", target)
	if err != nil {
		if loaded, checkErr := a.Loaded(ctx); loaded == "" && checkErr == nil {
			return nil
		}
	}
	return commandError(err, output, "bootout", target)
}

func commandError(err error, output []byte, args ...string) error {
	if err == nil {
		return nil
	}
	hint := ""
	if len(args) > 0 && args[0] == "bootstrap" {
		hint = "\n" + bootstrapHint()
	}
	return fmt.Errorf("launchctl %s: %w: %s%s", strings.Join(args, " "), err, strings.TrimSpace(string(output)), hint)
}

func bootstrapHint() string {
	return "launchd refused the LaunchAgent. See the reason with: log show --last 5m --predicate 'eventMessage CONTAINS[c] \"" + Label() +
		"\"'. If macOS blocked it, turn this app on under System Settings > General > Login Items & Extensions > Allow in the Background."
}
