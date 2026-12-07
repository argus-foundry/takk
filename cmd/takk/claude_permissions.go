package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/mattn/go-isatty"
)

const claudeBoardRule = "mcp__plugin_" + brand.Name + "_" + brand.Name + "__*"

// Permission receipts live in the product folder, one per Claude Code
// configuration folder, each with its lock beside it. They do not depend on
// the data directory, because the rule they track is in Claude's settings.
// Before v1.2.2 the receipt and its lock lived in the Claude Code
// configuration folder.
const (
	claudePermissionDir           = "claude-permissions"
	legacyClaudePermissionReceipt = "." + brand.Name + "-mcp-permission"
)

// permissionReceiptName names the receipt for a Claude Code configuration
// folder, which CLAUDE_CONFIG_DIR can move.
func permissionReceiptName(claudeDir string) string {
	sum := sha256.Sum256([]byte(claudeDir))
	return hex.EncodeToString(sum[:8])
}

func offerClaudePermission(ctx context.Context, in *os.File, out io.Writer, fromSkill bool, interactive bool) error {
	return manageClaudePermission(ctx, false, func() string {
		if fromSkill {
			fmt.Fprintln(out, "Board tool permission: awaiting your choice.")
			return ""
		}
		if !interactive || !isatty.IsTerminal(in.Fd()) {
			fmt.Fprintf(out, "To approve only the board MCP tools later, run %s claude-permissions allow.\n", brand.Name)
			return ""
		}
		fmt.Fprintf(out, "Allow Claude Code to use the board MCP tools without asking each time? [Y/n] ")
		answer, err := bufio.NewReader(in).ReadString('\n')
		if err != nil {
			return ""
		}
		switch strings.ToLower(strings.TrimSpace(answer)) {
		case "", "y", "yes":
			return "allow"
		case "n", "no":
			return "decline"
		default:
			return ""
		}
	})
}

func claudePermissionCommand(ctx context.Context, args []string) error {
	if len(args) != 1 || (args[0] != "allow" && args[0] != "decline") {
		return fmt.Errorf("usage: %s claude-permissions allow|decline", brand.Name)
	}
	return manageClaudePermission(ctx, false, func() string { return args[0] })
}

func claudeConfigDir() (string, error) {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".claude")
	}
	return filepath.Abs(dir)
}

func manageClaudePermission(ctx context.Context, remove bool, choose func() string) error {
	dir, err := claudeConfigDir()
	if err != nil {
		return err
	}
	return manageClaudePermissionIn(ctx, dir, remove, choose)
}

func permissionReceiptsDir() (string, error) {
	home, err := config.HomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, claudePermissionDir), nil
}

