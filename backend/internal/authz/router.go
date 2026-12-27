package authz

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-fuego/fuego"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
)

// AdminPathPrefix is the path below which every route requiring an admin scope lives, and nothing else, so a reverse proxy can keep the admin API private with a single rule
const AdminPathPrefix = "/api/admin/"

// Access is what a route requires of its caller: a Scope, AllOf several scopes, or Authenticated or Public for routes that check no scope
type Access interface {
	access()
}

func (Scope) access() {}

// AllOf is the access of a route that requires every one of the scopes
func AllOf(scopes ...Scope) Access {
	return allScopes(scopes)
}

type allScopes []Scope

func (allScopes) access() {}

// requiredScopes returns the scopes the access requires, which are none for routes that check no scope
func requiredScopes(access Access) []Scope {
	switch access := access.(type) {
	case Scope:
		return []Scope{access}
	case allScopes:
		return access
	default:
		return nil
	}
}

// routeAccess is the access of a route that checks no scope
type routeAccess string

func (routeAccess) access() {}

const (
	// Public routes require no credential at all
	Public routeAccess = "public"
	// Authenticated routes accept every valid credential whatever scopes it holds, for details that are harmless to any caller but should not be scraped anonymously
	Authenticated routeAccess = "authenticated"
)

// Router registers routes together with the access each one requires and their OpenAPI documentation
// Every route under /api must be registered through a Router, which a test over the complete route table checks with IsDeclared
type Router struct {
	group    *gin.RouterGroup
	auth     *Middleware
	optional bool
	handlers []gin.HandlerFunc
	// readUpload is set for routes that take a file
	readUpload gin.HandlerFunc
}

// Group returns a router for routes below the relative path
func (r *Router) Group(relativePath string) *Router {
	return &Router{group: r.group.Group(relativePath), auth: r.auth, optional: r.optional, handlers: r.handlers, readUpload: r.readUpload}
}

// Use returns a router whose routes run the handlers before authorization, for example to render its errors in a way the route's clients understand
func (r *Router) Use(handlers ...gin.HandlerFunc) *Router {
	return &Router{group: r.group.Group("", handlers...), auth: r.auth, optional: r.optional, handlers: r.handlers, readUpload: r.readUpload}
}

// With returns a router whose routes run the handlers after authorization and before the route's own handler, such as a rate limit
func (r *Router) With(handlers ...gin.HandlerFunc) *Router {
	return &Router{group: r.group, auth: r.auth, optional: r.optional, handlers: slices.Concat(r.handlers, handlers), readUpload: r.readUpload}
}

// Upload returns a router whose routes take a file, which the handler reads with a size limit of its own
func (r *Router) Upload(readUpload gin.HandlerFunc) *Router {
	return &Router{group: r.group, auth: r.auth, optional: r.optional, handlers: r.handlers, readUpload: readUpload}
}

// Optional returns a router whose routes let requests without a usable credential through as anonymous
// Handlers on these routes must check PrincipalFrom before relying on a signed-in user
func (r *Router) Optional() *Router {
	return &Router{group: r.group, auth: r.auth, optional: true, handlers: r.handlers, readUpload: r.readUpload}
}

func (r *Router) GET(relativePath string, access Access, handler httpserver.Endpoint, docs ...fuego.RouteOption) {
	r.Handle(http.MethodGet, relativePath, access, handler, docs...)
}

func (r *Router) POST(relativePath string, access Access, handler httpserver.Endpoint, docs ...fuego.RouteOption) {
	r.Handle(http.MethodPost, relativePath, access, handler, docs...)
}

func (r *Router) PUT(relativePath string, access Access, handler httpserver.Endpoint, docs ...fuego.RouteOption) {
	r.Handle(http.MethodPut, relativePath, access, handler, docs...)
}

