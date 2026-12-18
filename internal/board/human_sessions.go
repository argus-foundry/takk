package board

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	HumanTicketLifetime  = 90 * time.Second
	HumanSessionLifetime = 8 * time.Hour
	MaxReviewBoards      = 256
)

// BrowserSession credentials are accepted through the browser adapter only.
func BrowserSession(secret string) Credential {
	return Credential{secret: secret, browser: true}
}

type HumanSession struct {
	PrincipalID string `json:"principal_id"`
	DisplayName string `json:"display_name,omitempty"`
	CSRF        string `json:"csrf"`
	CanRespond  bool   `json:"can_respond"`
	// ArchiveHostBoards reports whether boards with an external key can be
	// archived, so Decide offers Remove board only where archiving works.
	ArchiveHostBoards bool        `json:"archive_host_boards"`
	ExpiresAt         time.Time   `json:"expires_at"`
	ReturnLink        *ReturnLink `json:"return_link,omitempty"`
	Origin            string      `json:"-"`
}

type ReturnLink struct {
	URL   string `json:"url"`
	Label string `json:"label"`
}

func validTrustedOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || origin != u.Scheme+"://"+u.Host {
		return false
	}
	hostname := u.Hostname()
	if hostname == "" || hostname != strings.ToLower(hostname) {
		return false
	}
	host := hostname
	if addr, err := netip.ParseAddr(hostname); err == nil {
		if addr.Zone() != "" || addr.String() != hostname {
			return false
		}
		if addr.Is6() {
			host = "[" + hostname + "]"
		}
	} else if !canonicalDomain(hostname) {
		return false
	}
	if port := u.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || strconv.FormatUint(number, 10) != port ||
			(u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
			return false
		}
		host = net.JoinHostPort(hostname, port)
	}
	return u.Host == host
}

func canonicalDomain(host string) bool {
	if strings.ContainsFunc(host, func(ch rune) bool {
		return !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_' || ch == '.')
	}) {
		return false
	}
	// Browsers interpret numeric final labels as IPv4, including shorthand
	// and non-decimal forms. Canonical IP literals were handled above.
	domain := strings.TrimSuffix(host, ".")
	last := domain[strings.LastIndexByte(domain, '.')+1:]
	if last == "" || !strings.ContainsFunc(last, func(ch rune) bool { return ch < '0' || ch > '9' }) {
		return false
	}
	if hex, ok := strings.CutPrefix(last, "0x"); ok {
		if _, err := strconv.ParseUint(hex, 16, 32); err == nil || hex == "" {
			return false
		}
	}
	return true
}

func (s *Service) TrustsOrigin(origin string) bool {
	return slices.Contains(s.settings().TrustedOrigins, origin)
}

func (s *Service) TrustForwardedHeaders() bool {
	return s.settings().TrustForwardedHeaders
}

