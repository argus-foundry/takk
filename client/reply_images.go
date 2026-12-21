package client

import (
	"context"
	"io"
	"net/http"
	"net/url"
)

// GetAgentReplyImage returns the size-limited receipt attachment and its media type.
func (c *Client) GetAgentReplyImage(ctx context.Context, boardID int64, principalID, actionID, attachmentID string) (data []byte, mediaType string, err error) {
	path := boardPath(boardID) + "/receipts/" + pathSegment(principalID) + "/" +
		pathSegment(actionID) + "/attachments/" + pathSegment(attachmentID)
	resp, err := c.request(ctx, http.MethodGet, path, url.Values{"variant": {"agent"}}, "image/*", nil)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	data, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	return data, resp.Header.Get("Content-Type"), nil
}
