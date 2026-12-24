package board

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"time"

	_ "golang.org/x/image/webp"
)

const MaxReplyImageBytes = 25 << 20

type ReplyAttachment struct {
	ID        string `json:"id"`
	MediaType string `json:"media_type"`
	Size      int    `json:"size"`
}

type ReplyImage struct {
	MediaType string
	Data      []byte
}

func pruneReplyUploads(ctx context.Context, tx *sql.Tx, now time.Time) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM reply_attachments WHERE action_id IS NULL AND expires_at<=?`, now.UnixNano())
	return err
}

func (s *Service) StageReplyImage(ctx context.Context, cred Credential, boardID, itemID, revision int64, id string, data []byte) error {
	if !cred.browser {
		return ErrForbidden
	}
	if !identifier.MatchString(id) || revision < 1 || len(data) == 0 || len(data) > MaxReplyImageBytes {
		return ErrInvalid
	}
	dimensions, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || dimensions.Width < 1 || dimensions.Height < 1 ||
		dimensions.Width > 8192 || dimensions.Height > 8192 || dimensions.Width*dimensions.Height > 32*1024*1024 {
		return fmt.Errorf("%w: invalid or oversized image canvas", ErrInvalid)
	}
	switch format {
	case "png", "jpeg", "gif", "webp":
	default:
		return ErrInvalid
	}
	// Decode one frame to reject truncated or corrupt images within the canvas budget.
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("%w: corrupt image", ErrInvalid)
	}
	_, err = authorized(ctx, s, cred, GrantRespond, func(tx *sql.Tx, a access) (struct{}, error) {
		var zero struct{}
		if _, err := s.boardFor(ctx, tx, a, boardID); err != nil {
			return zero, err
		}
		item, err := readItem(ctx, tx, boardID, itemID)
		if err != nil {
			return zero, err
		}
		if item.Terminal {
			return zero, ErrClosed
		}
		if revision != item.Revision || revision <= item.RedactedThroughRevision {
			return zero, ErrConflict
		}
		now := time.Now()
		if err := pruneReplyUploads(ctx, tx, now); err != nil {
			return zero, err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO reply_attachments
			(board_id,item_id,principal_id,id,revision,session_digest,expires_at,media_type,data)
			VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(board_id,principal_id,id) DO UPDATE SET expires_at=excluded.expires_at
			WHERE reply_attachments.action_id IS NULL AND reply_attachments.item_id=excluded.item_id
			AND reply_attachments.revision=excluded.revision AND reply_attachments.session_digest=excluded.session_digest
			AND reply_attachments.data=excluded.data`, boardID, itemID, a.ID, id, revision, a.reviewDigest[:],
			now.Add(24*time.Hour).UnixNano(), "image/"+format, data)
		if err != nil {
			return zero, err
		}
		n, err := result.RowsAffected()
		if err == nil && n == 0 {
			err = ErrConflict
		}
		return zero, err
	})
	return err
}

func stagedReplyImages(ctx context.Context, tx *sql.Tx, caller, a access, item Item, ids []string, now time.Time) ([]ReplyAttachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if caller.reviewDigest == ([32]byte{}) || item.Revision <= item.RedactedThroughRevision {
		return nil, ErrForbidden
	}
	seen := make(map[string]bool, len(ids))
	images := make([]ReplyAttachment, 0, len(ids))
	for _, id := range ids {
		if !identifier.MatchString(id) || seen[id] {
			return nil, ErrInvalid
		}
		seen[id] = true
		image := ReplyAttachment{ID: id}
		err := tx.QueryRowContext(ctx, `SELECT media_type,length(data) FROM reply_attachments
			WHERE board_id=? AND principal_id=? AND id=? AND item_id=? AND revision=? AND session_digest=?
				AND action_id IS NULL AND expires_at>?`, item.BoardID, a.ID, id, item.ID, item.Revision, caller.reviewDigest[:],
			now.UnixNano()).Scan(&image.MediaType, &image.Size)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrReplyUploadUnavailable
		}
		if err != nil {
			return nil, err
		}
		images = append(images, image)
	}
	return images, nil
}

