package board

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

var identifier = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

type Service struct {
	db      *sql.DB
	current atomic.Pointer[Settings]
	// archiveHostBoards lets humans archive boards that have an external key.
	archiveHostBoards atomic.Bool
}

func New(db *sql.DB, settings Settings) (*Service, error) {
	if db == nil {
		return nil, ErrInvalid
	}
	s := &Service{db: db}
	if err := s.SetSettings(settings); err != nil {
		return nil, err
	}
	if _, err := db.Exec(`DELETE FROM reply_attachments WHERE action_id IS NULL AND expires_at<=?`, time.Now().UnixNano()); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) SetSettings(settings Settings) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	if settings.Mode == "" {
		settings.Mode = ProjectMode
	}
	if settings.Namespace == "" {
		settings.Namespace = "default"
	}
	if settings.EventRetention == 0 {
		settings.EventRetention = 10000
	}
	if settings.EnabledKinds == nil {
		settings.EnabledKinds = []string{"decision", "fyi", "action", "todo"}
	}
	settings.EnabledKinds = append([]string{}, settings.EnabledKinds...)
	settings.TrustedOrigins = append([]string(nil), settings.TrustedOrigins...)
	if settings.HumanSessionBoardLimit == 0 {
		settings.HumanSessionBoardLimit = MaxReviewBoards
	}
	s.current.Store(&settings)
	return nil
}

func (s *Service) settings() *Settings {
	return s.current.Load()
}

func (settings Settings) Validate() error {
	if settings.Mode == "" {
		settings.Mode = ProjectMode
	}
	if settings.Namespace == "" {
		settings.Namespace = "default"
	}
	switch settings.Mode {
	case ProjectMode, SessionMode:
	case NamedMode:
		if !validText(settings.Name, 128, true) {
			return fmt.Errorf("%w: named mode requires a board name", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: unknown board ownership mode", ErrInvalid)
	}
	if !validText(settings.Namespace, 128, true) || settings.EventRetention < 0 || settings.HumanSessionBoardLimit < 0 {
		return ErrInvalid
	}
	for index, origin := range settings.TrustedOrigins {
		if !validTrustedOrigin(origin) {
			return fmt.Errorf("%w: trusted_origins entry %d must use canonical HTTP(S) spelling with no path or default port", ErrInvalid, index+1)
		}
	}
	return ValidateKindKeys(settings.EnabledKinds)
}

func ValidateKindKeys(keys []string) error {
	if !validKindList(keys) {
		return fmt.Errorf("%w: enter unique preset kinds or custom kinds as namespace/name", ErrInvalid)
	}
	return nil
}

func validText(value string, max int, required bool) bool {
	return utf8.ValidString(value) && len(value) <= max && !strings.ContainsRune(value, 0) && (!required || strings.TrimSpace(value) != "")
}

func transact[T any](ctx context.Context, db *sql.DB, fn func(*sql.Tx) (T, error)) (T, error) {
	var zero T
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	v, err := fn(tx)
	if err != nil {
		return zero, err
	}
	if err := tx.Commit(); err != nil {
		return zero, err
	}
	return v, nil
}

type access struct {
	Principal
	boardID           int64
	browserBoards     string
	relayedBy         string
	visibleBoardsOnly bool
	reviewDigest      [32]byte
}

func (a access) has(grant Grant) bool { return a.Role == Administrator || a.Grants&grant == grant }

func (a access) isIntegration() bool { return a.Role == Administrator || a.Role == Integration }

func (s *Service) withAccess(ctx context.Context, tx *sql.Tx, cred Credential, grant Grant) (access, error) {
	var a access
	if len(cred.secret) != 43 {
		return a, ErrUnauthenticated
	}
	if cred.browser {
		session, err := readHumanSession(ctx, tx, cred, grant)
		session.access.reviewDigest = sha256.Sum256([]byte(cred.secret))
		return session.access, err
	}
	digest := sha256.Sum256([]byte(cred.secret))
	err := tx.QueryRowContext(ctx, `SELECT p.id,p.role,p.project,p.session,p.grants,COALESCE(t.board_id,0)
		FROM tokens t JOIN principals p ON p.id=t.principal_id
		WHERE t.digest=? AND t.revoked=0 AND (t.expires_at=0 OR t.expires_at>?)`, digest[:], time.Now().UnixNano()).
		Scan(&a.ID, &a.Role, &a.Project, &a.Session, &a.Grants, &a.boardID)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrUnauthenticated
	}
	if err != nil {
		return a, err
	}
	if !a.has(grant) {
		return a, ErrForbidden
	}
	a.visibleBoardsOnly = a.Role == Human
	return a, nil
}

func authorized[T any](ctx context.Context, s *Service, cred Credential, grant Grant, fn func(*sql.Tx, access) (T, error)) (T, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (T, error) {
		a, err := s.withAccess(ctx, tx, cred, grant)
		if err != nil {
			var zero T
			return zero, err
		}
		return fn(tx, a)
	})
}

