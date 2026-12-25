package mcp

import (
	"context"
	"fmt"

	"github.com/argus-foundry/takk/internal/board"
)

const bodyGuidance = "Write every string value as plain text with no double quotes inside it (use single or curly quotes), because one unescaped double quote makes the whole call unparseable. " +
	"Format the body for scanning. Open with one short sentence naming the ask or outcome, leave a blank line, then use one fact per \"- **Label:** detail\" bullet. Indent sub-bullets two spaces and use numbered lists for ordered steps. Give each link its own bullet."

type postInput struct {
	BoardID int64 `json:"board_id,omitempty" jsonschema:"Use the current board selection or default when omitted."`
	board.PostInput
}

type updateInput struct {
	ItemID   int64 `json:"item_id"`
	Revision int64 `json:"expected_revision"`
	board.UpdateInput
}

type resolveInput struct {
	BoardID int64 `json:"board_id"`
	board.Response
}

type listInput struct {
	BoardID         int64  `json:"board_id,omitempty"`
	Kind            string `json:"kind,omitempty"`
	State           string `json:"state,omitempty"`
	IncludeClosed   bool   `json:"include_closed,omitempty"`
	IncludeDeferred bool   `json:"include_deferred,omitempty"`
	AfterID         int64  `json:"after_id,omitempty"`
	Limit           int    `json:"limit,omitempty"`
}

func addItemTools(server toolServer, service *board.Service) {
	addTool(server, "board_post", "Post an item for human attention or future work. Use board_kinds to discover the kinds and their fields. "+
		"Use decision for a choice that determines how work proceeds, fyi for information, action for a concrete human step, and todo for future work. "+
		"For an action, set fields.blocking to true when work is stuck now or false when the step can wait. fields.command holds a command to run and fields.trigger a condition; a trigger on a blocking action is only a description, and on a non-blocking action or a todo the item waits until the trigger is met. "+
		"For a decision with distinct choices, put 2–4 structured choices in fields.options.options with id, label, summary, upside and downside. "+
		"Set fields.options.recommended to an option id and fields.options.reason to the reason for recommending it. "+
		`Example: {"kind":"decision","subject":"Ship the migration tonight?","body":"...","fields":{"options":{"options":[{"id":"ship","label":"Ship tonight","summary":"Runs at 22:00","upside":"Done early","downside":"Little time to watch it"},{"id":"wait","label":"Wait until Monday","summary":"Runs with the team online","upside":"Safer","downside":"Two more days"}],"recommended":"wait","reason":"We can watch it."}}}. `+
		"A plain array under fields.options, with fields.recommended and fields.reason beside it, is also accepted. Keep the body focused on the situation. "+bodyGuidance,
		func(ctx context.Context, cred board.Credential, in postInput) (board.Item, error) {
			normalizeOptions(in.Fields)
			return service.Post(ctx, cred, in.BoardID, in.PostInput)
		})
	addTool(server, "board_list", "List current items, counts, and the event cursor for the selected or specified board. "+
		"Use kind or state to filter, include_closed for resolved history and include_deferred for deferred items. Continue with next_id as after_id. "+
		"An item with sent_back is an action the human returned without doing it: it is waiting on you, and sent_back holds their reason. Counts report these as returned, not open.",
		func(ctx context.Context, cred board.Credential, in listInput) (board.Snapshot, error) {
			return service.List(ctx, cred, in.BoardID, board.ListFilter{Kind: in.Kind, State: in.State,
				IncludeClosed: in.IncludeClosed, IncludeDeferred: in.IncludeDeferred, AfterID: in.AfterID, Limit: in.Limit})
		})
	addTool(server, "board_update", "Update a current item using the revision returned by board_list. Rewrite the subject or body when new information supersedes it. "+
		"Field keys omitted from the patch are preserved. To clear structured options, send fields.options as null. "+
		"Material edits can mark an item unread, and the human sees what changed beside the previous version. "+
		"Any change you author to a sent-back action or todo returns it to the human as open and unread, so rewrite it to deal with their reason. "+
		"When you materially edit an item the human is reviewing, especially a decision, set change_note to what changed and why in one or two plain sentences (at most 480 bytes). "+
		"Set redact_previous to remove the stored comparison and covered historical copies. Use it with the edit that removes sensitive text or by itself at the current revision. "+
		"A decision the human already answered is closed. To revise it, make a material edit and set reopen_answered to true: the same item returns to the human's queue unread, "+
		"and the earlier answer is kept as history and shown as stale, not as the current answer. Reopen only when the change could alter the answer, and expect a new answer before acting on the revised question. "+
		bodyGuidance,
		func(ctx context.Context, cred board.Credential, in updateInput) (board.Item, error) {
			normalizeOptions(in.Fields)
			return service.UpdateAuthored(ctx, cred, in.ItemID, in.Revision, in.UpdateInput)
		})
	addTool(server, "board_resolve", "Apply an allowed transition to an item using its current revision. Use done for a completed action or todo, "+
		"or dropped for a todo that should be closed. Never use done to clear a sent-back action or todo unless the work was completed another way; "+
		"after posting a replacement, close the original with dismiss. Use the kind definition to find supported transitions and act on human feedback before settling follow-up. "+
		"Generate a stable action_id and reuse it when retrying the same action after an uncertain result.",
		func(ctx context.Context, cred board.Credential, in resolveInput) (board.ResponseResult, error) {
			result, err := service.Resolve(ctx, cred, in.BoardID, in.Response)
			if err == nil && result.Error != "" {
				err = fmt.Errorf("%s: %s", result.Outcome, result.Error)
				// Rejected actions already contain a service-defined public error.
				return result, &actionError{err}
			}
			return result, err
		})
}

type actionError struct{ error }
