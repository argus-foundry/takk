package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
)

type SettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type SettingField struct {
	Key             string          `json:"key"`
	Group           string          `json:"group"`
	Label           string          `json:"label"`
	Description     string          `json:"description"`
	Type            string          `json:"type"`
	Options         []SettingOption `json:"options,omitempty"`
	Default         any             `json:"default"`
	Value           any             `json:"value"`
	RequiresRestart bool            `json:"requires_restart,omitempty"`
	RestartPending  bool            `json:"restart_pending,omitempty"`
	Unavailable     string          `json:"unavailable,omitempty"`
}

type setting struct {
	SettingField
	reset      func(*Config)
	read       func(Config) any
	copy       func(*Config, Config)
	decode     func(*Config, json.RawMessage) error
	apply      func(*Config, map[string]any)
	virtual    bool
	onboarding onboardingSetting
}

type settingValue interface {
	~string | bool | int | []string
}

func field[T settingValue](key, group, label, description string, defaultValue T,
	target func(*Config) *T, validate func(T) error) setting {
	var kind string
	switch any(defaultValue).(type) {
	case bool:
		kind = "boolean"
	case int:
		kind = "integer"
	case []string:
		kind = "list"
	default:
		kind = "text"
	}
	return setting{
		SettingField: SettingField{Key: key, Group: group, Label: label, Description: description, Type: kind, Default: cloneValue(defaultValue)},
		reset:        func(c *Config) { *target(c) = cloneValue(defaultValue) },
		read:         func(c Config) any { return cloneValue(*target(&c)) },
		copy:         func(dest *Config, source Config) { *target(dest) = cloneValue(*target(&source)) },
		decode: func(c *Config, raw json.RawMessage) error {
			var value T
			if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &value) != nil {
				return fmt.Errorf("expected %s", kind)
			}
			if validate != nil {
				if err := validate(value); err != nil {
					return err
				}
			}
			*target(c) = value
			return nil
		},
	}
}

func cloneValue[T settingValue](v T) T {
	if values, ok := any(v).([]string); ok {
		return any(slices.Clone(values)).(T)
	}
	return v
}

func choice(s setting, options ...SettingOption) setting {
	s.Type, s.Options = "choice", options
	decode := s.decode
	s.decode = func(c *Config, raw json.RawMessage) error {
		var selected string
		if json.Unmarshal(raw, &selected) == nil {
			for _, option := range options {
				if option.Value == selected {
					return decode(c, raw)
				}
			}
		}
		return fmt.Errorf("choose one of the available options")
	}
	return s
}

func restart(s setting) setting {
	s.RequiresRestart = true
	return s
}

func boardText(value string) error {
	if len(value) > 128 || strings.ContainsRune(value, 0) {
		return fmt.Errorf("must be at most 128 bytes")
	}
	return nil
}

func atLeast(minimum int) func(int) error {
	return func(value int) error {
		if value < minimum {
			return fmt.Errorf("must be at least %d", minimum)
		}
		return nil
	}
}

const (
	connectionGroup = "Connection"
	boardGroup      = "Board defaults"
	systemGroup     = "Server"
)

