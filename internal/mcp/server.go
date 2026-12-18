// Package mcp exposes the shared board service to MCP clients.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"time"

	"github.com/argus-foundry/takk/internal/board"
	"github.com/argus-foundry/takk/internal/brand"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type toolServer struct {
	*sdk.Server
	forward sdk.ToolHandler
}

func newToolServer(service *board.Service, forward sdk.ToolHandler, themes *ThemeTools, instructions func(context.Context) string) *sdk.Server {
	server := toolServer{Server: sdk.NewServer(&sdk.Implementation{Name: brand.Name}, nil), forward: forward}
	server.AddReceivingMiddleware(withInstructions(instructions))
	addItemTools(server, service)
	addBoardTools(server, service)
	addDeliveryTools(server, service)
	if themes != nil || forward != nil {
		addThemeTools(server, service, themes)
	}
	return server.Server
}

func NewHandler(service *board.Service) http.Handler {
	return newHandler(service, nil)
}

func NewHandlerWithThemes(service *board.Service, themes ThemeTools) http.Handler {
	return newHandler(service, &themes)
}

func newHandler(service *board.Service, themes *ThemeTools) http.Handler {
	server := newToolServer(service, nil, themes, serviceInstructions(service))
	stream := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{
		Stateless:                    true,
		JSONResponse:                 true,
		PropagateRequestCancellation: true,
	})
	handler := auth.RequireBearerToken(func(ctx context.Context, secret string, _ *http.Request) (*auth.TokenInfo, error) {
		credential := board.Bearer(secret)
		principal, err := service.Authenticate(ctx, credential)
		if errors.Is(err, board.ErrUnauthenticated) {
			return nil, auth.ErrInvalidToken
		}
		if err != nil {
			return nil, errors.New("could not authenticate request")
		}
		return &auth.TokenInfo{UserID: principal.ID, Extra: map[string]any{"credential": credential}}, nil
	}, &auth.RequireBearerTokenOptions{AllowMissingExpiration: true})(http.NewCrossOriginProtection().Handler(stream))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
		defer cancel()
		handler.ServeHTTP(w, r.WithContext(ctx))
	})
}

func addTool[In, Out any](server toolServer, name, description string, run func(context.Context, board.Credential, In) (Out, error)) {
	addToolResult(server, name, description, func(ctx context.Context, cred board.Credential, in In) (*sdk.CallToolResult, any, error) {
		out, err := run(ctx, cred, in)
		return nil, out, err
	})
}

func addToolResult[In any](server toolServer, name, description string, run func(context.Context, board.Credential, In) (*sdk.CallToolResult, any, error)) {
	schema, err := jsonschema.ForType(reflect.TypeFor[In](), &jsonschema.ForOptions{
		// A kind definition governs the arbitrary JSON values under fields.
		TypeSchemas: map[reflect.Type]*jsonschema.Schema{reflect.TypeFor[json.RawMessage](): {}},
	})
	if err != nil {
		panic(err)
	}
	tool := &sdk.Tool{Name: name, Description: description, InputSchema: schema}
	if server.forward != nil {
		server.AddTool(tool, server.forward)
		return
	}
	sdk.AddTool(server.Server, tool,
		func(ctx context.Context, req *sdk.CallToolRequest, in In) (*sdk.CallToolResult, any, error) {
			info := req.GetExtra()
			if info == nil || info.TokenInfo == nil {
				return nil, nil, board.ErrUnauthenticated
			}
			credential, ok := info.TokenInfo.Extra["credential"].(board.Credential)
			if !ok {
				return nil, nil, board.ErrUnauthenticated
			}
			result, out, err := run(ctx, credential, in)
			return result, out, toolError(err)
		})
}

func toolError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*actionError); ok {
		return err
	}
	for _, public := range []error{board.ErrUnauthenticated, board.ErrForbidden, board.ErrInvalid, board.ErrNotFound,
		board.ErrConflict, board.ErrClosed, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, public) {
			return err
		}
	}
	return errors.New("board service unavailable")
}
