package mcp

import (
	"context"

	"github.com/argus-foundry/takk/internal/board"
)

type listBoardsInput struct {
	AfterID int64 `json:"after_id,omitempty"`
	Limit   int   `json:"limit,omitempty"`
}

type boardsOutput struct {
	Boards []board.Board `json:"boards"`
}

type createBoardInput struct {
	Name             string `json:"name"`
	SelectForSession bool   `json:"select_for_session,omitempty"`
}

type boardInput struct {
	BoardID int64 `json:"board_id"`
}

type selectionOutput struct {
	Selected bool `json:"selected"`
}

type kindsInput struct {
	BoardID int64 `json:"board_id,omitempty"`
}

type kindsOutput struct {
	BoardID int64        `json:"board_id"`
	Kinds   []board.Kind `json:"kinds"`
}

func addBoardTools(server toolServer, service *board.Service) {
	addTool(server, "board_list_boards", "List boards you can access, including archived boards marked archived. Continue with the last board id as after_id.",
		func(ctx context.Context, cred board.Credential, in listBoardsInput) (boardsOutput, error) {
			boards, err := service.ListBoards(ctx, cred, in.AfterID, in.Limit)
			return boardsOutput{Boards: boards}, err
		})
	addTool(server, "board_create", "Create a named board if permitted. Set select_for_session to make it the default for this session.",
		func(ctx context.Context, cred board.Credential, in createBoardInput) (board.Board, error) {
			return service.CreateBoard(ctx, cred, in.Name, in.SelectForSession)
		})
	addTool(server, "board_select", "Select an accessible board as the default for this session. Use board_id zero to restore the configured default.",
		func(ctx context.Context, cred board.Credential, in boardInput) (selectionOutput, error) {
			err := service.SelectBoard(ctx, cred, in.BoardID)
			return selectionOutput{Selected: in.BoardID != 0}, err
		})
	addTool(server, "board_unarchive", "Return an archived board to the review rail without posting. "+
		"Boards marked archived in board_list_boards still accept posts, which also unarchive them.",
		func(ctx context.Context, cred board.Credential, in boardInput) (board.Board, error) {
			return service.UnarchiveBoard(ctx, cred, in.BoardID)
		})
	addTool(server, "board_kinds", "Discover enabled kinds, field schemas, workflows and purpose guidance for the selected or specified board. "+
		"Check this before choosing a kind or setting kind-specific fields.",
		func(ctx context.Context, cred board.Credential, in kindsInput) (kindsOutput, error) {
			id := in.BoardID
			if id == 0 {
				b, err := service.ResolveBoard(ctx, cred, 0)
				if err != nil {
					return kindsOutput{}, err
				}
				id = b.ID
			}
			kinds, err := service.Kinds(ctx, cred, id)
			return kindsOutput{BoardID: id, Kinds: kinds}, err
		})
}
