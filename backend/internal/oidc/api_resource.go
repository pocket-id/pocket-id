package oidc

import (
	"context"
	"slices"
	"strings"

	"github.com/pocket-id/fosite/v2"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"gorm.io/gorm"
)

// SubjectType identifies the subject the requested access token will represent
type SubjectType string

const (
	// SubjectTypeUser covers user-delegated access: every flow whose access token acts on behalf of an end user
	SubjectTypeUser SubjectType = "user"
	// SubjectTypeClient covers client access: the client credentials grant, where the client acts as itself without a user
	SubjectTypeClient SubjectType = "client"
)

var standardScopes = fosite.Arguments{"openid", "profile", "email", "groups", "client_groups", "offline_access"}

func isStandardScope(scope string) bool {
	return slices.Contains(standardScopes, scope)
}

// APIAccessProvider is implemented by the api feature module
// It lets the OIDC module widen per-client scope and audience validation and resolve RFC 8707 resources to the permission keys a client may be granted
type APIAccessProvider interface {
	// ClientAPIScopes returns the custom-API permission keys and the distinct API audiences a client is allowed to request across all subject types
	ClientAPIScopes(ctx context.Context, tx *gorm.DB, clientID string, isCIMDClient bool) (scopes []string, audiences []string, err error)
	// AllowedScopesForAudience returns the permission keys the client is allowed for the API identified by the given audience and subject type, whether such an API exists, and whether the client may access it at all
	// A client can have access without any permission, in which case scopes is empty but hasAccess is true
	AllowedScopesForAudience(ctx context.Context, tx *gorm.DB, clientID, audience string, subjectType SubjectType) (scopes []string, apiExists bool, hasAccess bool, err error)
	// DescribePermissions returns the display information for the given permission keys of the API identified by audience
	// Unknown keys are omitted
	DescribePermissions(ctx context.Context, audience string, keys []string) ([]dto.ScopeInfoDto, error)
	// APIName returns the name of the API identified by audience, or an empty string when there is none
	APIName(ctx context.Context, audience string) (string, error)
	// IsAPIClient reports whether the client is the one the API identified by audience authenticates with, which allows it to exchange the tokens issued for the API
	IsAPIClient(ctx context.Context, clientID, audience string) (bool, error)
	// HeldScopes drops the scopes of the API identified by audience that the user can never hold, which only applies to Pocket ID's own API whose scopes follow the user's role
	// It keeps a user from being asked to consent to, or being granted, scopes that Pocket ID would refuse anyway
	HeldScopes(ctx context.Context, tx *gorm.DB, userID, audience string, scopes []string) ([]string, error)
	// RequireAdminAccessForClients rejects a principal without admin access that changes clients of which any may use Pocket ID's own API
	RequireAdminAccessForClients(ctx context.Context, tx *gorm.DB, principal authz.Principal, clientIDs ...string) error
	// RemoveConfidentialClientAccess removes the access and permissions a client holds on every API as itself and its right to exchange tokens, leaving what it holds on behalf of users
	RemoveConfidentialClientAccess(ctx context.Context, tx *gorm.DB, clientID string) error
}

// resolveResource maps an RFC 8707 resource, which may be empty, to the audience to stamp on the issued token and the subset of requestedScopes that may be granted
// An empty resource is a plain login token bound to the requesting client and yields only identity scopes, which include the custom scopes the client may request
// The subject type selects which of the client's grants apply: user-delegated flows only see user grants, the client credentials grant only sees client grants
func resolveResource(ctx context.Context, tx *gorm.DB, provider APIAccessProvider, clientID, resource string, requestedScopes []string, subjectType SubjectType, customScopes []string) (audience string, grantedScopes []string, err error) {
	grantable := make(map[string]struct{}, len(standardScopes)+len(customScopes))
	for _, scope := range slices.Concat(standardScopes, customScopes) {
		grantable[scope] = struct{}{}
	}

	if resource == "" {
		// A plain login token is audienced to the requesting client
		audience = clientID
	} else {
		if !fosite.IsValidResourceIndicatorURI(resource) || provider == nil {
			return "", nil, fosite.ErrInvalidTarget
		}
		resource = canonicalResource(resource)

		allowedScopes, apiExists, hasAccess, err := provider.AllowedScopesForAudience(ctx, tx, clientID, resource, subjectType)
		if err != nil {
			return "", nil, err
		}
		if !apiExists {
			return "", nil, fosite.ErrInvalidTarget
		}
		// Access is per API: a client allowed to reach one without any permission still gets a token, only without a scope
		if !hasAccess {
			return "", nil, fosite.ErrAccessDenied.WithHintf("The OAuth 2.0 Client is not allowed to access resource '%s'.", resource)
		}

		audience = resource
		for _, scope := range allowedScopes {
			grantable[scope] = struct{}{}
		}
		// A client credentials request without explicit scopes gets everything the client is granted for the API
		if subjectType == SubjectTypeClient && len(requestedScopes) == 0 {
			requestedScopes = allowedScopes
		}
	}

	granted := make(fosite.Arguments, 0, len(requestedScopes))
	for _, scope := range requestedScopes {
		if _, ok := grantable[scope]; !ok {
			return "", nil, fosite.ErrInvalidScope.WithHintf("The scope '%s' is not available for the requested resource.", scope)
		}
		if !granted.Has(scope) {
			granted = append(granted, scope)
		}
	}

	return audience, granted, nil
}

