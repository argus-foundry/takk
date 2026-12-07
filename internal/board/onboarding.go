package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	onboardingMode      OwnershipMode = "onboarding"
	onboardingPrincipal               = "board-setup"
	setupStart                        = "start"
	setupAddress                      = "address"
	setupRouting                      = "routing"
	setupOverride                     = "override"
	setupKinds                        = "kinds" // retired in 1.1; cards posted by 1.0 still advance
	setupWake                         = "wake"
	setupPane                         = "pane"
	setupService                      = "service"
	setupTrial                        = "trial"
	setupTheme                        = "theme"
	setupComplete                     = "complete"
)

var setupActor = access{Principal: Principal{ID: onboardingPrincipal, Role: Integration}}

// SetupPreferences contains only settings exposed by the setup cards.
type SetupPreferences struct {
	Address       string
	DomainActive  bool
	LocalURL      string
	DomainURL     string
	Mode          OwnershipMode
	Name          string
	AllowOverride bool
	Kinds         []string
	Wake          bool
	DesktopPane   bool
	Theme         string
	OfferService  bool
	KeepRunning   bool
	Card          func(string, SetupPreferences) PostInput
}

func (s *Service) PrepareOnboarding(ctx context.Context, human Credential) (Board, error) {
	return authorized(ctx, s, human, GrantRead|GrantRespond, func(tx *sql.Tx, reviewer access) (Board, error) {
		if human.browser || reviewer.Role != Human || reviewer.boardID != 0 {
			return Board{}, ErrForbidden
		}
		b, err := s.setupBoard(ctx, tx)
		if err == nil {
			return b.Board, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Board{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO principals(id,role,project,session,grants)
			VALUES(?,?,'','',0) ON CONFLICT DO NOTHING`, setupActor.ID, setupActor.Role); err != nil {
			return Board{}, err
		}
		b, err = scanBoard(tx.QueryRowContext(ctx, `INSERT INTO boards(namespace,mode,ownership_key,name,owner,kinds)
			VALUES(?,?,'setup','Getting started',?,'["decision","action","fyi","todo"]')
			RETURNING `+boardColumns,
			s.settings().Namespace, onboardingMode, reviewer.ID))
		if err != nil {
			return Board{}, err
		}
		item, err := s.postSetupCard(ctx, tx, b, setupStart, SetupPreferences{})
		if err != nil {
			return Board{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO onboarding(board_id,step,item_id) VALUES(?,?,?)`, b.ID, setupStart, item.ID)
		return b.Board, err
	})
}

func (s *Service) setupBoard(ctx context.Context, tx *sql.Tx) (boardRecord, error) {
	return scanBoard(tx.QueryRowContext(ctx, `SELECT `+boardColumns+` FROM boards b
		WHERE b.namespace=? AND b.mode=? AND b.ownership_key='setup'`, s.settings().Namespace, onboardingMode))
}

// AdvanceOnboarding replays an accepted answer until the preference is stored
// and its successor is committed. Saving the same preference twice is safe.
func (s *Service) AdvanceOnboarding(ctx context.Context, preferences SetupPreferences, save func(SetupPreferences) error) (bool, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (bool, error) {
		b, err := s.setupBoard(ctx, tx)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		var step string
		var itemID int64
		var pendingDomain bool
		err = tx.QueryRowContext(ctx, `SELECT step,item_id,domain_todos IS NOT NULL OR domain_item_id IS NOT NULL FROM onboarding WHERE board_id=?`, b.ID).
			Scan(&step, &itemID, &pendingDomain)
		if err == nil && step == setupTheme {
			return pendingDomain, s.advanceThemeStep(ctx, tx, b, itemID, preferences.Theme)
		}
		if err != nil || step == setupTrial || step == setupComplete {
			return pendingDomain, err
		}
		item, err := readItem(ctx, tx, b.ID, itemID)
		if err != nil || !item.Terminal {
			return pendingDomain, err
		}
		var next string
		switch step {
		case setupStart:
			next = setupAddress
		case setupAddress:
			preferences.Address = item.Choice
			pendingDomain = item.Choice == "domain" && !preferences.DomainActive
			if pendingDomain || item.Choice == "localhost" {
				if err := s.setSetupDomain(ctx, tx, b.ID, pendingDomain); err != nil {
					return false, err
				}
			}
			next = setupRouting
		case setupRouting:
			next = setupOverride
			switch item.Choice {
			case "choose":
				// Agents pick their own board, so the fallback is the repo's board
				// and the override card has nothing left to ask.
				preferences.Mode, preferences.AllowOverride = ProjectMode, true
				next = setupWake
			case string(NamedMode): // posted by 1.0
				preferences.Mode = NamedMode
				preferences.Name = strings.TrimSpace(item.Note)
			default:
				preferences.Mode = OwnershipMode(item.Choice)
			}
		case setupOverride:
			preferences.AllowOverride = item.Choice == "allow"
			next = setupWake
		case setupKinds:
			// A 1.0 card left open across the upgrade: the answer is ignored.
			// Types are managed in Settings.
			next = setupWake
		case setupWake:
			preferences.Wake = item.Choice == "wake"
			next = setupPane
		case setupPane:
			preferences.DesktopPane = item.Choice == "pane"
			next = setupTheme
			if preferences.OfferService {
				next = setupService
			}
		case setupService:
			preferences.KeepRunning = item.Choice == "yes"
			next = setupTheme
		default:
			return false, fmt.Errorf("unknown setup step %q", step)
		}
		if step != setupStart {
			if err := save(preferences); err != nil {
				return false, err
			}
		}
		nextItem, err := s.postSetupCard(ctx, tx, b, next, preferences)
		if err != nil {
			return false, err
		}
		// The theme card's baseline is recorded with the card, so a theme saved
		// before the next pass still counts as a change.
		var baseline sql.NullString
		if next == setupTheme {
			baseline = sql.NullString{String: preferences.Theme, Valid: true}
		}
		_, err = tx.ExecContext(ctx, `UPDATE onboarding SET step=?,item_id=?,theme_baseline=? WHERE board_id=?`,
			next, nextItem.ID, baseline, b.ID)
		return pendingDomain, err
	})
}