func (link ReturnLink) valid() bool {
	if !validText(link.Label, 128, true) || !validText(link.URL, 2048, true) ||
		strings.Contains(link.URL, "\\") || strings.TrimSpace(link.URL) != link.URL {
		return false
	}
	u, err := url.Parse(link.URL)
	if err != nil || u.User != nil {
		return false
	}
	return ((u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "") ||
		(u.Scheme == "" && u.Host == "" && strings.HasPrefix(link.URL, "/") && !strings.HasPrefix(link.URL, "//"))
}

type sessionAccess struct {
	HumanSession
	access access
}

func randomSecret() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

// MintHumanTicket gives an existing human access to an explicit board set.
// A human can mint for themselves. An unrestricted administrator can mint
// on behalf of a registered human, whose membership and grants still apply.
func (s *Service) MintHumanTicket(ctx context.Context, cred Credential, principal string, ids []int64) (string, error) {
	return s.MintHumanTicketWithReturnLink(ctx, cred, principal, ids, nil)
}

func (s *Service) MintHumanTicketWithReturnLink(ctx context.Context, cred Credential, principal string, ids []int64, link *ReturnLink) (string, error) {
	return authorized(ctx, s, cred, GrantRead, func(tx *sql.Tx, issuer access) (string, error) {
		if cred.browser {
			return "", ErrForbidden
		}
		reviewer := issuer
		switch {
		case issuer.Role == Human && (principal == "" || principal == issuer.ID):
		case issuer.Role == Administrator && issuer.boardID == 0 && identifier.MatchString(principal):
			p, err := readPrincipal(ctx, tx, principal)
			if errors.Is(err, sql.ErrNoRows) {
				return "", ErrNotFound
			}
			if err != nil {
				return "", err
			}
			reviewer = access{Principal: p}
		default:
			return "", ErrForbidden
		}
		if reviewer.Role != Human || !reviewer.has(GrantRead) {
			return "", ErrForbidden
		}
		reviewer.visibleBoardsOnly = true
		if len(ids) == 0 || len(ids) > s.settings().HumanSessionBoardLimit || (link != nil && !link.valid()) {
			return "", ErrInvalid
		}
		seen := make(map[int64]bool, len(ids))
		for _, id := range ids {
			if id <= 0 || seen[id] {
				return "", ErrInvalid
			}
			seen[id] = true
			if _, err := s.boardFor(ctx, tx, reviewer, id); err != nil {
				return "", err
			}
		}
		now := time.Now()
		ticket, err := randomSecret()
		if err != nil {
			return "", err
		}
		scope, err := json.Marshal(ids)
		if err != nil {
			return "", err
		}
		if err := pruneHumanSessions(ctx, tx, now); err != nil {
			return "", err
		}
		digest, source := sha256.Sum256([]byte(ticket)), sha256.Sum256([]byte(cred.secret))
		returnLink, err := json.Marshal(link)
		if err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO human_sessions(ticket_digest,ticket_expires,issuer_token,principal_id,board_ids,return_link)
			SELECT ?,?,id,?,?,? FROM tokens WHERE digest=?`, digest[:], now.Add(HumanTicketLifetime).UnixNano(), reviewer.ID, string(scope), string(returnLink), source[:])
		return ticket, err
	})
}

func pruneHumanSessions(ctx context.Context, tx *sql.Tx, now time.Time) error {
	if err := pruneReplyUploads(ctx, tx, now); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM human_sessions
		WHERE (session_digest IS NULL AND ticket_expires<=?)
		OR (session_digest IS NOT NULL AND session_expires<=?)`, now.UnixNano(), now.UnixNano())
	return err
}

// MintReviewHandoff copies an existing browser session's scope and deadline
// into a one-use ticket for the destination origin verified by the adapter.
func (s *Service) MintReviewHandoff(ctx context.Context, cred Credential, origin string) (string, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (string, error) {
		review, err := readHumanSession(ctx, tx, cred, GrantRead)
		if err != nil {
			return "", err
		}
		now := time.Now()
		expiry := now.Add(HumanTicketLifetime)
		if review.ExpiresAt.Before(expiry) {
			expiry = review.ExpiresAt
		}
		ticket, err := randomSecret()
		if err != nil {
			return "", err
		}
		if err := pruneHumanSessions(ctx, tx, now); err != nil {
			return "", err
		}
		digest, source := sha256.Sum256([]byte(ticket)), sha256.Sum256([]byte(cred.secret))
		_, err = tx.ExecContext(ctx, `INSERT INTO human_sessions
			(ticket_digest,ticket_expires,issuer_token,principal_id,board_ids,ticket_origin,session_expires,return_link)
			SELECT ?,?,issuer_token,principal_id,board_ids,?,?,return_link FROM human_sessions WHERE session_digest=?`,
			digest[:], expiry.UnixNano(), origin, review.ExpiresAt.UnixNano(), source[:])
		return ticket, err
	})
}

// ExchangeHumanTicket consumes the ticket and creates a browser-only session
// in one transaction. A revoked or expired issuing credential ends the session.
func (s *Service) ExchangeHumanTicket(ctx context.Context, ticket, origin string) (string, HumanSession, error) {
	if len(ticket) != 43 {
		return "", HumanSession{}, ErrUnauthenticated
	}
	secret, err := randomSecret()
	if err != nil {
		return "", HumanSession{}, err
	}
	csrf, err := randomSecret()
	if err != nil {
		return "", HumanSession{}, err
	}
	cred := BrowserSession(secret)
	session, err := transact(ctx, s.db, func(tx *sql.Tx) (HumanSession, error) {
		now := time.Now()
		ticketDigest, sessionDigest := sha256.Sum256([]byte(ticket)), sha256.Sum256([]byte(secret))
		expiry := now.Add(HumanSessionLifetime).UnixNano()
		var consumed int
		err := tx.QueryRowContext(ctx, `UPDATE human_sessions SET session_digest=?,
			session_expires=CASE WHEN session_expires=0 THEN ? ELSE min(?,session_expires) END,csrf=?,session_origin=?
			WHERE ticket_digest=? AND session_digest IS NULL AND ticket_expires>?
			AND (ticket_origin IS NULL OR ticket_origin=?) RETURNING 1`,
			sessionDigest[:], expiry, expiry, csrf, origin, ticketDigest[:], now.UnixNano(), origin).Scan(&consumed)
		if errors.Is(err, sql.ErrNoRows) {
			return HumanSession{}, ErrUnauthenticated
		}
		if err != nil {
			return HumanSession{}, err
		}
		review, err := readHumanSession(ctx, tx, cred, GrantRead)
		if err != nil {
			return HumanSession{}, err
		}
		// All reads will still recheck membership, including any changes
		// made after exchange. Refuse exchange if access is already gone.
		args := s.boardArgs(review.access)
		var allowed bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM boards b WHERE 1=1`+boardAccess+`)`, args...).Scan(&allowed); err != nil {
			return HumanSession{}, err
		}
		if !allowed {
			return HumanSession{}, ErrForbidden
		}
		review.ArchiveHostBoards = s.archiveHostBoards.Load()
		return review.HumanSession, nil
	})
	if err != nil {
		return "", HumanSession{}, err
	}
	return secret, session, nil
}

func readHumanSession(ctx context.Context, tx *sql.Tx, cred Credential, grant Grant) (sessionAccess, error) {
	var out sessionAccess
	if !cred.browser || len(cred.secret) != 43 {
		return out, ErrUnauthenticated
	}
	digest := sha256.Sum256([]byte(cred.secret))
	now := time.Now().UnixNano()
	var expires int64
	var link sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT p.id,p.display_name,p.grants,h.board_ids,h.csrf,
		CASE WHEN t.expires_at=0 THEN h.session_expires ELSE min(h.session_expires,t.expires_at) END,
		h.return_link,COALESCE(h.session_origin,'')
		FROM human_sessions h JOIN principals p ON p.id=h.principal_id JOIN tokens t ON t.id=h.issuer_token
		WHERE h.session_digest=? AND h.session_expires>? AND p.role='human'
		AND t.revoked=0 AND (t.expires_at=0 OR t.expires_at>?)`, digest[:], now, now).
		Scan(&out.access.ID, &out.DisplayName, &out.access.Grants, &out.access.browserBoards, &out.CSRF, &expires, &link, &out.Origin)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrUnauthenticated
	}
	if err != nil {
		return out, err
	}
	if link.Valid {
		if err := json.Unmarshal([]byte(link.String), &out.ReturnLink); err != nil {
			return out, err
		}
	}
	out.access.Role = Human
	out.access.visibleBoardsOnly = true
	out.access.Grants &= GrantRead | GrantRespond
	if !out.access.has(grant) {
		return out, ErrForbidden
	}
	out.PrincipalID, out.CanRespond = out.access.ID, out.access.has(GrantRespond)
	out.ExpiresAt = time.Unix(0, expires).UTC()
	return out, nil
}

func (s *Service) HumanSession(ctx context.Context, cred Credential) (HumanSession, error) {
	return transact(ctx, s.db, func(tx *sql.Tx) (HumanSession, error) {
		session, err := readHumanSession(ctx, tx, cred, GrantRead)
		session.ArchiveHostBoards = s.archiveHostBoards.Load()
		return session.HumanSession, err
	})
}
