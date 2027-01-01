package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"runtime/debug"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/go-fuego/fuego/option"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/openapi"
	"github.com/pocket-id/pocket-id/backend/internal/version"
)

const instructions = "Pocket ID is a user-friendly, passwordless-only OpenID Connect provider and OAuth 2.0 authorization server. " +
	"Use these tools to manage its users and their sessions, groups, custom claims, sign-up links, clients, APIs, claim mapping policies and the application configuration, and use search_docs to answer questions about setting up Pocket ID or connecting apps to it. " +
	"You only see the tools the signed-in user has granted you."

type Dependencies struct {
	Tools      *Tools
	HTTPClient *http.Client
}

// Module serves the MCP endpoint, which exposes the registered tools to AI assistants
type Module struct {
	handler http.Handler
}

type callContextKey struct{}

// toolNameContextKey holds the name of the tool the request calls, if it calls one
type toolNameContextKey struct{}

func New(deps Dependencies) *Module {
	registerDocsTool(deps.Tools, newDocsIndex(deps.HTTPClient, docsIndexURL))

	schemaCache := sdk.NewSchemaCache()
	newServer := func(r *http.Request) *sdk.Server {
		call, _ := r.Context().Value(callContextKey{}).(Call)
		server := sdk.NewServer(
			&sdk.Implementation{Name: "pocket-id", Title: "Pocket ID", Version: version.Current},
			&sdk.ServerOptions{
				Instructions: instructions,
				SchemaCache:  schemaCache,
				// The tools of a server made for one request never change, and by default a client could subscribe to changes with requests that stay open forever
				Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}},
			},
		)
		server.AddReceivingMiddleware(recoverPanics)
		toolName, _ := r.Context().Value(toolNameContextKey{}).(string)
		deps.Tools.addAllowed(server, call, toolName)
		return server
	}

	return &Module{
		handler: sdk.NewStreamableHTTPHandler(newServer, &sdk.StreamableHTTPOptions{
			// Stateless requests need no session store, so the endpoint works the same behind several replicas
			Stateless:    true,
			JSONResponse: true,
			// The SDK rejects requests that reach a loopback address with another Host header, which is every request behind a reverse proxy on the same host
			// Every request is authenticated before it reaches the SDK, so DNS rebinding gains an attacker nothing
			DisableLocalhostProtection: true,
		}),
	}
}

// recoverPanics answers a request that panics with an internal error
// The SDK handles every request in a goroutine of its own and leaves recovering to its users, so a panic would end the whole process
func recoverPanics(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (_ sdk.Result, err error) {
		defer func() {
			recovered := recover()
			if recovered != nil {
				panicErr := fmt.Errorf("panic in MCP request (%T): %v\n%s", recovered, recovered, debug.Stack())
				slog.ErrorContext(ctx, "MCP request failed", slog.String("method", method), slog.Any("error", panicErr))
				err = errors.New(httpserver.ClassifyError(panicErr).Message)
			}
		}()
		return next(ctx, method, req)
	}
}

func (m *Module) RegisterRoutes(r *authz.Router) {
	for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		r.Dispatch(method, authz.MCPPath, m.serve)
	}
	r.GET(authz.MCPResourceMetadataPath, authz.Public, httpserver.Endpoint{Handler: protectedResourceMetadata},
		option.Summary("Get OAuth 2.0 protected resource metadata of the MCP endpoint"),
		option.Description("Returns the RFC 9728 protected resource metadata of Pocket ID's MCP endpoint, which MCP clients use to find the authorization server and the scopes they can request"),
		option.Tags("Well Known"),
		openapi.Response[map[string]any](http.StatusOK, "OAuth 2.0 protected resource metadata"),
	)
}

func (m *Module) serve(c *gin.Context) {
	call := Call{
		Principal: authz.PrincipalFrom(c),
		IPAddress: c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	}

	// The SDK runs all calls of a JSON-RPC batch at once while the rate limit counts a single request, and MCP dropped batches in 2025-06-18
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		_ = c.Error(apperror.InvalidRequestBody(err))
		return
	}
	if bytes.HasPrefix(bytes.TrimSpace(body), []byte("[")) {
		_ = c.Error(apperror.InvalidRequestBody(errors.New("JSON-RPC batches are not supported")))
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(body))

	ctx := context.WithValue(c.Request.Context(), callContextKey{}, call)

	// Registering a tool is expensive, so a request that calls one gets a server with only that tool
	var request struct {
		Method string `json:"method"`
		Params struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	err = json.Unmarshal(body, &request)
	if err == nil && request.Method == "tools/call" {
		ctx = context.WithValue(ctx, toolNameContextKey{}, request.Params.Name)
	}
	m.handler.ServeHTTP(c.Writer, c.Request.WithContext(ctx))
}

func protectedResourceMetadata(c *gin.Context) {
	heldScopes := authz.UserScopes(true, authz.KindOAuthUser)
	scopes := make([]string, 0, len(heldScopes)+1)
	for _, scope := range slices.Sorted(maps.Keys(heldScopes)) {
		scopes = append(scopes, string(scope))
	}
	// MCP clients request the listed scopes, so offline_access is listed too to get them a refresh token
	scopes = append(scopes, "offline_access")

	c.JSON(http.StatusOK, gin.H{
		"resource":                 authz.MCPResourceURI(common.EnvConfig.AppURL),
		"authorization_servers":    []string{common.EnvConfig.AppURL},
		"scopes_supported":         scopes,
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Pocket ID",
	})
}