var ErrReplyUploadUnavailable = errors.New("an image upload is unavailable")

func receiptImages(ctx context.Context, tx *sql.Tx, boardID int64, author, actionID string) ([]ReplyAttachment, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,media_type,length(data) FROM reply_attachments
		WHERE board_id=? AND principal_id=? AND action_id=? ORDER BY position`, boardID, author, actionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var images []ReplyAttachment
	for rows.Next() {
		var image ReplyAttachment
		if err := rows.Scan(&image.ID, &image.MediaType, &image.Size); err != nil {
			return nil, err
		}
		images = append(images, image)
	}
	return images, rows.Err()
}

// sentBackImage reports whether an image is part of the reason an item on a
// board this person can read currently shows as sent back.
func (s *Service) sentBackImage(ctx context.Context, tx *sql.Tx, a access, boardID int64, sender, actionID, id string) (bool, error) {
	if a.Role != Human || !a.has(GrantRead) {
		return false, nil
	}
	if _, err := s.boardFor(ctx, tx, a, boardID); err != nil {
		return false, err
	}
	var shown bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM items i, json_each(i.payload,'$.sent_back.attachment_ids') f
		WHERE i.board_id=? AND json_extract(i.payload,'$.sent_back.principal_id')=?
		AND json_extract(i.payload,'$.sent_back.action_id')=? AND f.value=?)`, boardID, sender, actionID, id).Scan(&shown)
	return shown, err
}

func (s *Service) GetReplyImage(ctx context.Context, cred Credential, boardID int64, author, actionID, id string) (ReplyImage, error) {
	return s.getReplyImage(ctx, cred, boardID, author, actionID, id, false)
}

func (s *Service) GetAgentReplyImage(ctx context.Context, cred Credential, boardID int64, author, actionID, id string) (ReplyImage, error) {
	return s.getReplyImage(ctx, cred, boardID, author, actionID, id, true)
}

func (s *Service) getReplyImage(ctx context.Context, cred Credential, boardID int64, author, actionID, id string, forAgent bool) (ReplyImage, error) {
	return authorized(ctx, s, cred, 0, func(tx *sql.Tx, a access) (ReplyImage, error) {
		var image ReplyImage
		sender := author
		author, err := s.receiptAccess(ctx, tx, a, boardID, author, actionID)
		if err != nil {
			// Everyone who can read a sent-back item sees why it was sent back.
			if forAgent || (!errors.Is(err, ErrForbidden) && !errors.Is(err, ErrNotFound)) {
				return image, err
			}
			shown, showErr := s.sentBackImage(ctx, tx, a, boardID, sender, actionID, id)
			if showErr != nil {
				return image, showErr
			}
			if !shown {
				return image, err
			}
			author = sender
		}
		if !identifier.MatchString(id) {
			return image, ErrInvalid
		}
		const attachment = ` WHERE board_id=? AND principal_id=? AND action_id=? AND id=?`
		var cached bool
		if forAgent {
			err = tx.QueryRowContext(ctx, `SELECT COALESCE(agent_media_type,media_type),
				COALESCE(agent_data,data),agent_data IS NOT NULL FROM reply_attachments`+attachment,
				boardID, author, actionID, id).Scan(&image.MediaType, &image.Data, &cached)
		} else {
			err = tx.QueryRowContext(ctx, `SELECT media_type,data FROM reply_attachments`+attachment,
				boardID, author, actionID, id).Scan(&image.MediaType, &image.Data)
		}
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNotFound
		}
		if err != nil || !forAgent || cached {
			return image, err
		}
		derived, err := deriveAgentReplyImage(image)
		if err != nil || derived.Data == nil {
			return image, err
		}
		// Keep the cache on the same row so redaction and cascades remove both copies.
		_, err = tx.ExecContext(ctx, `UPDATE reply_attachments SET agent_media_type=?,agent_data=?`+attachment,
			derived.MediaType, derived.Data, boardID, author, actionID, id)
		return derived, err
	})
}
