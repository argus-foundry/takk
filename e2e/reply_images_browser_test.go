//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"image"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDecideReplyImages(t *testing.T) {
	requireChromium(t)
	for _, browser := range []string{"chromium", "webkit"} {
		t.Run(browser, func(t *testing.T) {
			for _, storage := range []string{"available", "open-fails", "write-fails"} {
				if browser == "webkit" && storage == "available" {
					// Some WebKit profiles cannot use IndexedDB at all.
					continue
				}
				t.Run(storage, func(t *testing.T) {
					checkDecideReplyImages(t, browser, storage)
				})
			}
		})
	}
}

func checkDecideReplyImages(t *testing.T, browser, storage string) {
	t.Helper()
	f, _ := setup(t)
	agent := f.httpMCP(t)
	item := call[board.Item](t, agent, "board_post", decision("What does the screenshot show?"))
	runBrowser(t, f, "reply-images.cjs", args{
		"launch": f.reviewURL(t).String(), "item": item, "boardPath": f.boardPath,
		"browser": browser, "storage": storage,
	})
	inbox := call[answers](t, agent, "board_answers", args{"board_id": f.boardID})
	if len(inbox.Notices) != 1 || len(inbox.Notices[0].Feedback) != 1 {
		t.Fatalf("expected one feedback notice, got %+v", inbox.Notices)
	}
	ref := inbox.Notices[0].Feedback[0]
	keys := args{"board_id": f.boardID, "principal_id": ref.PrincipalID, "action_id": ref.ActionID}
	receipt := call[board.Receipt](t, agent, "board_receipt", keys)
	if len(receipt.Attachments) != 3 || ref.AttachmentCount != 3 || receipt.Item.Terminal {
		t.Fatalf("expected an open comment with three images: %+v", receipt)
	}
	keys["attachment_id"] = receipt.Attachments[0].ID
	proxy := connect(t, &sdk.CommandTransport{Command: f.command(context.Background(), f.agent, "mcp")})
	for _, client := range []*sdk.ClientSession{agent, proxy} {
		result, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: "board_receipt_attachment", Arguments: keys})
		check(t, err)
		if result.IsError || len(result.Content) != 1 {
			t.Fatalf("expected one native image block, got %+v", result)
		}
		image, ok := result.Content[0].(*sdk.ImageContent)
		if !ok || len(image.Data) == 0 || len(image.Data) > 7<<19 || image.MIMEType != "image/jpeg" {
			t.Fatalf("expected a bounded JPEG image")
		}
		checkAgentImageDimensions(t, image.Data)
	}
}

func checkAgentImageDimensions(t *testing.T, data []byte) {
	t.Helper()
	dimensions, _, err := image.DecodeConfig(bytes.NewReader(data))
	check(t, err)
	if max(dimensions.Width, dimensions.Height) > 2048 {
		t.Fatalf("agent image dimensions exceed the limit: %dx%d", dimensions.Width, dimensions.Height)
	}
}
