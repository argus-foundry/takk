package board

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type acceptedFeedback struct {
	recipient   string
	ref         ReceiptRef
	subject     string
	note        string
	annotations int
	kind        string
	// sentBack reports that the item was left sent back.
	sentBack bool
}

// Respond submits one board batch. Input and revision failures are reported per
// action. A storage error aborts the batch, including its receipts and notice.
func (s *Service) Respond(ctx context.Context, cred Credential, boardID int64, responses []Response) ([]ResponseResult, error) {
	return s.RespondAs(ctx, cred, boardID, responses, "")
}

func (s *Service) RespondAs(ctx context.Context, cred Credential, boardID int64, responses []Response, human string) ([]ResponseResult, error) {
	return authorized(ctx, s, cred, GrantRespond, func(tx *sql.Tx, caller access) ([]ResponseResult, error) {
		if len(responses) == 0 || len(responses) > 16 {
			return nil, ErrInvalid
		}
		a, err := humanRelay(ctx, tx, caller, human)
		if err != nil {
			return nil, err
		}
		b, err := s.boardFor(ctx, tx, caller, boardID)
		if err != nil {
			return nil, err
		}
		if a.relayedBy != "" {
			if _, err := s.boardFor(ctx, tx, a, boardID); err != nil {
				return nil, err
			}
		}
		now := time.Now().UTC()
		results := make([]ResponseResult, 0, len(responses))
		var feedback []acceptedFeedback
		for _, response := range responses {
			result, notice, err := s.applyResponse(ctx, tx, a, caller, b.ID, response, now)
			if err != nil {
				return nil, err
			}
			results = append(results, result)
			if notice != nil {
				feedback = append(feedback, *notice)
			}
		}
		if err := writeNotice(ctx, tx, b.ID, feedback, now); err != nil {
			return nil, err
		}
		if a.Role == Human && b.Mode == onboardingMode && !b.Archived {
			if err := s.archiveFinishedOnboarding(ctx, tx, a, b.ID, now); err != nil {
				return nil, err
			}
		}
		return results, nil
	})
}

// Resolve submits a single action. Like Respond it uses a stable action ID,
// expected revision and the pinned definition's actor and transition rules.
func (s *Service) Resolve(ctx context.Context, cred Credential, boardID int64, response Response) (ResponseResult, error) {
	results, err := s.Respond(ctx, cred, boardID, []Response{response})
	if err != nil {
		return ResponseResult{}, err
	}
	return results[0], nil
}

func reject(r ResponseResult, err error) (ResponseResult, *acceptedFeedback, error) {
	switch {
	case errors.Is(err, ErrConflict):
		r.Outcome = "conflict"
	case errors.Is(err, ErrForbidden):
		r.Outcome = "forbidden"
	case errors.Is(err, ErrNotFound):
		r.Outcome = "not_found"
	case errors.Is(err, ErrClosed):
		r.Outcome = "closed"
	case errors.Is(err, ErrReplyUploadUnavailable):
		r.Outcome = "attachment_unavailable"
	default:
		r.Outcome = "invalid"
	}
	r.Error = err.Error()
	return r, nil, nil
}