// validateGrantAPIAccess re-checks that the client of a grant or issued token may still be granted everything it carries, and returns the API resource it targets
// Narrowing a client's access doesn't revoke what was already issued, so this runs whenever a grant is refreshed or a token is accepted or introspected
// An issued access token with an identity scope also lists the issuer, which isn't an API resource
func validateGrantAPIAccess(ctx context.Context, apiAccess APIAccessProvider, issuer string, requester fosite.Requester) (string, error) {
	client, ok := requester.GetClient().(Client)
	if !ok {
		return "", fosite.ErrInvalidClient
	}

	// The audience is the client itself for a plain login token and the API otherwise
	resource := ""
	for _, audience := range requester.GetGrantedAudience() {
		if audience == "" || audience == client.GetID() || audience == issuer {
			continue
		}
		if resource != "" && resource != audience {
			return "", fosite.ErrInvalidTarget.WithHint("A grant may only target one API resource.")
		}
		resource = audience
	}

	// A client acting as itself holds its own grants, which are separate from the ones users delegate to it
	subjectType := SubjectTypeUser
	if requester.GetSession().GetSubject() == ClientSubject(client.GetID()) {
		subjectType = SubjectTypeClient
	}

	_, _, err := resolveResource(ctx, nil, apiAccess, client.GetID(), resource, requester.GetGrantedScopes(), subjectType, client.customScopes)
	return resource, err
}

// canonicalResource maps a resource to the audience of the API it names, which is stamped into the token
// Trailing-slash variants name the same API, and the MCP endpoint is part of Pocket ID's own API
func canonicalResource(resource string) string {
	resource = strings.TrimRight(resource, "/")
	if resource == authz.MCPResourceURI(common.EnvConfig.AppURL) {
		return authz.ResourceURI(common.EnvConfig.AppURL)
	}
	return resource
}

// isBuiltInAPI reports whether an audience is Pocket ID's own API
func isBuiltInAPI(audience string) bool {
	return audience == authz.ResourceURI(common.EnvConfig.AppURL)
}

// grantsAdminAccess reports whether a grant lets its client decide who holds admin access through Pocket ID's own API
// Such a grant outlives the browser session it is approved in, so the user proves their passkey for it like for a client that requires reauthentication
func grantsAdminAccess(audience string, scopes []string) bool {
	return isBuiltInAPI(audience) && slices.Contains(scopes, string(authz.AdminAccessWrite))
}

// grantResourceIndicator applies a resolved resource audience and scopes to the request
func grantResourceIndicator(requester fosite.Requester, audience string, scopes []string) {
	for _, scope := range scopes {
		requester.GrantScope(scope)
	}
	if audience != "" {
		requester.GrantAudience(audience)
	}
}

// consentScopeKey qualifies a custom-API scope by its audience so the same permission key on two different APIs is consented to separately
// The unit-separator delimiter is collision-free because audiences are validated as URIs and permission keys are restricted to RFC 6749 scope-token characters, so neither can contain it
// Standard identity scopes stay bare for backward compatibility with existing consents
func consentScopeKey(audience, scope string) string {
	if isStandardScope(scope) {
		return scope
	}
	return audience + "\x1f" + scope
}

func consentScopeKeys(audience string, scopes []string) []string {
	keys := make([]string, len(scopes))
	for i, scope := range scopes {
		keys[i] = consentScopeKey(audience, scope)
	}
	return keys
}

// consentAudienceKey records consent to reach the API itself, independent of any scope, so an audience-only request still prompts instead of reusing a plain login's consent
// The trailing unit separator with an empty scope cannot collide with a real key because permission keys are non-empty
func consentAudienceKey(audience string) string {
	return audience + "\x1f"
}

// consentKeysForGrant is the full set of keys a resolved grant has to be consented to: one per granted scope, plus the audience itself when a custom API was targeted
func consentKeysForGrant(audience, resource string, grantedScopes []string) []string {
	keys := consentScopeKeys(audience, grantedScopes)
	if resource != "" {
		keys = append(keys, consentAudienceKey(audience))
	}
	return keys
}