// Authenticate checks the current credential. Service operations repeat this
// check inside their transaction so revocation also applies to ongoing sessions.
func (s *Service) Authenticate(ctx context.Context, cred Credential) (Principal, error) {
	return authorized(ctx, s, cred, 0, func(_ *sql.Tx, a access) (Principal, error) { return a.Principal, nil })
}

func (s *Service) MatchesUnrestrictedCredential(ctx context.Context, cred Credential, p Principal) (bool, error) {
	return authorized(ctx, s, cred, 0, func(_ *sql.Tx, a access) (bool, error) {
		return !cred.browser && a.boardID == 0 && a.Principal == p, nil
	})
}

func validRole(role Role) bool {
	switch role {
	case Administrator, Integration, Agent, Human:
		return true
	}
	return false
}

func validPrincipal(p Principal) bool {
	return identifier.MatchString(p.ID) && validRole(p.Role) && p.Grants & ^allGrants == 0 &&
		validText(p.Project, 256, false) && validText(p.Session, 256, p.Role == Agent)
}

// CreateToken is for the local operator. Reissuing for an existing principal
// preserves its registration and grants. Only the digest is persisted.
func (s *Service) CreateToken(ctx context.Context, p Principal, expires time.Time, boardID int64) (IssuedToken, error) {
	if !validPrincipal(p) || boardID < 0 || !expires.IsZero() && (!expires.After(time.Now()) || expires.Year() > 2261) {
		return IssuedToken{}, ErrInvalid
	}
	return transact(ctx, s.db, func(tx *sql.Tx) (IssuedToken, error) {
		if err := registerPrincipal(ctx, tx, p); err != nil {
			return IssuedToken{}, err
		}
		if boardID != 0 {
			if _, err := s.boardFor(ctx, tx, access{Principal: p}, boardID); err != nil {
				return IssuedToken{}, err
			}
		}
		return issueToken(ctx, tx, p.ID, expires, boardID)
	})
}

func registerPrincipal(ctx context.Context, tx *sql.Tx, p Principal) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO principals(id,role,project,session,grants) VALUES(?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, p.ID, p.Role, p.Project, p.Session, p.Grants); err != nil {
		return err
	}
	registered, err := readPrincipal(ctx, tx, p.ID)
	if err != nil {
		return err
	}
	if registered != p {
		return ErrConflict
	}
	return nil
}

func readPrincipal(ctx context.Context, tx *sql.Tx, id string) (Principal, error) {
	p := Principal{ID: id}
	err := tx.QueryRowContext(ctx, `SELECT role,project,session,grants FROM principals WHERE id=?`, id).Scan(&p.Role, &p.Project, &p.Session, &p.Grants)
	return p, err
}