var registry = []setting{
	themeSetting(),
	withOnboarding(addressSetting(), onboardingSetting{
		step: "address", question: "Where should your board open?", recommended: "localhost", body: "Choose the URL for your board.",
		reason: "It works immediately with no extra setup.",
	}),
	withOnboarding(choice(field("board.mode", boardGroup, "Default board mode", "Choose how agents find the board for new items.", board.ProjectMode,
		func(c *Config) *board.OwnershipMode { return &c.Board.Mode }, nil),
		SettingOption{"project", "Per repo"}, SettingOption{"session", "Per session"}, SettingOption{"named", "Named boards only"}),
		onboardingSetting{step: "routing", question: board.RoutingQuestion, recommended: "project", reason: "Keep work from the same repo together.",
			// "Allow agents to choose" is not a board mode. It saves Per repo with
			// board overrides on, so an agent that does not choose still has a board.
			options: []SettingOption{{"project", "Per repo"}, {"session", "Per session"}, {"choose", "Allow agents to choose"}},
			summaries: []string{"All agents you start in the same repo (folder) post to the same board.",
				"Give each agent its own board. Recommended if you use workflows with a coordinating agent: add CLAUDE.md rules so only the coordinator posts, and each coordinator gets its own board.",
				"Agents choose the board they use. You can give your agents instructions on how to pick. An agent that does not choose posts to its repo's board, as with Per repo."}}),
	field("board.name", boardGroup, "Default board name", "Used when the default board mode is Named boards only.", "",
		func(c *Config) *string { return &c.Board.Name }, boardText),
	restart(field("board.namespace", boardGroup, "Board namespace", "Selects the namespace used to look up boards and item types.", "default",
		func(c *Config) *string { return &c.Board.Namespace }, boardText)),
	withOnboarding(field("board.allow_override", boardGroup, "Allow board overrides", "Choose whether agents can pick another accessible board or create a named board.", true,
		func(c *Config) *bool { return &c.Board.AllowOverride }, nil),
		onboardingSetting{step: "override", question: "Can agents switch boards?", recommended: "allow", reason: "Agents can separate unrelated work when needed.",
			options:   []SettingOption{{"allow", "Let agents switch boards"}, {"fixed", "Keep agents on their default board"}},
			summaries: []string{"This includes telling them which board to use and letting them select it."}}),
	field("kinds", boardGroup, "Item types", "Comma-separated item types for new boards. Custom types use namespace/name.", []string{"decision", "fyi", "action", "todo"},
		func(c *Config) *[]string { return &c.Kinds }, board.ValidateKindKeys),
	withOnboarding(field("setup.wake", boardGroup, "Wake idle Claude sessions", "Wake an idle Claude session when your answer arrives.", true,
		func(c *Config) *bool { return &c.Setup.Wake }, nil),
		onboardingSetting{step: "wake", question: "Should an answer wake Claude?", recommended: "wake", reason: "Claude can continue when you answer, even if you leave the terminal idle.",
			options:   []SettingOption{{"wake", "Wake Claude"}, {"wait", "Wait until I next chat with the agent"}},
			summaries: []string{"", "The agent stays idle until you send it a message."}}),
	field("hint.turns", boardGroup, "Board reminder: turns", "Remind an agent in Claude Code to consider the board once this many turns in a row start without a message from you. At least 1.", 3,
		func(c *Config) *int { return &c.Hint.Turns }, atLeast(1)),
	field("hint.away_minutes", boardGroup, "Board reminder: minutes away", "That reminder also waits until your last message is older than this many minutes.", 5,
		func(c *Config) *int { return &c.Hint.AwayMinutes }, atLeast(0)),
	withOnboarding(field("setup.desktop_pane", connectionGroup, "Open the board in the Claude desktop app's browser pane",
		"Only affects the Claude desktop app. In that pane Claude can operate the board as you, including answering your decisions. Leave this off to open the board in your own browser, where Claude cannot.", false,
		func(c *Config) *bool { return &c.Setup.DesktopPane }, nil),
		// The card has its own body so the warning above stays in Settings only.
		onboardingSetting{step: "pane", question: "Open the board inside the Claude desktop app?",
			body:      "Only affects the Claude desktop app.",
			options:   []SettingOption{{"pane", "Open in the app's browser pane"}, {"browser", "Open in my own browser"}},
			summaries: []string{"Choose this if you want to see the decision board inside Claude desktop itself.", "This is the default."}}),
	withOnboarding(loginServiceSetting(), onboardingSetting{step: "service", question: "Keep the board running after login?",
		recommended: "yes", reason: "Keep the board available after you log in.",
		options: []SettingOption{{"yes", "Yes, keep it running"}, {"no", "No, I’ll start it myself"}}}),
	restart(field("listen_address", systemGroup, "Listen address", "IP address the server binds to. Any address other than 127.0.0.1 requires TLS.", "127.0.0.1",
		func(c *Config) *string { return &c.Listen }, nil)),
	restart(field("port", systemGroup, "Port", "TCP port for the server, between 1 and 65535.", 7337,
		func(c *Config) *int { return &c.Port }, nil)),
	field("event_retention", systemGroup, "Event retention", "How many board events to keep for replay. Enter 0 to use the default.", 10000,
		func(c *Config) *int { return &c.EventRetention }, nil),
	field("update_check", systemGroup, "Check for new releases", "Ask GitHub once a day whether a newer release exists, and show a notice. The request carries nothing about you or your boards.", true,
		func(c *Config) *bool { return &c.UpdateCheck }, nil),
	restart(field("tls_cert_file", systemGroup, "TLS certificate file", "Server path to the PEM certificate. Set this together with the key file.", "",
		func(c *Config) *string { return &c.TLSCertFile }, nil)),
	restart(field("tls_key_file", systemGroup, "TLS key file", "Server path to the PEM private key. Set this together with the certificate file.", "",
		func(c *Config) *string { return &c.TLSKeyFile }, nil)),
}

