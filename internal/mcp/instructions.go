package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/argus-foundry/takk/internal/board"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// coreRules opens the server instructions for every session.
const coreRules = `Use this board to leave things for the human and get their answers back. Post to it instead of stopping to ask in chat when the human may not be watching, or when the answer should outlive this session.

Core rules:
- Use the board tools for every board operation. Never call the board through raw HTTP.
- Pick the kind whose guidance below fits. One question or topic per item; several unrelated questions are several items.
- Call board_list before posting so you do not ask twice.
- For a decision, write the question as the subject, explain the situation in the body, give 2 to 4 options with what happens if each is chosen, and recommend one. Put them in fields.options.options as {id, label, summary, upside, downside} entries, with fields.options.recommended (an option id) and fields.options.reason; board_kinds shows the exact shape.
- Keep every string value plain: do not put a double quote inside a subject, body or option text (write 'real product' or use curly quotes), because one unescaped double quote makes the whole call unparseable. Escape a newline in a body as \n.
- On an action, set fields.blocking to true or false. A trigger on a blocking action only describes the condition; on a non-blocking one the item waits until the trigger is met.
- Never use board_resolve to answer your own decision. The human's answer resolves it.
- A sent-back action or todo (its notice says SENT BACK, the item carries sent_back) was NOT done, and a sent-back todo was not started: the human could not or would not do it. Read the reason, then rewrite it with board_update, post a replacement and dismiss it, or resolve it as done only if you completed the work another way. Never treat it as done.
- Read answers with board_answers and recover full feedback with board_receipt. Fetch relevant images with board_receipt_attachment before calling board_acknowledge with the notice ids you handled.`

const staleNotice = "These instructions were fixed when this session started. The human can change kinds at any time in Settings, and a board can enable a different set, so call board_kinds if unsure: the list may have changed."

// instructionsLimit keeps the guidance small enough for a client's context.
// Kinds past it are listed by key only.
const instructionsLimit = 24 << 10

// Instructions renders the server instructions for the kinds agents can use.
func Instructions(kinds []board.Kind) string {
	var b strings.Builder
	b.WriteString(coreRules)
	b.WriteString("\n\nKinds you can post:\n")
	var skipped []string
	for _, k := range kinds {
		section := fmt.Sprintf("\n## %s (%s)\n%s\n", oneLine(k.Label), k.Key, strings.TrimSpace(k.Purpose))
		if b.Len()+len(section)+len(staleNotice) > instructionsLimit {
			skipped = append(skipped, k.Key)
			continue
		}
		b.WriteString(section)
	}
	if len(kinds) == 0 {
		b.WriteString("\nNo kinds are on. Ask the human to turn one on in Settings.\n")
	}
	if len(skipped) != 0 {
		fmt.Fprintf(&b, "\nMore kinds, without guidance here: %s. Call board_kinds for their guidance.\n", strings.Join(skipped, ", "))
	}
	b.WriteString("\n")
	b.WriteString(staleNotice)
	return b.String()
}

// unreachableInstructions is returned when the kinds cannot be read.
func unreachableInstructions() string {
	return coreRules + "\n\nThe kinds could not be read when this session started, so they are not listed here. Call board_kinds to see the kinds you can post and when to use each one."
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// serviceInstructions renders instructions from the current catalog.
func serviceInstructions(service *board.Service) func(context.Context) string {
	return func(ctx context.Context) string {
		kinds, err := service.GuidanceKinds(ctx)
		if err != nil {
			return unreachableInstructions()
		}
		return Instructions(kinds)
	}
}

// withInstructions sets the instructions in each initialize and discover
// result, so a new session sees the kinds as they are when it starts.
func withInstructions(instructions func(context.Context) string) sdk.Middleware {
	return func(next sdk.MethodHandler) sdk.MethodHandler {
		return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
			result, err := next(ctx, method, req)
			if err != nil {
				return result, err
			}
			switch r := result.(type) {
			case *sdk.InitializeResult:
				r.Instructions = instructions(ctx)
			case *sdk.DiscoverResult:
				r.Instructions = instructions(ctx)
			}
			return result, nil
		}
	}
}
