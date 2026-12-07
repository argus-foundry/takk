package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/argus-foundry/takk/embed"
	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/server"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printHelp()
		return
	}

	if len(args) == 1 {
		switch args[0] {
		case "help", "-h", "--help":
			printHelp()
			return
		case "version", "--version":
			fmt.Printf("%s %s\n", brand.Name, embed.Version)
			return
		}
	}

	switch args[0] {
	case "serve", "token", "decide", "mcp", "init", "quickstart", "start", "status", "stop", "service", "uninstall", "demo", "claude-permissions", "open", "update", "apply-update":
		// Before run, so unit tests that call run never touch the real home.
		if err := migrateDefaultDataDir(context.Background(), args[0], args[1:], os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := run(args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	fmt.Fprintf(os.Stderr, "Run %s --help for usage.\n", brand.Name)
	os.Exit(2)
}

func run(args []string) error {
	if (args[0] == "serve" || args[0] == "mcp") && len(args) != 1 {
		return fmt.Errorf("%s takes no arguments", args[0])
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch args[0] {
	case "update":
		return updateCommand(ctx, args[1:], os.Stdout, os.Stderr)
	case "apply-update":
		return applyUpdateCommand(args[1:], os.Stdout, os.Stderr)
	case "quickstart":
		return quickstartCommand(ctx, args[1:], os.Stdin, os.Stdout, os.Stderr)
	case "claude-permissions":
		return claudePermissionCommand(ctx, args[1:])
	case "open":
		return openCommand(ctx, args[1:], os.Stdout, os.Stderr, openInBrowser)
	case "start", "status", "stop":
		return lifecycleCommand(ctx, args[0], args[1:], os.Stdout, os.Stderr)
	case "service":
		return serviceCommand(ctx, args[1:], os.Stdout, os.Stderr)
	case "uninstall":
		return uninstallCommand(ctx, args[1:], os.Stdin, os.Stdout, os.Stderr)
	case "demo":
		return demoCommand(ctx, args[1:], os.Stdout, os.Stderr)
	case "mcp":
		return runMCP(ctx)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	switch args[0] {
	case "decide":
		return decideCommand(ctx, cfg, args[1:], os.Stdout, os.Stderr)
	case "serve":
		return runServerWithSetup(ctx, cfg, localSetupEnvironment())
	}
	service, closeDB, err := openBoardService(ctx, cfg)
	if err != nil {
		return err
	}
	defer closeDB()
	if args[0] == "init" {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		return initCommand(ctx, cfg, service, cwd, args[1:], os.Stdout, os.Stderr)
	}
	return tokenCommand(ctx, service, args[1:], os.Stdout, os.Stderr)
}

func openBoardService(ctx context.Context, cfg config.Config) (*board.Service, func() error, error) {
	return server.OpenBoardService(ctx, cfg.DataDir, cfg.Settings())
}

func printHelp() {
	fmt.Printf("Usage: %s <command> [options]\n\n", brand.Name)
	fmt.Println("  quickstart  Set up and open the local board")
	fmt.Println("  open        Open Decide for this project in your browser")
	fmt.Println("  start       Start the local server")
	fmt.Println("  status      Show local server status")
	fmt.Println("  stop        Stop the local server")
	fmt.Println("  service     Manage the macOS LaunchAgent")
	fmt.Println("  update      Install the latest release and restart the server")
	fmt.Println("  uninstall   Remove a quickstart checkout installation")
	fmt.Println("  demo        Remove the quickstart example board with --reset")
	fmt.Println("  serve     Run the board service")
	fmt.Println("  init      Register an agent for this project and write its credential file")
	fmt.Println("  token     Manage local credentials with create, list or revoke")
	fmt.Println("  decide    Print a one-time URL for reviewing one or more boards")
	fmt.Println("  mcp       Proxy MCP over stdio to the running board service")
	fmt.Println("  claude-permissions  Allow or decline the Claude Code board MCP tools")
	fmt.Println("  --help     Show usage")
	fmt.Println("  --version  Print the version")
}