func manageClaudePermissionIn(ctx context.Context, dir string, remove bool, choose func() string) error {
	receipts, err := permissionReceiptsDir()
	if err != nil {
		return err
	}
	name := permissionReceiptName(dir)
	if remove && !exists(filepath.Join(receipts, name)) && !exists(filepath.Join(dir, legacyClaudePermissionReceipt)) {
		return nil
	}
	if !remove {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(receipts, 0700); err != nil {
		return err
	}
	lock, err := lockFile(ctx, filepath.Join(receipts, name+".lock"), true)
	if err != nil {
		return err
	}
	defer lock.Close()
	root, err := os.OpenRoot(receipts)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := adoptLegacyPermissionReceipt(ctx, root, name, dir); err != nil {
		return err
	}
	receipt, err := root.ReadFile(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(receipt) > 0 {
		if !remove {
			return nil
		}
		if state, _, _ := strings.Cut(string(receipt), "\n"); state == "managed" {
			settings, err := readClaudeSettings(dir)
			if err != nil {
				return err
			}
			if i := slices.Index(settings.allow, claudeBoardRule); i >= 0 {
				if err := settings.writeAllow(slices.Delete(settings.allow, i, i+1)); err != nil {
					return err
				}
			}
		}
		if err := root.Remove(name); err != nil {
			return err
		}
		return root.Remove(name + ".lock")
	}
	if remove {
		return nil
	}
	settings, err := readClaudeSettings(dir)
	if err != nil || slices.Contains(settings.allow, claudeBoardRule) {
		return err
	}
	switch choose() {
	case "decline":
		return writePrivateFile(root, name, ".permission-"+rand.Text(), "declined\n"+dir+"\n")
	case "allow":
		// Reload after the prompt in case settings were edited while waiting.
		settings, err = readClaudeSettings(dir)
		if err != nil || slices.Contains(settings.allow, claudeBoardRule) {
			return err
		}
		if err := writePrivateFile(root, name, ".permission-"+rand.Text(), "managed\n"+dir+"\n"); err != nil {
			return err
		}
		if err := settings.writeAllow(append(settings.allow, claudeBoardRule)); err != nil {
			return errors.Join(err, root.Remove(name))
		}
	}
	return nil
}

// adoptLegacyPermissionReceipt moves a receipt that a CLI older than v1.2.2
// left in the Claude Code configuration folder into the data directory. It
// takes the old lock, which older CLIs still use, and removes the old receipt
// and lock afterwards. A receipt already in the data directory wins.
func adoptLegacyPermissionReceipt(ctx context.Context, receipts *os.Root, name, claudeDir string) error {
	legacy := filepath.Join(claudeDir, legacyClaudePermissionReceipt)
	if _, err := os.Lstat(legacy); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	lock, err := lockFile(ctx, legacy+".lock", true)
	if err != nil {
		return err
	}
	defer lock.Close()
	raw, err := os.ReadFile(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := receipts.Stat(name); errors.Is(err, os.ErrNotExist) && len(raw) > 0 {
		state, _, _ := strings.Cut(string(raw), "\n")
		if err := writePrivateFile(receipts, name, ".permission-"+rand.Text(), state+"\n"+claudeDir+"\n"); err != nil {
			return err
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(legacy); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(legacy + ".lock"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type claudeSettings struct {
	path        string
	document    map[string]json.RawMessage
	permissions map[string]json.RawMessage
	allow       []string
}

func readClaudeSettings(dir string) (claudeSettings, error) {
	settings := claudeSettings{
		path: filepath.Join(dir, "settings.json"), document: make(map[string]json.RawMessage),
		permissions: make(map[string]json.RawMessage), allow: []string{},
	}
	if _, err := os.Lstat(settings.path); errors.Is(err, os.ErrNotExist) {
		return settings, nil
	} else if err != nil {
		return settings, err
	}
	path, err := filepath.EvalSymlinks(settings.path)
	if err != nil {
		return settings, err
	}
	settings.path = path
	raw, err := os.ReadFile(path)
	if err != nil {
		return settings, err
	}
	if json.Unmarshal(raw, &settings.document) != nil || settings.document == nil {
		return settings, errors.New("Claude settings.json must contain a JSON object")
	}
	if permissions, ok := settings.document["permissions"]; ok {
		if json.Unmarshal(permissions, &settings.permissions) != nil || settings.permissions == nil {
			return settings, errors.New("Claude permissions must contain a JSON object")
		}
	}
	if allow, ok := settings.permissions["allow"]; ok {
		if json.Unmarshal(allow, &settings.allow) != nil || settings.allow == nil {
			return settings, errors.New("Claude permissions.allow must contain a JSON string array")
		}
	}
	return settings, nil
}

func (s claudeSettings) writeAllow(allow []string) error {
	s.permissions["allow"], _ = json.Marshal(allow)
	s.document["permissions"], _ = json.Marshal(s.permissions)
	contents, err := json.MarshalIndent(s.document, "", "  ")
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	defer root.Close()
	return writePrivateFile(root, filepath.Base(s.path), ".settings-"+rand.Text(), string(contents)+"\n")
}