func (s *Service) applyResponse(ctx context.Context, tx *sql.Tx, a, caller access, boardID int64, response Response, now time.Time) (ResponseResult, *acceptedFeedback, error) {
	out := ResponseResult{ActionID: response.ActionID, ItemID: response.ItemID}
	if !identifier.MatchString(response.ActionID) || !kindPart.MatchString(response.Action) || response.ItemID <= 0 || response.ExpectedRevision <= 0 ||
		!validText(response.Choice, 4096, false) || !validText(response.Note, 64*1024, false) || !ValidBoardAnnotationEnvelope(response.Annotations) {
		return reject(out, ErrInvalid)
	}
	actor, err := actorFor(ctx, tx, a, response.Actor)
	if errors.Is(err, ErrForbidden) {
		return reject(out, err)
	}
	if err != nil {
		return out, nil, err
	}
	// Quotes are derived output. Do not accept client-invented feedback.
	var actorName string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(display_name,''),id) FROM principals WHERE id=?`, actor).Scan(&actorName); err != nil {
		return out, nil, err
	}
	for _, annotation := range response.Annotations {
		if annotation.Quote != "" || annotation.QuoteTruncated {
			return reject(out, ErrInvalid)
		}
	}
	raw, err := json.Marshal(response)
	if err != nil {
		return out, nil, err
	}
	fingerprint := sha256.Sum256(raw)
	receipt, previous, err := readReceipt(ctx, tx, boardID, a.ID, response.ActionID)
	if err == nil {
		if !bytes.Equal(fingerprint[:], previous) {
			return reject(out, ErrConflict)
		}
		out.Outcome, out.Receipt = receipt.Result, &receipt
		out.AnnotationOutcomes = receipt.AnnotationOutcomes
		return out, nil, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return out, nil, err
	}

	i, err := readItem(ctx, tx, boardID, response.ItemID)
	if errors.Is(err, ErrNotFound) {
		return reject(out, err)
	}
	if err != nil {
		return out, nil, err
	}
	if i.Terminal {
		out.Item = &i
		return reject(out, ErrClosed)
	}
	if err := checkRevision(i, response.ExpectedRevision); err != nil {
		out.Item = &i
		return reject(out, err)
	}
	k, err := s.loadKind(ctx, tx, i.Kind, i.KindVersion)
	if err != nil {
		return out, nil, err
	}
	tr, ok := k.transition(response.Action, i.State)
	if !ok {
		return reject(out, fmt.Errorf("%w: unsupported transition", ErrInvalid))
	}
	extendedDismissNote := tr.Key == "dismiss" && k.Version >= 2 && (k.Key == "decision" || k.Key == "fyi")
	if len(response.Note) > 4096 && !extendedDismissNote {
		return reject(out, ErrInvalid)
	}
	if a.Role != Administrator && (!slices.Contains(tr.Roles, a.Role) || tr.AssigneeOnly && a.Role != Human && i.Assignee != actor) {
		return reject(out, ErrForbidden)
	}
	if a.Role == Agent && tr.AgentAuthorOrAssigneeOnly && i.Author != actor && i.AuthorPrincipal != a.ID && i.Assignee != actor {
		return reject(out, ErrForbidden)
	}
	annotations, outcomes, valid := validateBoardAnnotations(i, k, response.Annotations)
	if !valid {
		out.AnnotationOutcomes = outcomes
		return reject(out, fmt.Errorf("%w: annotations do not match the item revision", ErrInvalid))
	}
	if err := validateFeedback(response, tr, i); err != nil {
		return reject(out, err)
	}
	if len(response.AttachmentIDs) > 0 && (slices.Contains(tr.SilentRoles, a.Role) || i.AuthorPrincipal == onboardingPrincipal) {
		return reject(out, ErrInvalid)
	}
	attachments, err := stagedReplyImages(ctx, tx, caller, a, i, response.AttachmentIDs, now)
	if errors.Is(err, ErrInvalid) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrReplyUploadUnavailable) {
		return reject(out, err)
	}
	if err != nil {
		return out, nil, err
	}
	if i.AuthorPrincipal == onboardingPrincipal && a.ID != onboardingPrincipal {
		switch response.Action {
		case "start", "done", "dropped", "send_back":
			// The theme card is optional, so the human can mark it done.
			if response.Action != "done" || i.Subject != ThemeQuestion {
				return reject(out, ErrForbidden)
			}
		case "dismiss":
			if k.Key == "decision" {
				return reject(out, ErrForbidden)
			}
		case "answer":
			if err := validateSetupAnswer(i, response); err != nil {
				return reject(out, err)
			}
		}
	}

	state, _ := k.state(tr.To)
	if len(response.Fields) > 0 || response.ExpectedGeneration != nil {
		if !state.Terminal {
			return reject(out, ErrInvalid)
		}
		if err := checkIntegrationPatch(caller, k, response.Fields); err != nil {
			return reject(out, err)
		}
		if err := checkGeneration(i, response.ExpectedGeneration); err != nil {
			out.Item = &i
			return reject(out, err)
		}
	}
	if len(response.Fields) > 0 {
		fields := mergeFields(i.Fields, response.Fields)
		if err := s.validateFields(ctx, tx, k, i.BoardID, fields); err != nil {
			if errors.Is(err, ErrInvalid) {
				return reject(out, err)
			}
			return out, nil, err
		}
		setItemFields(&i, k, k, fields)
	}
	originalUpdatedAt := i.UpdatedAt
	result := "transitioned"
	switch tr.Feedback {
	case FeedbackComment:
		result = "commented"
	case FeedbackAnswer:
		result = "answered"
	}
	if tr.Feedback != FeedbackComment {
		i.State, i.Terminal = state.Key, state.Terminal
		setRevision(&i, now, a, actor)
		if tr.StampStart {
			i.StartedAt = &now
			result = "started"
		}
		i.SentBack = nil
		if state.AwaitsAgent {
			result = "sent_back"
			i.SentBack = &SentBack{ActionID: response.ActionID, PrincipalID: a.ID, Revision: response.ExpectedRevision, By: actorName,
				Note: response.Note, Annotations: annotations, AttachmentIDs: response.AttachmentIDs, At: now}
			// The person has seen it and it has left their queue, so it is read and
			// no longer parked. Hosts that judge attention by Read agree.
			i.Read, i.ChangeUnread, i.DeferredAt = true, false, nil
		}
		if i.Terminal {
			result = "resolved"
			i.Outcome, i.Choice, i.Note = response.Action, response.Choice, response.Note
			i.ResolvedBy = actorName
			i.ResolvedByRole = a.Role
			// A stale answer and an unread edit stop mattering once the item closes.
			i.PriorAnswer, i.ChangeUnread = nil, false
		}
		setAttention(&i, k)
		if err := s.saveItem(ctx, tx, a, i, response.ExpectedRevision, response.Action, now); err != nil {
			return out, nil, err
		}
	} else if err := s.emit(ctx, tx, a, i, response.Action, now); err != nil {
		return out, nil, err
	}
	receipt = Receipt{ActionID: response.ActionID, OriginalRevision: response.ExpectedRevision, OriginalUpdatedAt: originalUpdatedAt, Action: response.Action, Result: result,
		Item: i, Choice: response.Choice, Note: response.Note, Annotations: annotations, AnnotationOutcomes: outcomes,
		PrincipalID: a.ID, Actor: actor, RelayedBy: a.relayedBy, At: now}
	raw, err = json.Marshal(receipt)
	if err != nil {
		return out, nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO receipts(board_id,actor_id,action_id,recipient,fingerprint,payload) VALUES(?,?,?,?,?,?)`,
		boardID, a.ID, response.ActionID, i.Assignee, fingerprint[:], string(raw)); err != nil {
		return out, nil, err
	}
	for position, attachment := range attachments {
		if _, err := tx.ExecContext(ctx, `UPDATE reply_attachments SET action_id=?,position=?,session_digest=NULL
			WHERE board_id=? AND principal_id=? AND id=?`, response.ActionID, position, boardID, a.ID, attachment.ID); err != nil {
			return out, nil, err
		}
	}
	receipt.Attachments = attachments
	out.Outcome, out.Receipt, out.AnnotationOutcomes = result, &receipt, outcomes
	if tr.Feedback == FeedbackSilent || slices.Contains(tr.SilentRoles, a.Role) || i.AuthorPrincipal == onboardingPrincipal {
		return out, nil, nil
	}
	ref := ReceiptRef{ActionID: response.ActionID, Action: response.Action, PrincipalID: a.ID, Actor: actorName, ItemID: i.ID, Result: result, AttachmentCount: len(attachments)}
	return out, &acceptedFeedback{recipient: i.Assignee, ref: ref, subject: i.Subject, note: response.Note,
		annotations: len(annotations), kind: i.Kind, sentBack: i.SentBack != nil}, nil
}