func issueToken(ctx context.Context, tx *sql.Tx, id string, expires time.Time, boardID int64) (IssuedToken, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return IssuedToken{}, err
	}
	secret := base64.RawURLEncoding.EncodeToString(raw)
	if _, err := rand.Read(raw[:16]); err != nil {
		return IssuedToken{}, err
	}
	tokenID := base64.RawURLEncoding.EncodeToString(raw[:16])
	digest := sha256.Sum256([]byte(secret))
	var expiry int64
	if !expires.IsZero() {
		expiry = expires.UnixNano()
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO tokens(id,principal_id,digest,board_id,expires_at) VALUES(?,?,?,NULLIF(?,0),?)`, tokenID, id, digest[:], boardID, expiry)
	if err != nil {
		return IssuedToken{}, err
	}
	return IssuedToken{Token: Token{ID: tokenID, PrincipalID: id, ExpiresAt: expires, BoardID: boardID}, Secret: secret}, nil
}

// IssueScopedToken allows an administrator to issue a short-lived credential
// for an existing board member, such as a human review session.
func (s *Service) IssueScopedToken(ctx context.Context, cred Credential, principalID string, boardID int64, expires time.Time) (IssuedToken, error) {
	return s.issueScopedToken(ctx, cred, principalID, boardID, expires, "")
}

func (s *Service) IssueAgentSession(ctx context.Context, cred Credential, principalID string, boardID int64, expires time.Time) (IssuedToken, error) {
	return s.issueScopedToken(ctx, cred, principalID, boardID, expires, Agent)
}

func (s *Service) issueScopedToken(ctx context.Context, cred Credential, principalID string, boardID int64, expires time.Time, role Role) (IssuedToken, error) {
	return authorized(ctx, s, cred, 0, func(tx *sql.Tx, a access) (IssuedToken, error) {
		if a.Role != Administrator || a.boardID != 0 {
			return IssuedToken{}, ErrForbidden
		}
		if boardID <= 0 || !expires.After(time.Now()) || expires.Year() > 2261 {
			return IssuedToken{}, ErrInvalid
		}
		p, err := readPrincipal(ctx, tx, principalID)
		if errors.Is(err, sql.ErrNoRows) {
			return IssuedToken{}, ErrNotFound
		}
		if err != nil {
			return IssuedToken{}, err
		}
		if role != "" && p.Role != role {
			return IssuedToken{}, ErrForbidden
		}
		if _, err := s.boardFor(ctx, tx, access{Principal: p}, boardID); err != nil {
			return IssuedToken{}, err
		}
		return issueToken(ctx, tx, principalID, expires, boardID)
	})
}

// Tokens lists local operator metadata, including revoked tokens.
func (s *Service) Tokens(ctx context.Context) ([]Token, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,principal_id,COALESCE(board_id,0),expires_at,revoked FROM tokens ORDER BY principal_id,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Token{}
	for rows.Next() {
		var t Token
		var expiry int64
		if err := rows.Scan(&t.ID, &t.PrincipalID, &t.BoardID, &expiry, &t.Revoked); err != nil {
			return nil, err
		}
		if expiry != 0 {
			t.ExpiresAt = time.Unix(0, expiry).UTC()
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

func (s *Service) RevokeToken(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE tokens SET revoked=1 WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func actorFor(ctx context.Context, tx *sql.Tx, a access, actor string) (string, error) {
	if actor == "" || actor == a.ID {
		return a.ID, nil
	}
	if a.Role != Integration || !a.has(GrantDelegate) {
		return "", ErrForbidden
	}
	if _, err := readPrincipal(ctx, tx, actor); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrForbidden
		}
		return "", err
	}
	return actor, nil
}

// humanRelay retains the caller's token scope. The request must separately
// pass board access checks for both the relayer and the human.
func humanRelay(ctx context.Context, tx *sql.Tx, caller access, id string) (access, error) {
	if id == "" {
		return caller, nil
	}
	if !caller.isIntegration() || !caller.has(GrantDelegate) || !identifier.MatchString(id) {
		return access{}, ErrForbidden
	}
	p, err := readPrincipal(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return access{}, ErrForbidden
	}
	if err != nil {
		return access{}, err
	}
	human := access{Principal: p, boardID: caller.boardID, relayedBy: caller.ID}
	if human.Role != Human || !human.has(GrantRespond) {
		return access{}, ErrForbidden
	}
	return human, nil
}
