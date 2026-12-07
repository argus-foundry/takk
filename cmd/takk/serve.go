package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/argus-foundry/takk/embed"
	"github.com/argus-foundry/takk/internal/api"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/release"
	"github.com/argus-foundry/takk/internal/server"
)

func runServerWithSetup(ctx context.Context, cfg config.Config, setup setupEnvironment) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var settings *serverSettings
	embedded, err := server.NewLocal(ctx, cfg, embed.Version, func(ctx context.Context, theme string) error {
		value, err := json.Marshal(theme)
		if err != nil {
			return err
		}
		_, err = settings.Update(ctx, map[string]json.RawMessage{"theme": value})
		return err
	})
	if err != nil {
		return err
	}
	defer embedded.Close()
	mux, service := server.Local(embedded)
	managed := cfg.Listen == "127.0.0.1"
	if managed {
		lock, err := lockFile(ctx, filepath.Join(cfg.DataDir, "serve.lock"), false)
		if err != nil {
			return err
		}
		if lock == nil {
			return errors.New("a local server already owns this data directory")
		}
		defer lock.Close()
	}
	var instance string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if instance != "" && r.URL.Path == "/healthz" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			w.Header().Set(instanceHeader, instance)
		}
		embedded.ServeHTTP(w, r)
	})
	settings = newServerSettings(cfg, service, setup)
	api.MountSettings(mux, service, localReviewer.ID, settings, server.Appearance(embedded))
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	command := updateNoticeCommand(binary, cfg.DataDir)
	api.MountRelease(mux, service, func() release.Notice {
		return release.NoticeFor(cfg.DataDir, embed.Version, command, checksReleases(settings.configPath, cfg))
	})
	if err := cfg.ValidateListener(); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		return err
	}
	defer listener.Close()
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	result := make(chan error, 1)
	scheme := "http"
	if cfg.TLSCertFile != "" {
		scheme = "https"
	}
	origin := fmt.Sprintf("%s://%s", scheme, listener.Addr())
	if managed {
		record, err := registerServer(cfg, origin)
		if err != nil {
			return err
		}
		defer os.Remove(filepath.Join(cfg.DataDir, serverPIDFile))
		record.install(mux, stop)
		instance = record.instance()
		api.MountDomainHandoff(mux, service, func(ctx context.Context) bool {
			current, err := config.LoadFor(cfg.DataDir)
			return err == nil && current.UsesDomain() && setupDomainHealthy(ctx, setup.client, current.ReviewOrigin(), instance)
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			watchOnboarding(ctx, settings, instance)
		}()
		defer func() { stop(); <-done }()
	}
	if cfg.TLSCertFile != "" {
		go func() { result <- server.ServeTLS(listener, cfg.TLSCertFile, cfg.TLSKeyFile) }()
	} else {
		go func() { result <- server.Serve(listener) }()
	}
	fmt.Printf("Listening on %s\n", origin)
	if setup.releases != nil && release.Valid(embed.Version) {
		watching, endWatch := context.WithCancel(ctx)
		watched := make(chan struct{})
		go func() {
			defer close(watched)
			watchReleases(watching, cfg, settings.configPath, *setup.releases, time.Hour)
		}()
		defer func() { endWatch(); <-watched }()
	}
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		err := <-result
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// checksReleases reads the update_check setting live, so turning it off needs
// no restart.
func checksReleases(configPath string, running config.Config) bool {
	saved, err := config.LoadSaved(running.DataDir, configPath)
	return err == nil && saved.UpdateCheck
}

// watchReleases looks for a newer release; release.Check keeps it to one
// request a day and stays silent when it fails.
func watchReleases(ctx context.Context, cfg config.Config, configPath string, source release.Source, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if checksReleases(configPath, cfg) {
			release.Check(ctx, cfg.DataDir, source, time.Now())
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
