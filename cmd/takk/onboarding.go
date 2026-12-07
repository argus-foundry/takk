package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/release"
	"golang.org/x/sys/unix"
)

type setupEnvironment struct {
	home           func() (string, error)
	resolverDir    string
	findPuma       func() error
	client         *http.Client
	installService func(config.Config) error
	serviceState   func(config.Config) (installed, available bool, err error)
	changeService  func(config.Config, bool) (<-chan error, error)
	// releases is where the server looks for a newer release. Nil, as in
	// tests, means it never asks.
	releases *release.Source
}

func localSetupEnvironment() setupEnvironment {
	releases := release.GitHub()
	releases.Client.Timeout = 15 * time.Second
	env := setupEnvironment{home: os.UserHomeDir, resolverDir: "/etc/resolver", client: localClient, releases: &releases}
	agent, err := localAgent()
	if err == nil && agent != nil {
		env.serviceState = func(cfg config.Config) (bool, bool, error) {
			installed, _, err := agentInstallation(agent)
			return installed == cfg.DataDir, installed == "" || installed == cfg.DataDir, err
		}
		env.changeService = changeLoginService
		if installed, _, err := agentInstallation(agent); err == nil && installed == "" &&
			os.Getenv(brand.EnvPrefix()+"LAUNCHD") != "1" {
			env.installService = installServiceAfterAnswer
		}
	}
	return env
}

// The child owns the handoff so it can stop this server after the answer commits.
func installServiceAfterAnswer(cfg config.Config) error {
	_, err := changeLoginService(cfg, true)
	return err
}

func changeLoginService(cfg config.Config, enable bool) (<-chan error, error) {
	binary, err := os.Executable()
	if err != nil {
		return nil, err
	}
	file, err := openPrivate(filepath.Join(cfg.DataDir, serverLogFile), unix.O_WRONLY|unix.O_CREAT|unix.O_APPEND)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	args := []string{"service", "install", "--data-dir", cfg.DataDir}
	if !enable {
		args = []string{"service", "uninstall", "--keep-serving", "--data-dir", cfg.DataDir}
	}
	cmd := exec.Command(binary, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout, cmd.Stderr = file, file
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return done, nil
}

func watchOnboarding(ctx context.Context, settings *serverSettings, instance string) {
	ticks := time.NewTicker(300 * time.Millisecond)
	defer ticks.Stop()
	var probeAfter time.Time
	var lastError string
	for {
		settings.mu.Lock()
		err := advanceOnboarding(ctx, settings.service, &settings.running, settings.env, instance, &probeAfter)
		settings.mu.Unlock()
		if err != nil && ctx.Err() == nil {
			if err.Error() != lastError {
				log.Printf("Board setup: %v", err)
				lastError = err.Error()
			}
		} else {
			lastError = ""
		}
		select {
		case <-ctx.Done():
			return
		case <-ticks.C:
		}
	}
}

func advanceOnboarding(ctx context.Context, service *board.Service, cfg *config.Config, env setupEnvironment, instance string, probeAfter *time.Time) error {
	next := *cfg
	preferences := cfg.OnboardingPreferences(env.installService != nil)
	installService := false
	pending, err := service.AdvanceOnboarding(ctx, preferences, func(p board.SetupPreferences) error {
		installService = p.KeepRunning
		var changes map[string]any
		var err error
		next, changes, err = config.ChangeSettings(next, config.OnboardingChanges(next, p))
		if err != nil {
			return err
		}
		if err := config.SaveSettings(cfg.ConfigPath(), changes); err != nil {
			return err
		}
		return service.SetSettings(next.Settings())
	})
	if err != nil {
		return err
	}
	*cfg = next
	if installService && env.installService != nil {
		if err := env.installService(next); err != nil {
			return fmt.Errorf("could not start login service installation: %w", err)
		}
	}
	if !pending || env.client == nil {
		return nil
	}
	ready, err := service.ReconcileSetupDomain(ctx, func() error { return env.configurePuma(cfg.Port) }, env.pumaCommands)
	if err != nil {
		return err
	}
	if !ready || time.Now().Before(*probeAfter) {
		return nil
	}
	*probeAfter = time.Now().Add(3 * time.Second)
	if !setupDomainHealthy(ctx, env.client, preferences.DomainURL, instance) {
		return nil
	}
	next.Setup.DomainOrigin = preferences.DomainURL
	if err := service.ConfirmSetupDomain(ctx, preferences.DomainURL, func() error {
		return config.SaveSettings(cfg.ConfigPath(), map[string]any{"setup.domain_origin": preferences.DomainURL})
	}); err != nil {
		return err
	}
	*cfg = next
	return nil
}
func setupDomainHealthy(ctx context.Context, client *http.Client, origin, instance string) bool {
	if client == nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/healthz", nil)
	if err != nil {
		return false
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusNoContent && res.Header.Get(instanceHeader) == instance
}