func addressSetting() setting {
	s := choice(field("setup.address", connectionGroup, "Board address",
		"Choose where to open the board. The domain uses puma-dev and activates after setup passes.", "localhost",
		func(c *Config) *string { return &c.Setup.Address }, nil),
		SettingOption{"localhost", "Lazy localhost"}, SettingOption{"domain", "Sexy domain"})
	s.apply = func(c *Config, changes map[string]any) {
		c.Setup.DomainOrigin = ""
		changes["setup.domain_origin"] = ""
	}
	return s
}

func loginServiceSetting() setting {
	s := field("keep_running", connectionGroup, "Keep running after login", "Use the macOS login service to start the board when you sign in.", false,
		func(c *Config) *bool { return &c.KeepRunning }, nil)
	s.virtual = true
	return s
}

// SettingFields describes saved values and which restart-only settings differ
// from the effective server configuration.
func SettingFields(saved, running Config) []SettingField {
	fields := make([]SettingField, 0, len(registry))
	for _, setting := range registry {
		field := setting.SettingField
		field.Value = setting.read(saved)
		field.RestartPending = field.RequiresRestart && !reflect.DeepEqual(field.Value, setting.read(running))
		if field.Key == "setup.address" {
			field.Description = "Use " + running.LocalURL() + " or https://" + brand.DomainHost + " after puma-dev setup."
		}
		fields = append(fields, field)
	}
	return fields
}

// ChangeSettings decodes and validates the complete candidate before applying
// hooks. The resulting map contains only the TOML keys that changed.
func ChangeSettings(current Config, updates map[string]json.RawMessage) (Config, map[string]any, error) {
	remaining := maps.Clone(updates)
	next := current
	changes := make(map[string]any)
	for _, setting := range registry {
		raw, ok := remaining[setting.Key]
		if !ok {
			continue
		}
		delete(remaining, setting.Key)
		if err := setting.decode(&next, raw); err != nil {
			return current, nil, fmt.Errorf("%w: %s: %v", board.ErrInvalid, setting.Label, err)
		}
		value := setting.read(next)
		if reflect.DeepEqual(value, setting.read(current)) {
			continue
		}
		if !setting.virtual {
			changes[setting.Key] = value
		}
		if setting.apply != nil {
			setting.apply(&next, changes)
		}
	}
	if len(remaining) != 0 {
		return current, nil, fmt.Errorf("%w: unknown setting", board.ErrInvalid)
	}
	if err := next.validate(); err != nil {
		return current, nil, fmt.Errorf("%w: %v", board.ErrInvalid, err)
	}
	return next, changes, nil
}

func LiveSettings(running, saved Config) Config {
	for _, setting := range registry {
		if !setting.RequiresRestart {
			setting.copy(&running, saved)
		}
	}
	running.Setup.DomainOrigin = saved.Setup.DomainOrigin
	return running
}
