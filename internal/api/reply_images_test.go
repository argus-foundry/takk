package api

import (
	"bytes"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/argus-foundry/takk/internal/board"
)

func TestReplyImageRoutes(t *testing.T) {
	f := setup(t)
	agent, admin := board.Bearer(f.agent), board.Bearer(f.admin)
	ctx := t.Context()
	item := must(f.service.Post(ctx, agent, 0, board.PostInput{Kind: "fyi", Subject: "Screenshot"}))
	second := must(f.service.CreateBoard(ctx, admin, "Other", false))
	const origin = "http://127.0.0.1:7337"
	sessionFor := func(id int64) (string, board.HumanSession) {
		if err := f.service.SetMembership(ctx, admin, id, "human", true); err != nil {
			t.Fatal(err)
		}
		ticket := must(f.service.MintHumanTicket(ctx, admin, "human", []int64{id}))
		secret, session, err := f.service.ExchangeHumanTicket(ctx, ticket, origin)
		if err != nil {
			t.Fatal(err)
		}
		return secret, session
	}
	secret, session := sessionFor(item.BoardID)
	otherSecret, _ := sessionFor(second.ID)
	const uploadPath = "/api/v1/boards/1/items/1/reply-attachments/screen"
	probe := func(path, token, cookieOrigin, csrf string, data []byte, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPut, origin+path, bytes.NewReader(data))
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		r.Header.Set("Origin", cookieOrigin)
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("X-Expected-Revision", "1")
		r.Header.Set("Content-Type", "image/png")
		w := httptest.NewRecorder()
		f.mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("upload response %d, want %d: %s", w.Code, want, w.Body.String())
		}
	}
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	probe(uploadPath, secret, "https://different.example", session.CSRF, img.Bytes(), http.StatusForbidden)
	probe(uploadPath, secret, origin, "", img.Bytes(), http.StatusForbidden)
	probe(uploadPath, secret, origin, session.CSRF, []byte("<html>"), http.StatusBadRequest)
	probe(uploadPath, secret, origin, session.CSRF, make([]byte, (25<<20)+1), http.StatusRequestEntityTooLarge)
	probe(uploadPath, secret, origin, session.CSRF, img.Bytes(), http.StatusNoContent)
	var large bytes.Buffer
	if err := png.Encode(&large, image.NewGray(image.Rect(0, 0, 4096, 16))); err != nil {
		t.Fatal(err)
	}
	probe("/api/v1/boards/1/items/1/reply-attachments/large", secret, origin, session.CSRF, large.Bytes(), http.StatusNoContent)
	action := must(f.service.Resolve(ctx, board.BrowserSession(secret), item.BoardID, board.Response{
		ItemID: item.ID, ExpectedRevision: item.Revision, ActionID: "reply", Action: "comment", AttachmentIDs: []string{"screen", "large"},
	}))
	if action.Outcome != "commented" {
		t.Fatalf("attach image: %+v", action)
	}
	const attachmentPath = "/api/v1/boards/1/receipts/human/reply/attachments/"
	cached := must(f.service.GetAgentReplyImage(ctx, agent, item.BoardID, "human", "reply", "large"))
	dimensions, format, err := image.DecodeConfig(bytes.NewReader(cached.Data))
	if err != nil || format != "jpeg" || dimensions.Width != 2048 {
		t.Fatalf("expected a resized JPEG, got %s %v: %v", format, dimensions, err)
	}
	for _, tc := range []struct {
		name, path, mediaType string
		data                  []byte
	}{
		{"default original", "large", "image/png", large.Bytes()},
		{"explicit original", "large?variant=original", "image/png", large.Bytes()},
		{"stored agent copy", "large?variant=agent", "image/jpeg", cached.Data},
		{"agent fallback", "screen?variant=agent", "image/png", img.Bytes()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := f.call(t, "GET", attachmentPath+tc.path, http.StatusOK, nil, bearer(f.agent))
			if got.Header().Get("Content-Type") != tc.mediaType || got.Header().Get("X-Content-Type-Options") != "nosniff" ||
				!bytes.Equal(got.Body.Bytes(), tc.data) {
				t.Fatalf("unexpected image response with headers %v and %d bytes", got.Header(), got.Body.Len())
			}
		})
	}
	for _, query := range []string{"variant=other", "variant=", "variant=agent&variant=original", "variant=%FF%ZZ"} {
		f.call(t, "GET", attachmentPath+"screen?"+query, http.StatusBadRequest, nil, bearer(f.agent))
	}
	otherBoard := map[string]string{"Cookie": sessionCookie + "=" + otherSecret}
	f.call(t, "GET", attachmentPath+"screen", http.StatusForbidden, nil, otherBoard)
	f.call(t, "GET", attachmentPath+"large?variant=agent", http.StatusForbidden, nil, otherBoard)
	f.call(t, "GET", attachmentPath+"large?variant=agent", http.StatusUnauthorized, nil, nil)
	f.call(t, "GET", attachmentPath+"large?variant=agent", http.StatusUnauthorized, nil, bearer("invalid"))
	humanSession := map[string]string{"Cookie": sessionCookie + "=" + secret}
	f.call(t, "GET", attachmentPath+"large?variant=agent", http.StatusOK, nil, humanSession)
	hidden := true
	must(f.service.UpdateBoard(ctx, admin, item.BoardID, board.BoardPatch{Hidden: &hidden}))
	f.call(t, "GET", attachmentPath+"large?variant=agent", http.StatusForbidden, nil, humanSession)
	hidden = false
	must(f.service.UpdateBoard(ctx, admin, item.BoardID, board.BoardPatch{Hidden: &hidden}))
	updatedSubject := "Redacted screenshot"
	must(f.service.Update(ctx, agent, item.ID, item.Revision, board.UpdateInput{Subject: &updatedSubject, RedactPrevious: true}))
	f.call(t, "GET", attachmentPath+"large?variant=agent", http.StatusNotFound, nil, bearer(f.agent))
}
