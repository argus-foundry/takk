package mcp

import (
	"context"
	"fmt"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Keep waits below the 60-second default client deadlines.
const maxWaitSeconds = 30

type answersInput struct {
	BoardID     int64  `json:"board_id"`
	Cursor      string `json:"cursor,omitempty" jsonschema:"Opaque board event cursor from board_list or a previous poll."`
	Limit       int    `json:"limit,omitempty"`
	WaitSeconds int    `json:"wait_seconds,omitempty" jsonschema:"Wait for up to this many seconds (0–30). Default is immediate."`
}

type answersOutput struct {
	board.EventPage
	Notices []board.Notice `json:"notices"`
}

type acknowledgeInput struct {
	BoardID   int64   `json:"board_id"`
	NoticeIDs []int64 `json:"notice_ids"`
}

type acknowledgeOutput struct {
	Acknowledged int `json:"acknowledged"`
}

type receiptInput struct {
	BoardID     int64  `json:"board_id"`
	ActionID    string `json:"action_id"`
	PrincipalID string `json:"principal_id,omitempty" jsonschema:"Principal id from the notice feedback reference. Defaults to the caller."`
}

type imageInput struct {
	BoardID      int64  `json:"board_id"`
	ActionID     string `json:"action_id"`
	PrincipalID  string `json:"principal_id"`
	AttachmentID string `json:"attachment_id"`
}

func addDeliveryTools(server toolServer, service *board.Service) {
	addTool(server, "board_answers", "Pull pending human answers and feedback, plus board event updates. Save the event cursor for the next poll. "+
		"If more is true, continue from the returned cursor. If resnapshot is true, use board_list for a fresh snapshot and cursor. "+
		"A comment can leave the item open. SENT BACK means an action was not done and is waiting on you: never treat it as done. Read board_receipt for notes, annotations and image attachments. Fetch relevant images before acknowledging each handled notice with board_acknowledge.",
		func(ctx context.Context, cred board.Credential, in answersInput) (answersOutput, error) {
			return answers(ctx, service, cred, in)
		})
	addTool(server, "board_acknowledge", "Acknowledge only the notice ids you have handled on the given board. Unacknowledged notices remain available.",
		func(ctx context.Context, cred board.Credential, in acknowledgeInput) (acknowledgeOutput, error) {
			count, err := service.Acknowledge(ctx, cred, in.BoardID, in.NoticeIDs)
			return acknowledgeOutput{Acknowledged: count}, err
		})
	addTool(server, "board_receipt", "Read full feedback using board_id and the principal_id and action_id from a notice. Review each annotation. "+
		"A result of sent_back means the action was not done: the note, annotations and images are the reason. "+
		"Deletion suggestions leave the item text intact. Fetch attached images with board_receipt_attachment.",
		func(ctx context.Context, cred board.Credential, in receiptInput) (board.Receipt, error) {
			return service.GetReceipt(ctx, cred, in.BoardID, in.PrincipalID, in.ActionID)
		})
	addToolResult(server, "board_receipt_attachment", "Fetch one attached image using the receipt's board, submitting principal, action and attachment IDs. Images are limited to 2048 pixels on the long edge and 3.5 MiB before base64 encoding.",
		func(ctx context.Context, cred board.Credential, in imageInput) (*sdk.CallToolResult, any, error) {
			image, err := service.GetAgentReplyImage(ctx, cred, in.BoardID, in.PrincipalID, in.ActionID, in.AttachmentID)
			if err != nil {
				return nil, nil, err
			}
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.ImageContent{Data: image.Data, MIMEType: image.MediaType}}}, nil, nil
		})
}

func answers(ctx context.Context, service *board.Service, cred board.Credential, in answersInput) (answersOutput, error) {
	if in.WaitSeconds < 0 || in.WaitSeconds > maxWaitSeconds {
		return answersOutput{}, fmt.Errorf("%w: wait_seconds must be between 0 and %d", board.ErrInvalid, maxWaitSeconds)
	}
	read := func() (answersOutput, error) {
		page, err := service.Events(ctx, cred, in.BoardID, in.Cursor, in.Limit)
		if err != nil {
			return answersOutput{}, err
		}
		notices, err := service.Inbox(ctx, cred, in.BoardID, in.Limit)
		return answersOutput{EventPage: page, Notices: notices}, err
	}
	if in.WaitSeconds == 0 {
		return read()
	}
	timer := time.NewTimer(time.Duration(in.WaitSeconds) * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		page, err := read()
		if err != nil || page.Resnapshot || len(page.Events) > 0 || len(page.Notices) > 0 {
			return page, err
		}
		select {
		case <-ctx.Done():
			return answersOutput{}, ctx.Err()
		case <-timer.C:
			return read()
		case <-ticker.C:
		}
	}
}
