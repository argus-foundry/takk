package client_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/argus-foundry/takk/client"
)

func TestGetAgentReplyImage(t *testing.T) {
	imageBytes := []byte{0xff, 0xd8, 0xff, 0xd9}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RawQuery != "variant=agent" ||
			r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		switch r.URL.EscapedPath() {
		case "/board/api/v1/boards/42/receipts/review%2Fuser/reply%20action/attachments/%2E%2E":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(imageBytes)
		case "/board/api/v1/boards/42/receipts/review%2Fuser/reply%20action/attachments/missing":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"not_found","message":"Not found"}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.EscapedPath())
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := client.New(srv.URL+"/board", "test-token", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	data, mediaType, err := c.GetAgentReplyImage(t.Context(), 42, "review/user", "reply action", "..")
	if err != nil || !bytes.Equal(data, imageBytes) || mediaType != "image/jpeg" {
		t.Fatalf("GetAgentReplyImage = %x, %q, %v", data, mediaType, err)
	}
	data, mediaType, err = c.GetAgentReplyImage(t.Context(), 42, "review/user", "reply action", "missing")
	var apiErr *client.Error
	if data != nil || mediaType != "" || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound || apiErr.Code != "not_found" {
		t.Fatalf("missing image = %x, %q, %v", data, mediaType, err)
	}
}
