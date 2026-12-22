// Package embed hosts the board service inside a Go application.
package embed

import (
	"context"
	"log/slog"
	"path/filepath"
	"runtime/debug"

	"github.com/argus-foundry/takk/internal/api"
	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/server"
)

// ErrInvalid marks invalid input. Wrap host settings validation errors with it
// to return HTTP 400 with the error message.
var ErrInvalid = board.ErrInvalid

// Version defaults to the module version, or "dev" for a local build. Set
// github.com/argus-foundry/takk/embed.Version with the linker's -X flag to
// override it at build time.
var Version string

func init() {
	if Version != "" {
		return
	}
	Version = "dev"
	const module = "github.com/argus-foundry/takk"
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	if info.Main.Path == module {
		Version = moduleVersion(&info.Main)
		return
	}
	for _, dep := range info.Deps {
		if dep.Path == module {
			Version = moduleVersion(dep)
			return
		}
	}
}

func moduleVersion(module *debug.Module) string {
	if module.Replace != nil {
		module = module.Replace
	}
	if module.Version == "" || module.Version == "(devel)" {
		return "dev"
	}
	return module.Version
}

// VersionHeader identifies the build in GET /healthz responses.
const VersionHeader = server.VersionHeader

type (
	Server           = server.Server
	Settings         = board.Settings
	OwnershipMode    = board.OwnershipMode
	BootstrapOptions = board.BootstrapOptions
	BootstrapResult  = board.BootstrapResult

	// SettingField describes one field on the Settings page. Type is
	// "text", "boolean", "integer", "list" or "choice"; choices use Options.
	SettingField  = config.SettingField
	SettingOption = config.SettingOption
	// HostSettings adds host-owned fields to the Settings page. Every field
	// key must start with HostSettingPrefix.
	HostSettings     = server.HostSettings
	HostSettingsView = server.HostSettingsView
)

// HostSettingPrefix starts every host-owned setting key.
const HostSettingPrefix = server.HostKeyPrefix

// SettingsPage enables the board's own Settings page on the embedded handler.
type SettingsPage struct {
	// Owner is the human principal who can view and change settings,
	// normally the HumanID passed to Bootstrap.
	Owner string
	// Host optionally adds host-owned fields after the board's fields.
	Host HostSettings
}

// TaskBoards groups an embedding host's task boards in Decide. Kind is the
// host's task kind, a namespaced custom kind key such as "host/task". Items
// of that kind appear read-only in a Tasks tab. A board whose external key is
// ExternalKeyPrefix followed by a positive integer without leading zeros,
// such as "host:task:12", appears in a flat Tasks group after the team
// boards. ExternalKeyPrefix is 1 to 64 printable non-space ASCII characters
// and must not end with a digit.
type TaskBoards struct {
	Kind              string
	ExternalKeyPrefix string
}

const (
	ProjectMode = board.ProjectMode
	SessionMode = board.SessionMode
	NamedMode   = board.NamedMode
)

// Options configures the embedded server. The host owns the HTTP listener.
type Options struct {
	DataDir      string
	Settings     Settings
	RedirectRoot bool
	Logger       *slog.Logger

	// TrustedOrigins lists HTTP(S) origins where a reverse proxy serves Decide.
	TrustedOrigins []string
	// TrustForwardedHeaders lets an explicitly trusted proxy supply its public origin.
	TrustForwardedHeaders bool
	// HumanSessionBoardLimit overrides the default of 256 boards per ticket.
	HumanSessionBoardLimit int
	// Theme is the initial web theme when the data directory has no saved
	// preference. An empty or unknown value defaults to Prism.
	Theme string
	// SettingsPage mounts /settings, its assets and the settings API, and
	// links Settings from Decide. The board stores theme and board defaults
	// in config.toml in DataDir. Saved board defaults replace the
	// corresponding Settings values on every start. Nil leaves Settings
	// unmounted.
	SettingsPage *SettingsPage
	// TaskBoards enables the Tasks tab and the Tasks rail group in Decide.
	// New returns an error wrapping ErrInvalid if either field is invalid.
	// Nil shows no Tasks tab or group.
	TaskBoards *TaskBoards
	// LocalFilesBaseURL enables Decide's local file viewer. It is an
	// origin-relative path (for example, "/api/local-files") served by the host.
	LocalFilesBaseURL string
	// AllowArchiveHostBoards lets humans archive boards created with an
	// external key, and makes Decide offer Remove board for them. By default
	// the host manages those boards and only boards without an external key
	// can be archived.
	AllowArchiveHostBoards bool
}

// New opens the data directory and constructs the HTTP handler. Its context
// applies to startup, and each request uses its own context.
func New(ctx context.Context, options Options) (*Server, error) {
	settings := options.Settings
	if options.TrustedOrigins != nil {
		settings.TrustedOrigins = options.TrustedOrigins
	}
	if options.TrustForwardedHeaders {
		settings.TrustForwardedHeaders = true
	}
	if options.HumanSessionBoardLimit != 0 {
		settings.HumanSessionBoardLimit = options.HumanSessionBoardLimit
	}
	var tasks api.TaskBoards
	if options.TaskBoards != nil {
		tasks = api.TaskBoards(*options.TaskBoards)
		if err := tasks.Validate(); err != nil {
			return nil, err
		}
	}
	theme := config.ThemePreference{Path: filepath.Join(options.DataDir, "config.toml"), Default: options.Theme}
	instance, err := server.New(ctx, options.DataDir, settings, options.RedirectRoot, Version, options.Logger, theme, tasks, options.LocalFilesBaseURL)
	if err != nil {
		return nil, err
	}
	instance.AllowArchiveHostBoards(options.AllowArchiveHostBoards)
	if options.SettingsPage == nil {
		return instance, nil
	}
	if err := server.MountSettings(instance, options.SettingsPage.Owner, settings, options.SettingsPage.Host); err != nil {
		_ = instance.Close()
		return nil, err
	}
	return instance, nil
}
