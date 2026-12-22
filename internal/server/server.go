// Package server wires the board service to its HTTP transports.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/argus-foundry/takk/internal/api"
	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/mcp"
	"github.com/argus-foundry/takk/internal/store"
	"github.com/argus-foundry/takk/internal/theme"
)

const VersionHeader = "X-Board-Version"

// Server exposes the HTTP handler and owns the board database.
type Server struct {
	service *board.Service
	mux     *http.ServeMux
	logger  *slog.Logger
	closeDB func() error
	theme   config.ThemePreference

	mu     sync.Mutex
	tokens map[string]string
	// keepDisplayName makes Bootstrap keep a display name saved from the
	// embedded Settings page.
	keepDisplayName bool
}

func New(ctx context.Context, dataDir string, settings board.Settings, redirectRoot bool, version string, logger *slog.Logger, appearance config.ThemePreference, tasks api.TaskBoards, localFilesBaseURL string) (*Server, error) {
	return newServer(ctx, dataDir, settings, redirectRoot, version, logger, appearance, tasks, localFilesBaseURL, nil)
}

func NewLocal(ctx context.Context, cfg config.Config, version string, activate func(context.Context, string) error) (*Server, error) {
	return newServer(ctx, cfg.DataDir, cfg.Settings(), true, version, nil, config.ThemePreference{Path: cfg.ConfigPath()}, api.TaskBoards{}, cfg.LocalFiles.BaseURL, activate)
}

func newServer(ctx context.Context, dataDir string, settings board.Settings, redirectRoot bool, version string, logger *slog.Logger, appearance config.ThemePreference, tasks api.TaskBoards, localFilesBaseURL string, activate func(context.Context, string) error) (*Server, error) {
	if localFilesBaseURL != "" {
		u, err := url.ParseRequestURI(localFilesBaseURL)
		if err != nil || !strings.HasPrefix(localFilesBaseURL, "/") || strings.HasPrefix(localFilesBaseURL, "//") ||
			strings.ContainsAny(localFilesBaseURL, "\\?#\r\n\t") || u.Host != "" || u.IsAbs() {
			return nil, fmt.Errorf("%w: local files base URL must be a same-origin path such as /api/local-files", board.ErrInvalid)
		}
	}
	if tasks != (api.TaskBoards{}) {
		if err := tasks.Validate(); err != nil {
			return nil, err
		}
	}
	if logger == nil {
		logger = slog.Default()
	}
	path, err := filepath.Abs(appearance.Path)
	if err != nil {
		return nil, err
	}
	appearance.Path = path
	root, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	appearance.Store = theme.Store{DataDir: root}
	service, closeDB, err := OpenBoardService(ctx, dataDir, settings)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	api.MountWithRootRedirect(mux, service, redirectRoot, appearance, tasks, localFilesBaseURL)
	if activate == nil {
		mux.Handle("/mcp", mcp.NewHandler(service))
	} else {
		mux.Handle("/mcp", mcp.NewHandlerWithThemes(service, mcp.ThemeTools{Store: appearance.Store, Activate: activate}))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set(VersionHeader, version)
		w.WriteHeader(http.StatusNoContent)
	})
	return &Server{service: service, mux: mux, logger: logger, closeDB: closeDB, theme: appearance, tokens: make(map[string]string)}, nil
}

func OpenBoardService(ctx context.Context, dataDir string, settings board.Settings) (*board.Service, func() error, error) {
	if dataDir == "" {
		return nil, nil, errors.New("board data directory is required")
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, nil, err
	}
	db, err := store.Open(ctx, filepath.Join(dataDir, "board.sqlite"))
	if err != nil {
		return nil, nil, err
	}
	service, err := board.New(db, settings)
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	return service, db.Close, nil
}

func Mount(mux *http.ServeMux, service *board.Service, redirectRoot bool) {
	api.MountWithRootRedirect(mux, service, redirectRoot, config.ThemePreference{}, api.TaskBoards{}, "")
	mux.Handle("/mcp", mcp.NewHandler(service))
}

// Local exposes the process-local controls needed by the standalone CLI.
func Local(s *Server) (*http.ServeMux, *board.Service) { return s.mux, s.service }

func Appearance(s *Server) config.ThemePreference { return s.theme }

// Theme returns the effective web theme for this data directory.
func (s *Server) Theme() string {
	base, custom := s.theme.PageTheme()
	if custom != "" {
		return custom
	}
	return base
}

// SetTheme persists the theme for subsequent page loads and server restarts.
func (s *Server) SetTheme(theme string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.theme.Save(theme)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if p := recover(); p != nil {
			if p != http.ErrAbortHandler {
				s.logger.ErrorContext(r.Context(), "board request panicked", "stack", string(debug.Stack()))
			}
			panic(http.ErrAbortHandler)
		}
	}()
	s.mux.ServeHTTP(w, r)
}

// Bootstrap registers the human and returns an unrestricted administrator
// token. Supply the saved token on restart. Calls on the same instance can
// omit the token after the first successful bootstrap for that administrator.
// With the embedded Settings page enabled, a display name saved there
// replaces input.HumanName.
func (s *Server) Bootstrap(ctx context.Context, input board.BootstrapOptions) (board.BootstrapResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if input.AdministratorToken == "" {
		input.AdministratorToken = s.tokens[input.AdministratorID]
	}
	if s.keepDisplayName {
		saved, err := config.SavedDisplayName(s.theme.Path)
		if err != nil {
			return board.BootstrapResult{}, err
		}
		if strings.TrimSpace(saved) != "" {
			input.HumanName = saved
		}
	}
	result, err := s.service.Bootstrap(ctx, input)
	if err == nil {
		s.tokens[input.AdministratorID] = result.AdministratorToken
	}
	return result, err
}

// Close releases the database. Shut down HTTP before calling Close.
// AllowArchiveHostBoards lets humans archive boards that have an external key.
func (s *Server) AllowArchiveHostBoards(allow bool) { s.service.AllowArchivingHostBoards(allow) }

func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.tokens)
	return s.closeDB()
}
