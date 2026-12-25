package board

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

func (input UpdateInput) editsContent() bool {
	return input.Subject != nil || input.Body != nil || input.Kind != "" || len(input.Fields) != 0 ||
		input.ForceRefresh || input.IntegrationOnlyUpdate || input.ExpectedGeneration != nil
}

func (s *Service) redactExistingChange(ctx context.Context, tx *sql.Tx, a access, i Item) (Item, error) {
	if i.ChangeRedacted || i.ChangeRevision == 0 {
		return i, nil
	}
	change, err := readChange(ctx, tx, i)
	if err != nil {
		return Item{}, err
	}
	return s.redactChange(ctx, tx, a, i, i.Revision, change, time.Now().UTC())
}

func (s *Service) redactChange(ctx context.Context, tx *sql.Tx, a access, i Item, expected int64, change ItemChange, now time.Time) (Item, error) {
	i.ChangeRedacted = true
	i.RedactedThroughRevision = max(i.RedactedThroughRevision, change.Before.Revision)
	redactPriorAnswer(i.PriorAnswer, i.RedactedThroughRevision)
	// Imported item annotations have no source revision. Their text can
	// survive edits to the live item and be copied into newer receipts.
	redactAnnotationSources(i.Annotations, &i.AnnotationSourcesRedacted)
	redactSentBack(i.SentBack, i.RedactedThroughRevision)
	if err := s.saveItem(ctx, tx, a, i, expected, "change_redacted", now); err != nil {
		return Item{}, err
	}
	marker := ItemChange{ItemID: i.ID, Revision: i.ChangeRevision, Redacted: true, At: change.At, Reopened: change.Reopened}
	if err := saveChange(ctx, tx, i, marker); err != nil {
		return Item{}, err
	}
	if err := redactReceipts(ctx, tx, i); err != nil {
		return Item{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM reply_attachments WHERE board_id=? AND item_id=? AND revision<=?`,
		i.BoardID, i.ID, i.RedactedThroughRevision); err != nil {
		return Item{}, err
	}
	if err := redactNotices(ctx, tx, i); err != nil {
		return Item{}, err
	}
	return i, nil
}

func redactPriorAnswer(prior *PriorAnswer, through int64) bool {
	if prior == nil || prior.ChoiceLabel == "" || prior.Revision > through {
		return false
	}
	prior.ChoiceLabel = ""
	return true
}

// redactSentBack removes text and image references copied from covered revisions.
// The person's own note stays, as it does in receipts.
func redactSentBack(sent *SentBack, through int64) bool {
	if sent == nil || sent.Revision > through {
		return false
	}
	changed := len(sent.AttachmentIDs) != 0
	sent.AttachmentIDs = nil
	return redactAnnotationSources(sent.Annotations, &sent.AnnotationSourcesRedacted) || changed
}

func redactAnnotationSources(annotations []Annotation, marked *bool) bool {
	if len(annotations) == 0 {
		return false
	}
	changed := !*marked
	*marked = true
	for j := range annotations {
		a := &annotations[j]
		changed = changed || a.Quote != "" || a.Prefix != "" || a.Suffix != "" || a.SelectedTextHash != "" || a.QuoteTruncated
		a.Quote, a.Prefix, a.Suffix, a.SelectedTextHash = "", "", "", ""
		a.QuoteTruncated = false
	}
	return changed
}

func redactReceipts(ctx context.Context, tx *sql.Tx, i Item) error {
	for _, table := range []string{"receipts", "imported_receipts"} {
		// Table names are constants. Include newer receipts because a reopened item's
		// snapshot can carry a label copied from the previous answer.
		rows, err := tx.QueryContext(ctx, `SELECT actor_id,action_id,payload FROM `+table+
			` WHERE board_id=? AND json_extract(payload,'$.item.id')=?`, i.BoardID, i.ID)
		if err != nil {
			return err
		}
		type edit struct{ actor, action, payload string }
		var edits []edit
		for rows.Next() {
			var row edit
			if err := rows.Scan(&row.actor, &row.action, &row.payload); err != nil {
				rows.Close()
				return err
			}
			var receipt Receipt
			if err := json.Unmarshal([]byte(row.payload), &receipt); err != nil {
				rows.Close()
				return err
			}
			through := i.RedactedThroughRevision
			changed := redactPriorAnswer(receipt.Item.PriorAnswer, through)
			changed = redactAnnotationSources(receipt.Item.Annotations, &receipt.Item.AnnotationSourcesRedacted) || changed
			changed = redactSentBack(receipt.Item.SentBack, through) || changed
			covered := receipt.OriginalRevision <= through || receipt.Item.Revision > 0 && receipt.Item.Revision <= through
			if covered {
				changed = redactAnnotationSources(receipt.Annotations, &receipt.AnnotationSourcesRedacted) || changed
				changed = changed || !receipt.ItemRedacted || receipt.Item.Subject != "" || receipt.Item.Body != "" || len(receipt.Item.Fields) != 0
				receipt.ItemRedacted = true
				receipt.Item.Subject, receipt.Item.Body, receipt.Item.Fields = "", "", nil
			}
			if changed {
				raw, err := json.Marshal(receipt)
				if err != nil {
					rows.Close()
					return err
				}
				row.payload = string(raw)
				edits = append(edits, row)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, row := range edits {
			if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET payload=? WHERE board_id=? AND actor_id=? AND action_id=?`,
				row.payload, i.BoardID, row.actor, row.action); err != nil {
				return err
			}
		}
	}
	return nil
}

func redactNotices(ctx context.Context, tx *sql.Tx, i Item) error {
	rows, err := tx.QueryContext(ctx, `SELECT r.notice_id,r.recipient,r.payload
		FROM notice_recipients r JOIN notices n ON n.id=r.notice_id
		WHERE n.board_id=? AND EXISTS (
			SELECT 1 FROM json_each(r.payload,'$.feedback') f WHERE json_extract(f.value,'$.item_id')=?
		)`, i.BoardID, i.ID)
	if err != nil {
		return err
	}
	type row struct {
		id                 int64
		recipient, payload string
	}
	var notices []row
	for rows.Next() {
		var n row
		if err := rows.Scan(&n.id, &n.recipient, &n.payload); err != nil {
			rows.Close()
			return err
		}
		notices = append(notices, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, n := range notices {
		var notice Notice
		if err := json.Unmarshal([]byte(n.payload), &notice); err != nil {
			return err
		}
		var entries []acceptedFeedback
		affected := false
		for index, ref := range notice.Feedback {
			receipt, _, err := readReceipt(ctx, tx, i.BoardID, ref.PrincipalID, ref.ActionID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			if ref.ItemID == i.ID && (receipt.ItemRedacted || errors.Is(err, ErrNotFound)) {
				affected = true
			}
			if ref.ItemID == i.ID && ref.AttachmentCount != len(receipt.Attachments) {
				ref.AttachmentCount = len(receipt.Attachments)
				notice.Feedback[index] = ref
				affected = true
			}
			subject := receipt.Item.Subject
			if receipt.ItemRedacted {
				subject = "Previous version redacted"
			}
			entries = append(entries, acceptedFeedback{ref: ref, subject: subject, note: receipt.Note,
				annotations: len(receipt.Annotations), kind: receipt.Item.Kind, sentBack: receipt.Item.SentBack != nil})
		}
		if affected {
			notice.Summary = feedbackSummary(entries)
			raw, err := json.Marshal(notice)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE notice_recipients SET payload=? WHERE notice_id=? AND recipient=?`, string(raw), n.id, n.recipient); err != nil {
				return err
			}
		}
	}
	return nil
}