func validateFeedback(r Response, tr Transition, i Item) error {
	switch tr.Feedback {
	case FeedbackSilent:
		if r.Note != "" || r.Choice != "" || len(r.Annotations) != 0 || len(r.AttachmentIDs) != 0 {
			return ErrInvalid
		}
	case FeedbackComment:
		if r.Choice != "" || strings.TrimSpace(r.Note) == "" && len(r.Annotations) == 0 && len(r.AttachmentIDs) == 0 {
			return ErrInvalid
		}
	case FeedbackTransition:
		if r.Choice != "" || !tr.AllowAnnotations && len(r.Annotations) != 0 ||
			tr.RequireFeedback && strings.TrimSpace(r.Note) == "" && len(r.Annotations) == 0 && len(r.AttachmentIDs) == 0 {
			return ErrInvalid
		}
	case FeedbackAnswer:
		if tr.OptionsField == "" || i.Fields[tr.OptionsField] == nil {
			if strings.TrimSpace(r.Choice) == "" && strings.TrimSpace(r.Note) == "" {
				return ErrInvalid
			}
			return nil
		}
		structure, err := parseOptions(i.Fields[tr.OptionsField])
		if err != nil {
			return err
		}
		if r.Choice == "other" {
			if strings.TrimSpace(r.Note) == "" {
				return ErrInvalid
			}
			return nil
		}
		for _, opt := range structure.Options {
			if opt.ID == r.Choice {
				if structure.RequireAlternateNote && opt.ID != structure.Recommended && strings.TrimSpace(r.Note) == "" {
					return ErrInvalid
				}
				return nil
			}
		}
		return ErrInvalid
	}
	return nil
}