func (s *Service) completeSetupTrial(ctx context.Context, tx *sql.Tx, b boardRecord, a access) error {
	if a.Role != Agent || b.Mode == onboardingMode || b.Mode == demoMode {
		return nil
	}
	setup, err := s.setupBoard(ctx, tx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT item_id FROM onboarding WHERE board_id=? AND step=?`, setup.ID, setupTrial).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.resolveSetupItem(ctx, tx, setup.ID, id, "An agent posted its first item."); err != nil {
		return err
	}
	done, err := s.postSetupCard(ctx, tx, setup, setupComplete, SetupPreferences{})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE onboarding SET step=?,item_id=? WHERE board_id=?`, setupComplete, done.ID, setup.ID)
	return err
}

// advanceThemeStep closes the try-a-theme card when the saved theme differs
// from the one it started with, or when the human marks it done, and then
// posts the completion FYI. A card posted by 1.2 or earlier may have no
// baseline yet; the first pass records it.
func (s *Service) advanceThemeStep(ctx context.Context, tx *sql.Tx, b boardRecord, itemID int64, theme string) error {
	item, err := readItem(ctx, tx, b.ID, itemID)
	if err != nil {
		return err
	}
	if !item.Terminal {
		var baseline sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT theme_baseline FROM onboarding WHERE board_id=?`, b.ID).Scan(&baseline); err != nil {
			return err
		}
		if !baseline.Valid {
			_, err := tx.ExecContext(ctx, `UPDATE onboarding SET theme_baseline=? WHERE board_id=?`, theme, b.ID)
			return err
		}
		if theme == baseline.String {
			return nil
		}
		if err := s.resolveSetupItem(ctx, tx, b.ID, itemID, "Your theme changed."); err != nil {
			return err
		}
	}
	// An agent may have posted while the theme card was open. Then the
	// first-post card has nothing left to wait for.
	var posted bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM items i JOIN boards x ON x.id=i.board_id
 WHERE x.mode NOT IN (?,?))`, onboardingMode, demoMode).Scan(&posted); err != nil {
		return err
	}
	next := setupTrial
	if posted {
		next = setupComplete
	}
	card, err := s.postSetupCard(ctx, tx, b, next, SetupPreferences{})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE onboarding SET step=?,item_id=? WHERE board_id=?`, next, card.ID, b.ID)
	return err
}

func (s *Service) resolveSetupItem(ctx context.Context, tx *sql.Tx, boardID, itemID int64, note string) error {
	item, err := readItem(ctx, tx, boardID, itemID)
	if err != nil {
		return err
	}
	if item.Terminal {
		return nil
	}
	result, _, err := s.applyResponse(ctx, tx, setupActor, setupActor, boardID, Response{
		ActionID: fmt.Sprintf("setup-done-%d", itemID), ItemID: itemID,
		ExpectedRevision: item.Revision, Action: "done", Note: note,
	}, time.Now().UTC())
	if err == nil && result.Outcome != "resolved" {
		err = fmt.Errorf("could not complete setup item: %s", result.Error)
	}
	return err
}

func validateSetupAnswer(i Item, response Response) error {
	if response.Choice == "other" {
		return ErrInvalid
	}
	switch i.Subject {
	case RoutingQuestion:
		if response.Choice == "named" && !validText(strings.TrimSpace(response.Note), 128, true) {
			return fmt.Errorf("%w: enter a board name of up to 128 bytes", ErrInvalid)
		}
	}
	return nil
}

func (s *Service) addSetupKinds(ctx context.Context, tx *sql.Tx, keys []string) error {
	for _, key := range keys {
		_, name, custom := strings.Cut(key, "/")
		if !custom {
			continue
		}
		k, _ := presets("fyi", 1)
		k.Key, k.Label, k.Purpose = key, strings.ReplaceAll(name, "-", " "), "Share a project update for this custom category."
		raw, err := json.Marshal(k)
		if err != nil {
			return err
		}
		inserted, err := tx.ExecContext(ctx, `INSERT INTO kinds(namespace,key,version,definition) VALUES(?,?,?,?) ON CONFLICT DO NOTHING`,
			s.settings().Namespace, k.Key, k.Version, string(raw))
		if err != nil {
			return err
		}
		if n, err := inserted.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO kind_settings(namespace,key,origin,auto_default) VALUES(?,?,'settings',0) ON CONFLICT DO NOTHING`,
			s.settings().Namespace, k.Key); err != nil {
			return err
		}
	}
	return nil
}

// archiveFinishedOnboarding archives Getting started once the walkthrough is
// complete and the human has closed its last open card. Pending domain todos
// are open items, so they keep the board in the rail.
func (s *Service) archiveFinishedOnboarding(ctx context.Context, tx *sql.Tx, a access, boardID int64, now time.Time) error {
	var finished bool
	err := tx.QueryRowContext(ctx, `SELECT o.step=? AND NOT EXISTS(SELECT 1 FROM items i WHERE i.board_id=o.board_id AND i.terminal=0)
		FROM onboarding o WHERE o.board_id=?`, setupComplete, boardID).Scan(&finished)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !finished {
		return nil
	}
	if err != nil {
		return err
	}
	return s.setArchived(ctx, tx, a, boardID, true, reasonOnboardingComplete, now)
}
