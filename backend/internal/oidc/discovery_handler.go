package oidc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite/v2"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/common"
)

// KeyPublisher publishes the public half of the signing keys, so clients can verify the tokens Pocket ID signs
type KeyPublisher interface {
	Algorithms() []string
	PublicJWKS(algs []string) ([]byte, error)
}

type discoveryHandler struct {
	db                  *gorm.DB
	keys                KeyPublisher
	getCIMDURLAllowlist func() []string
}

func (h *discoveryHandler) jwksHandler(c *gin.Context) error {
	// Publish the keys of the algorithms clients and APIs chose, read on every request so a changed client or API works on every replica right away
	// Only Pocket ID verifies the tokens of its own API, so its algorithm needs no published key
	var algs []string
	err := h.db.WithContext(c.Request.Context()).
		Raw(`SELECT token_signing_alg FROM clients WHERE token_signing_alg <> ''
			UNION SELECT access_token_signing_alg FROM apis WHERE access_token_signing_alg <> '' AND audience <> ?`,
			authz.ResourceURI(common.EnvConfig.AppURL)).
		Scan(&algs).
		Error
	if err != nil {
		return fmt.Errorf("failed to load the signing algorithms of clients and APIs: %w", err)
	}

	jwks, err := h.keys.PublicJWKS(algs)
	if err != nil {
		return err
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", jwks)
	return nil
}

func (h *discoveryHandler) openIDConfigurationHandler(c *gin.Context) error {
	return h.writeServerMetadata(c)
}

func (h *discoveryHandler) oauthAuthorizationServerHandler(c *gin.Context) error {
	return h.writeServerMetadata(c)
}

func (h *discoveryHandler) writeServerMetadata(c *gin.Context) error {
	metadata, err := h.computeServerMetadata(c.Request.Context())
	if err != nil {
		return err
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", metadata)
	return nil
}

func (h *discoveryHandler) computeServerMetadata(ctx context.Context) ([]byte, error) {
	appUrl := common.EnvConfig.AppURL

	internalAppUrl := common.EnvConfig.InternalAppURL

	customScopes, err := claimmappingpolicy.CustomScopesByKey(ctx, h.db, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to load custom scopes: %w", err)
	}
	scopesSupported := slices.Clone([]string(standardScopes))
	for _, scope := range customScopes {
		scopesSupported = append(scopesSupported, scope.Key)
	}

	cimdSupported := false
	if h.getCIMDURLAllowlist != nil {
		cimdSupported = len(h.getCIMDURLAllowlist()) > 0
	}

	config := map[string]any{
		"issuer":                 appUrl,
		"authorization_endpoint": appUrl + "/authorize",
		"token_endpoint":         internalAppUrl + "/api/oidc/token",
		"userinfo_endpoint":      internalAppUrl + "/api/oidc/userinfo",
		"end_session_endpoint":   appUrl + "/api/oidc/end-session",
		"introspection_endpoint": internalAppUrl + "/api/oidc/introspect",
		"revocation_endpoint":    internalAppUrl + "/api/oidc/revoke",
		"introspection_endpoint_auth_methods_supported":  []string{"client_secret_basic", "Bearer"},
		"device_authorization_endpoint":                  appUrl + "/api/oidc/device/authorize",
		"jwks_uri":                                       internalAppUrl + "/.well-known/jwks.json",
		"grant_types_supported":                          []fosite.GrantType{fosite.GrantTypeAuthorizationCode, fosite.GrantTypeRefreshToken, fosite.GrantTypeDeviceCode, fosite.GrantTypeClientCredentials, fosite.GrantTypeTokenExchange},
		"scopes_supported":                               scopesSupported,
		"claims_supported":                               []string{"sub", "given_name", "family_name", "name", "display_name", "email", "email_verified", "preferred_username", "picture", "groups", "client_groups", "auth_time", "amr"},
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query", "fragment", "form_post"},
		"subject_types_supported":                        []string{"public"},
		"id_token_signing_alg_values_supported":          h.keys.Algorithms(),
		"authorization_response_iss_parameter_supported": true,
		"code_challenge_methods_supported":               []string{"plain", "S256"},
		"request_parameter_supported":                    true,
		"request_uri_parameter_supported":                false,
		"request_object_signing_alg_values_supported":    []string{"none"},
		"prompt_values_supported":                        []string{"none", "login", "consent", "select_account"},
		"token_endpoint_auth_methods_supported":          []string{"client_secret_basic", "client_secret_post", "none"},
		"revocation_endpoint_auth_methods_supported":     []string{"client_secret_basic", "client_secret_post", "none"},
		"pushed_authorization_request_endpoint":          internalAppUrl + "/api/oidc/par",
		"require_pushed_authorization_requests":          false,
		"backchannel_logout_supported":                   true,
		"backchannel_logout_session_supported":           true,
		"client_id_metadata_document_supported":          cimdSupported,
		"service_documentation":                          "https://pocket-id.org/docs",
	}
	return json.Marshal(config)
}
