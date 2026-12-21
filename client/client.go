// Package client provides context-aware Go methods for the board REST API.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Client is safe for concurrent use. Configure authentication at construction
// or use WithCSRF to derive a client for an existing human session.
type Client struct {
	baseURL string
	origin  string
	token   string
	csrf    string
	http    *http.Client
}

// New accepts a base URL with an optional path prefix. A nil HTTP client uses
// http.DefaultClient. Human sessions require an HTTP client with a cookie jar.
func New(baseURL, token string, httpClient *http.Client) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("board base URL must be an HTTP(S) URL without credentials, query or fragment")
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		baseURL: strings.TrimRight(u.String(), "/"),
		origin:  u.Scheme + "://" + u.Host,
		token:   token,
		http:    httpClient,
	}, nil
}

// WithCSRF returns a copy for mutations authorized by a human session cookie.
func (c *Client) WithCSRF(csrf string) *Client {
	copy := *c
	copy.csrf = csrf
	return &copy
}

// Error preserves the API's code and message, along with the HTTP status.
type Error struct {
	StatusCode int    `json:"-"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

func (e *Error) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("board API returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("board API returned HTTP %d (%s): %s", e.StatusCode, e.Code, e.Message)
}

func call[T any](ctx context.Context, c *Client, method, path string, query url.Values, input any) (T, error) {
	var out T
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return out, err
		}
		body = bytes.NewReader(data)
	}
	resp, err := c.request(ctx, method, path, query, "application/json", body)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return out, nil
	}
	err = json.NewDecoder(resp.Body).Decode(&out)
	return out, err
}

func (c *Client) request(ctx context.Context, method, path string, query url.Values, accept string, body io.Reader) (*http.Response, error) {
	target := c.baseURL + "/api/v1" + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	} else if method != http.MethodGet {
		req.Header.Set("Origin", c.origin)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		apiErr := &Error{StatusCode: resp.StatusCode}
		_ = json.NewDecoder(resp.Body).Decode(apiErr)
		return nil, apiErr
	}
	return resp, nil
}

func boardPath(id int64) string { return "/boards/" + strconv.FormatInt(id, 10) }
func itemPath(id int64) string  { return "/items/" + strconv.FormatInt(id, 10) }

// pathSegment escapes dot-only values so ServeMux treats them as parameters.
func pathSegment(value string) string {
	switch value {
	case ".":
		return "%2E"
	case "..":
		return "%2E%2E"
	default:
		return url.PathEscape(value)
	}
}

func setNumber(q url.Values, key string, value int64) {
	if value != 0 {
		q.Set(key, strconv.FormatInt(value, 10))
	}
}

func setString(q url.Values, key, value string) {
	if value != "" {
		q.Set(key, value)
	}
}