func (r *Router) PATCH(relativePath string, access Access, handler httpserver.Endpoint, docs ...fuego.RouteOption) {
	r.Handle(http.MethodPatch, relativePath, access, handler, docs...)
}

func (r *Router) DELETE(relativePath string, access Access, handler httpserver.Endpoint, docs ...fuego.RouteOption) {
	r.Handle(http.MethodDelete, relativePath, access, handler, docs...)
}

// Handle registers a route that requires the access, running authorization before the router's handlers and the route's own one
// The docs follow the documentation that the handler's types imply, so they can override it
func (r *Router) Handle(method, relativePath string, access Access, handler httpserver.Endpoint, docs ...fuego.RouteOption) {
	fullPath := joinPaths(r.group.BasePath(), relativePath)
	docs = slices.Concat(handler.Docs, docs)

	// An unknown scope can never be granted, so it is a programming error just like a duplicate route in gin
	isAdmin := false
	for _, scope := range requiredScopes(access) {
		if !scope.Known() {
			panic(fmt.Sprintf("route %s %s requires unknown scope %q", method, fullPath, scope))
		}
		isAdmin = isAdmin || definitions[scope].category == CategoryAdmin
	}

	// A route outside the admin prefix that needs an admin scope, or the other way round, would slip past a proxy that blocks the prefix or be blocked by it
	if isAdmin != strings.HasPrefix(fullPath, AdminPathPrefix) {
		panic(fmt.Sprintf("route %s %s requires %q, so it must be registered below %s if and only if that is an admin scope", method, fullPath, access, AdminPathPrefix))
	}

	// Public routes run no authorization at all
	if access == Public {
		r.auth.register(r.group, method, relativePath, slices.Concat(r.handlers, []gin.HandlerFunc{handler.Handler}), docs, nil)
		return
	}

	r.auth.register(r.group, method, relativePath, r.chain(r.auth.require(access, r.optional), handler.Handler), docs, security(access, r.optional))
}

// Dispatch registers a route that serves several admin operations needing different scopes, such as the MCP endpoint
// It accepts every credential holding some admin scope except a browser session, and leaves the rest of the scope check to the handler, which must check the principal's scopes before each operation
func (r *Router) Dispatch(method, relativePath string, handler gin.HandlerFunc) {
	fullPath := joinPaths(r.group.BasePath(), relativePath)
	if !strings.HasPrefix(fullPath, AdminPathPrefix) {
		panic(fmt.Sprintf("dispatch route %s %s must be registered below %s", method, fullPath, AdminPathPrefix))
	}

	r.auth.register(r.group, method, relativePath, r.chain(r.auth.requireDispatch(), handler), nil, nil)
}

// chain runs authorization first, then the router's handlers and finally the route's own handler
// The caller decides when the body arrives, so authorization always follows it, otherwise a request held open while its caller is demoted or disabled would still run with their old access
func (r *Router) chain(authorize, handler gin.HandlerFunc) []gin.HandlerFunc {
	// A file is too large to hold for anonymous callers, so uploads are authorized both before and after it is read
	if r.readUpload != nil {
		return slices.Concat([]gin.HandlerFunc{authorize}, r.handlers, []gin.HandlerFunc{r.readUpload, authorize, handler})
	}
	return slices.Concat([]gin.HandlerFunc{readBody, authorize}, r.handlers, []gin.HandlerFunc{handler})
}

// readBody waits for the whole request body, which the global size limit keeps small
func readBody(c *gin.Context) {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.Abort()
		_ = c.Error(apperror.InvalidRequestBody(err))
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
}

// joinPaths mirrors how gin builds a route's absolute path so declared routes match gin's route table
func joinPaths(absolutePath, relativePath string) string {
	if relativePath == "" {
		return absolutePath
	}

	finalPath := path.Join(absolutePath, relativePath)
	if strings.HasSuffix(relativePath, "/") && !strings.HasSuffix(finalPath, "/") {
		return finalPath + "/"
	}
	return finalPath
}
