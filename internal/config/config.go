package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"github.com/BurntSushi/toml"
	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
)

type Config struct {
	DataDir               string     `toml:"-"`
	Listen                string     `toml:"listen_address"`
	Port                  int        `toml:"port"`
	Board                 Ownership  `toml:"board"`
	Kinds                 []string   `toml:"kinds"`
	Theme                 string     `toml:"theme"`
	EventRetention        int        `toml:"event_retention"`
	TrustedOrigins        []string   `toml:"trusted_origins"`
	TrustForwardedHeaders bool       `toml:"trust_forwarded_headers"`
	TLSCertFile           string     `toml:"tls_cert_file"`
	TLSKeyFile            string     `toml:"tls_key_file"`
	Setup                 Setup      `toml:"setup"`
	Hint                  Hint       `toml:"hint"`
	LocalFiles            LocalFiles `toml:"local_files"`
	UpdateCheck           bool       `toml:"update_check" json:"-"`
	KeepRunning           bool       `toml:"-" json:"-"`
}

// LocalFiles points at a same-origin file service provided by the host.
type LocalFiles struct {
	BaseURL string `toml:"base_url"`
}

type Setup struct {
	Address      string `toml:"address"`
	DomainOrigin string `toml:"domain_origin"`
	Wake         bool   `toml:"wake"`
	DesktopPane  bool   `toml:"desktop_pane"`
}

// Hint tunes when the Claude Code mod reminds an unattended agent of the board.
type Hint struct {
	Turns       int `toml:"turns"`
	AwayMinutes int `toml:"away_minutes"`
}

type Ownership struct {
	Mode          board.OwnershipMode `toml:"mode"`
	Namespace     string              `toml:"namespace"`
	Name          string              `toml:"name"`
	AllowOverride bool                `toml:"allow_override"`
}

func Load() (Config, error) {
	return LoadFor("")
}

func DataDir(dir string) (string, error) {
	prefix := brand.EnvPrefix()
	if dir == "" {
		dir = os.Getenv(prefix + "DATA_DIR")
	}
	if dir != "" {
		return filepath.Abs(dir)
	}
	return DefaultDataDir()
}

// HomeDir is the product-owned folder in the user's home directory. It holds
// the plugin-installed binary and the default data directory.
func HomeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "."+brand.Name), nil
}

// DefaultDataDir is the data directory used without an override.
func DefaultDataDir() (string, error) {
	root, err := HomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "data"), nil
}

// LegacyDataDir is the default data directory before v1.2.2, which a first
// run moves to DefaultDataDir.
func LegacyDataDir() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, brand.Name), nil
}

func LoadFor(dir string) (Config, error) {
	prefix := brand.EnvPrefix()
	dir, err := DataDir(dir)
	if err != nil {
		return Config{}, err
	}
	cfg, err := LoadSaved(dir, (Config{DataDir: dir}).ConfigPath())
	if err != nil {
		return Config{}, err
	}
	if address := os.Getenv(prefix + "LISTEN_ADDRESS"); address != "" {
		cfg.Listen = address
	}
	if port := os.Getenv(prefix + "PORT"); port != "" {
		cfg.Port, err = strconv.Atoi(port)
		if err != nil {
			return Config{}, errors.New("invalid port override")
		}
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// LoadSaved reads the editable file values before environment overrides.
func LoadSaved(dir, path string) (Config, error) {
	cfg := Defaults(dir)
	if _, err := toml.DecodeFile(path, &cfg); err != nil &&
		(os.Getenv(brand.EnvPrefix()+"CONFIG") != "" || !errors.Is(err, os.ErrNotExist)) {
		return Config{}, fmt.Errorf("could not read configuration from %q", path)
	}
	cfg.Theme = ResolveTheme(cfg.Theme)
	return cfg, nil
}

func Defaults(dir string) Config {
	cfg := Config{DataDir: dir}
	for _, setting := range registry {
		setting.reset(&cfg)
	}
	return cfg
}

func (c Config) validate() error {
	if err := c.ValidateListener(); err != nil {
		return err
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	return c.Settings().Validate()
}

func (c Config) ValidateListener() error {
	if net.ParseIP(c.Listen) == nil {
		return errors.New("listen address must be an IP address")
	}
	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return errors.New("configure both tls_cert_file and tls_key_file")
	}
	if c.Listen != "127.0.0.1" && c.TLSCertFile == "" {
		return errors.New("a listener other than 127.0.0.1 requires TLS")
	}
	return nil
}

func (c Config) Address() string      { return net.JoinHostPort(c.Listen, strconv.Itoa(c.Port)) }
func (c Config) DatabasePath() string { return filepath.Join(c.DataDir, "board.sqlite") }
func (c Config) ConfigPath() string {
	if path := os.Getenv(brand.EnvPrefix() + "CONFIG"); path != "" {
		return path
	}
	return filepath.Join(c.DataDir, "config.toml")
}

func (c Config) LocalURL() string {
	if c.TLSCertFile != "" {
		return "https://" + c.Address()
	}
	return "http://" + net.JoinHostPort(brand.LocalHost(), strconv.Itoa(c.Port))
}

func (c Config) ReviewOrigin() string {
	if c.UsesDomain() {
		return "https://" + brand.DomainHost
	}
	return c.LocalURL()
}

func (c Config) UsesDomain() bool {
	return c.Setup.Address == "domain" && c.Setup.DomainOrigin == "https://"+brand.DomainHost
}
func (c Config) Settings() board.Settings {
	return board.Settings{Mode: c.Board.Mode, Namespace: c.Board.Namespace, Name: c.Board.Name,
		AllowOverride: c.Board.AllowOverride, EnabledKinds: c.Kinds, EventRetention: c.EventRetention,
		TrustedOrigins: c.TrustedOrigins, TrustForwardedHeaders: c.TrustForwardedHeaders}
}