func readReceipt(ctx context.Context, tx *sql.Tx, boardID int64, principalID, actionID string) (Receipt, []byte, error) {
	var receipt Receipt
	var raw string
	var fingerprint []byte
	err := tx.QueryRowContext(ctx, `WITH matches AS (
		SELECT fingerprint,payload,board_id,actor_id,action_id FROM receipts
		UNION ALL SELECT fingerprint,payload,board_id,actor_id,action_id FROM imported_receipts
	) SELECT fingerprint,payload FROM matches WHERE board_id=? AND actor_id=? AND action_id=?`,
		boardID, principalID, actionID).Scan(&fingerprint, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return receipt, nil, ErrNotFound
	}
	if err != nil {
		return receipt, nil, err
	}
	err = json.Unmarshal([]byte(raw), &receipt)
	if err == nil {
		receipt.Attachments, err = receiptImages(ctx, tx, boardID, principalID, actionID)
	}
	return receipt, fingerprint, err
}

// GetReceipt permits the submitting principal or the authorized feedback
// recipient to recover the complete response. An empty author means caller.
func (s *Service) GetReceipt(ctx context.Context, cred Credential, boardID int64, author, actionID string) (Receipt, error) {
	return authorized(ctx, s, cred, 0, func(tx *sql.Tx, a access) (Receipt, error) {
		author, err := s.receiptAccess(ctx, tx, a, boardID, author, actionID)
		if err != nil {
			return Receipt{}, err
		}
		receipt, _, err := readReceipt(ctx, tx, boardID, author, actionID)
		return receipt, err
	})
}

func (s *Service) receiptAccess(ctx context.Context, tx *sql.Tx, a access, boardID int64, author, actionID string) (string, error) {
	if _, err := s.boardFor(ctx, tx, a, boardID); err != nil {
		return "", err
	}
	if author == "" {
		author = a.ID
	}
	if !identifier.MatchString(author) || !identifier.MatchString(actionID) {
		return "", ErrInvalid
	}
	if author == a.ID {
		if !a.has(GrantRespond) {
			return "", ErrForbidden
		}
	} else if a.Role != Administrator {
		if !a.has(GrantInbox) {
			return "", ErrForbidden
		}
		var allowed bool
		err := tx.QueryRowContext(ctx, `WITH matches AS (
				SELECT board_id,actor_id,action_id,recipient FROM receipts
				UNION ALL SELECT board_id,actor_id,action_id,recipient FROM imported_receipts
			) SELECT EXISTS(SELECT 1 FROM matches WHERE board_id=? AND actor_id=? AND action_id=? AND recipient=?)`,
			boardID, author, actionID, a.ID).Scan(&allowed)
		if err != nil {
			return "", err
		}
		if !allowed {
			return "", ErrNotFound
		}
	}
	return author, nil
}
