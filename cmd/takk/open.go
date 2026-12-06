package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/argus-foundry/takk/internal/config"
	"github.com/argus-foundry/takk/internal/reviewlaunch"
)

// errPaneOff is returned by `open --print --pane` before any link is minted
// when Settings leaves the desktop browser pane off. The plugin treats any
// failure as "use the external browser", so this prints nothing on stdout.
var errPaneOff = errors.New("the Claude desktop browser pane is turned off in Settings")

// openCommand opens Decide for the current project's board. It shares the
// quickstart provisioning path, so it starts or reuses the server for the data
// directory (through launchd when a LaunchAgent owns it) and mints a fresh
// one-use review link. The opener is injected so tests never open a browser.
func openCommand(ctx context.Context, args []string, out, errOut io.Writer, opener func(context.Context, string) bool) error {
	flags := flag.NewFlagSet(brand.Name+" open", flag.ContinueOnError)
	flags.SetOutput(errOut)
	printOnly := flags.Bool("print", false, "print the one-use review link instead of opening it")
	pane := flags.Bool("pane", false, "with --print, print the link only when Settings turns on the Claude desktop browser pane")
	boardRef := flags.String("board", "", "board id or name to focus (default: this project's board)")
	dataDir := flags.String("data-dir", "", "data directory")
	flags.Usage = func() {
		fmt.Fprintf(errOut, "Usage: %s open [--print [--pane]] [--board id|name] [--data-dir dir]\n", brand.Name)
		fmt.Fprintln(errOut, "Starts the local server if needed and opens Decide for this project's board in your browser.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("open takes no positional arguments")
	}
	agent, err := localAgent()
	if err != nil {
		return err
	}
	dir, err := lifecycleDir(*dataDir, agent)
	if err != nil {
		return err
	}
	if *pane {
		cfg, err := config.LoadFor(dir)
		if err != nil {
			return err
		}
		if !*printOnly || !cfg.Setup.DesktopPane {
			return errPaneOff
		}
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
	setup, err := prepareQuickstart(ctx, dir, project, io.Discard, false)
	if err != nil {
		return err
	}
	if *boardRef != "" {
		if err := setup.focusBoard(ctx, *boardRef); err != nil {
			return err
		}
	}
	link, err := setup.reviewLinkAt(ctx, *pane)
	if err != nil {
		return err
	}
	if *printOnly {
		_, err = fmt.Fprintln(out, link)
		return err
	}
	if opener(ctx, link) {
		_, err = fmt.Fprintln(out, "Opened Decide in your browser.")
		return err
	}
	fmt.Fprintf(out, "Could not open a browser. Review link: %s\n", link)
	_, err = fmt.Fprintln(out, "Open the one-use link within 90 seconds.")
	return err
}

// focusBoard points the review link at the board a person named by id or name.
// Only boards the local reviewer can read are eligible.
func (setup *quickstartSetup) focusBoard(ctx context.Context, ref string) error {
	token, err := localReviewerToken(setup.cfg)
	if err != nil {
		return err
	}
	s, closeDB, err := openBoardService(ctx, setup.cfg)
	if err != nil {
		return err
	}
	defer closeDB()
	var boards []board.Board
	for after := int64(0); ; {
		page, err := s.ListBoards(ctx, board.Bearer(token), after, 200)
		if err != nil {
			return err
		}
		boards = append(boards, page...)
		if len(page) < 200 {
			break
		}
		after = page[len(page)-1].ID
	}
	chosen, err := chooseBoard(boards, ref)
	if err != nil {
		return err
	}
	if !slices.Contains(setup.boardIDs, chosen) {
		if len(setup.boardIDs) >= board.MaxReviewBoards {
			return errors.New("too many boards to open together")
		}
		setup.boardIDs = append(setup.boardIDs, chosen)
	}
	setup.focus = chosen
	return nil
}

// chooseBoard resolves a board id, or a name or title ignoring case, against
// the boards a reviewer can read. It reports ambiguity instead of guessing.
func chooseBoard(boards []board.Board, ref string) (int64, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		for _, b := range boards {
			if b.ID == id {
				return id, nil
			}
		}
	}
	var matches []int64
	for _, b := range boards {
		if strings.EqualFold(b.Name, ref) || (b.Title != "" && strings.EqualFold(b.Title, ref)) {
			matches = append(matches, b.ID)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return 0, fmt.Errorf("no board %q. Use a board id or the exact name", ref)
	}
	return 0, fmt.Errorf("%d boards are named %q. Use the board id", len(matches), ref)
}

func openInBrowser(ctx context.Context, link string) bool { return reviewlaunch.Open(ctx, link) }
