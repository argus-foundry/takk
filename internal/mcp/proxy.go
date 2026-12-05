package mcp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/argus-foundry/takk/internal/brand"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

var ErrServerUnavailable = SetupError(strings.ToUpper(brand.Name[:1]) + brand.Name[1:] + " server not running")

func SetupError(reason string) error {
	return fmt.Errorf("%s, run ./start.sh or /%s:quickstart", reason, brand.Name)
}

// Proxy exposes tool discovery independently of daemon availability. Each
// call can connect with the current configuration and credential. Initialize
// uses existing, an optional lookup with no side effects, to relay the
// daemon's instructions; without it or a credential, the core rules apply.
func Proxy(ctx context.Context, connection, existing func(context.Context) (origin, secret string, err error), transport sdk.Transport) error {
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	httpTransport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
	}}
	defer httpTransport.CloseIdleConnections()
	server := newToolServer(nil, func(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		origin, secret, err := connection(ctx)
		if err == nil {
			var result *sdk.CallToolResult
			result, err = forwardCall(ctx, httpTransport, origin, secret, req.Params)
			if err == nil {
				return result, nil
			}
		}
		result := &sdk.CallToolResult{}
		result.SetError(err)
		return result, nil
	}, nil, func(ctx context.Context) string {
		if existing == nil {
			return unreachableInstructions()
		}
		origin, secret, err := existing(ctx)
		if err != nil {
			return unreachableInstructions()
		}
		return fetchInstructions(ctx, httpTransport, origin, secret)
	})
	err := server.Run(ctx, transport)
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}

func forwardCall(ctx context.Context, transport http.RoundTripper, origin, secret string, params *sdk.CallToolParamsRaw) (*sdk.CallToolResult, error) {
	upstream, err := connectUpstream(ctx, transport, origin, secret)
	if err != nil {
		return nil, err
	}
	defer upstream.Close()

	return upstream.CallTool(ctx, &sdk.CallToolParams{Name: params.Name, Arguments: params.Arguments})
}

// fetchInstructions returns the daemon's instructions, or the core rules
// when the daemon cannot be reached.
func fetchInstructions(ctx context.Context, transport http.RoundTripper, origin, secret string) string {
	upstream, err := connectUpstream(ctx, transport, origin, secret)
	if err != nil {
		return unreachableInstructions()
	}
	defer upstream.Close()
	if instructions := upstream.InitializeResult().Instructions; instructions != "" {
		return instructions
	}
	return unreachableInstructions()
}

func connectUpstream(ctx context.Context, transport http.RoundTripper, origin, secret string) (*sdk.ClientSession, error) {
	address, err := url.Parse(origin)
	if err != nil || address.User != nil || address.Path != "" || address.RawQuery != "" || address.Fragment != "" ||
		!(address.Hostname() == "127.0.0.1" && address.Port() != "" && (address.Scheme == "http" || address.Scheme == "https") ||
			address.Host == brand.DomainHost && address.Scheme == "https") {
		return nil, SetupError("MCP daemon must use an approved local origin")
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "stdio-proxy"}, nil)
	connectCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	upstream, err := client.Connect(connectCtx, &sdk.StreamableClientTransport{
		Endpoint:             address.JoinPath("/mcp").String(),
		DisableStandaloneSSE: true,
		HTTPClient: &http.Client{
			Transport:     bearerTransport{next: localDaemonTransport{transport}, secret: secret},
			Timeout:       40 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil)
	cancel()
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrServerUnavailable) {
			return nil, ErrServerUnavailable
		}
		return nil, err
	}
	return upstream, nil
}

type bearerTransport struct {
	next   http.RoundTripper
	secret string
}

func (t bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.secret)
	return t.next.RoundTrip(req)
}

type localDaemonTransport struct{ http.RoundTripper }

func (t localDaemonTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.RoundTripper.RoundTrip(req)
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return nil, ErrServerUnavailable
	}
	if err != nil {
		return nil, err
	}
	switch res.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		res.Body.Close()
		return nil, SetupError("Board credential rejected")
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		res.Body.Close()
		return nil, ErrServerUnavailable
	}
	return res, nil
}
