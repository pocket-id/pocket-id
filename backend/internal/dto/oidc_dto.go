package dto

import (
	"encoding/json"

	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
)

type ClientMetaDataDto struct {
	ID                       string  `json:"id"`
	Name                     string  `json:"name"`
	HasLogo                  bool    `json:"hasLogo"`
	HasDarkLogo              bool    `json:"hasDarkLogo"`
	LaunchURL                *string `json:"launchURL"`
	RequiresReauthentication bool    `json:"requiresReauthentication"`
	ClientType               string  `json:"clientType"`
}

type ClientDto struct {
	ClientMetaDataDto
	Notes                               string               `json:"notes"`
	CallbackURLs                        []string             `json:"callbackURLs"`
	LogoutCallbackURLs                  []string             `json:"logoutCallbackURLs"`
	BackchannelLogoutURL                string               `json:"backchannelLogoutURL"`
	IsPublic                            bool                 `json:"isPublic"`
	PkceEnabled                         bool                 `json:"pkceEnabled"`
	RequiresPushedAuthorizationRequests bool                 `json:"requiresPushedAuthorizationRequests"`
	SkipConsent                         bool                 `json:"skipConsent"`
	DeviceCodeEnabled                   bool                 `json:"deviceCodeEnabled"`
	TokenSigningAlg                     string               `json:"tokenSigningAlg"`
	Credentials                         ClientCredentialsDto `json:"credentials"`
	IsGroupRestricted                   bool                 `json:"isGroupRestricted"`
	PkceSupported                       bool                 `json:"pkceSupported,omitempty"`
	AccessTokenDurationMinutes          int64                `json:"accessTokenDurationMinutes"`
	RefreshTokenDurationMinutes         int64                `json:"refreshTokenDurationMinutes"`
	ClaimMappingPolicyId                string               `json:"claimMappingPolicyId"`
	Disabled                            bool                 `json:"disabled"`
}

type ClientWithAllowedUserGroupsDto struct {
	ClientDto
	AllowedUserGroups []UserGroupMinimalDto `json:"allowedUserGroups"`
}

// ClientCreatedDto reveals the automatically generated secret only in the create response
type ClientCreatedDto struct {
	ClientWithAllowedUserGroupsDto
	CreatedSecret *ClientSecretCreatedDto `json:"createdSecret,omitempty"`
}

type ClientWithAllowedGroupsDto struct {
	ClientDto
	AllowedUserGroups []UserGroupMinimalDto `json:"allowedUserGroups"`
}

type ClientUpdateDto struct {
	Name                                string               `json:"name" binding:"required,max=50" unorm:"nfc"`
	Notes                               string               `json:"notes" binding:"omitempty,max=5000" unorm:"nfc"`
	CallbackURLs                        []string             `json:"callbackURLs" binding:"omitempty,max=1000,unique,dive,callback_url_pattern"`
	LogoutCallbackURLs                  []string             `json:"logoutCallbackURLs" binding:"omitempty,max=1000,unique,dive,callback_url_pattern"`
	BackchannelLogoutURL                string               `json:"backchannelLogoutURL" binding:"omitempty,http_url,backchannel_logout_url"`
	IsPublic                            bool                 `json:"isPublic"`
	PkceEnabled                         bool                 `json:"pkceEnabled"`
	RequiresReauthentication            bool                 `json:"requiresReauthentication"`
	RequiresPushedAuthorizationRequests bool                 `json:"requiresPushedAuthorizationRequests"`
	SkipConsent                         bool                 `json:"skipConsent"`
	DeviceCodeEnabled                   *bool                `json:"deviceCodeEnabled"`
	TokenSigningAlg                     string               `json:"tokenSigningAlg" binding:"omitempty,oneof=RS256 PS256 ES256 ES384 ML-DSA-65 ML-DSA-87"`
	Credentials                         ClientCredentialsDto `json:"credentials"`
	LaunchURL                           *string              `json:"launchURL" binding:"omitempty,url"`
	HasLogo                             bool                 `json:"hasLogo"`
	HasDarkLogo                         bool                 `json:"hasDarkLogo"`
	LogoURL                             *string              `json:"logoUrl"`
	DarkLogoURL                         *string              `json:"darkLogoUrl"`
	IsGroupRestricted                   bool                 `json:"isGroupRestricted"`
	AccessTokenDurationMinutes          int64                `json:"accessTokenDurationMinutes" binding:"omitempty,token_duration"`
	RefreshTokenDurationMinutes         int64                `json:"refreshTokenDurationMinutes" binding:"omitempty,token_duration"`
	ClaimMappingPolicyId                string               `json:"claimMappingPolicyId"`
	Disabled                            bool                 `json:"disabled"`
}

type ClientCreateDto struct {
	ClientUpdateDto
	ID string `json:"id" binding:"omitempty,client_id,min=2,max=128"`
}

// ClientSecretDto describes a client secret without disclosing its value, which is only ever returned right after the secret is created
type ClientSecretDto struct {
	ID string `json:"id"`
	// Prefix holds the first few characters of the secret in clear text, and is empty for secrets migrated from the single-secret column
	Prefix    string             `json:"prefix"`
	CreatedAt datatype.DateTime  `json:"createdAt"`
	ExpiresAt *datatype.DateTime `json:"expiresAt"`
	IsActive  bool               `json:"isActive"`
}

// ClientSecretCreateDto is the request body for creating a new client secret
type ClientSecretCreateDto struct {
	// Secret allows callers to supply their own value instead of having Pocket ID generate one
	Secret string `json:"secret" binding:"omitempty,min=16,printascii"`
	// ExpiresAt makes the secret unusable after the given time (if nil, secrets don't expire)
	ExpiresAt *datatype.DateTime `json:"expiresAt"`
}

// ClientSecretCreatedDto is returned when a secret is created, and is the only response that contains the secret's value
type ClientSecretCreatedDto struct {
	ClientSecretDto
	Secret string `json:"secret"`
}

type ClientCredentialsDto struct {
	FederatedIdentities []ClientFederatedIdentityDto `json:"federatedIdentities,omitempty"`
	// Secrets is read-only: secrets are managed through the dedicated client secret endpoints and any value sent by a client is ignored
	Secrets []ClientSecretDto `json:"secrets"`
}

type ClientFederatedIdentityDto struct {
	Issuer           string            `json:"issuer"`
	Subject          string            `json:"subject,omitempty"`
	Audience         string            `json:"audience,omitempty"`
	JWKS             string            `json:"jwks,omitempty"`
	PublicKeys       []json.RawMessage `json:"publicKeys,omitempty"`
	ReplayProtection bool              `json:"replayProtection"`
}

type ClientUpdateAllowedUserGroupsDto struct {
	UserGroupIDs []string `json:"userGroupIds" binding:"required"`
}

type OidcLogoutDto struct {
	IdTokenHint           string `form:"id_token_hint" json:"idTokenHint"`
	ClientId              string `form:"client_id" json:"clientId"`
	PostLogoutRedirectUri string `form:"post_logout_redirect_uri" json:"postLogoutRedirectUri"`
	State                 string `form:"state" json:"state"`
}

type OidcDeviceAuthorizationResponseDto struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

type ScopeInfoDto struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	BuiltIn     bool   `json:"builtIn"`
}

// RequestedAPIDto is the API a client asks access to, for the consent screen
type RequestedAPIDto struct {
	Name     string `json:"name"`
	Audience string `json:"audience"`
}

type DeviceCodeInfoDto struct {
	Scope     []string       `json:"scope"`
	ScopeInfo []ScopeInfoDto `json:"scopeInfo"`
	// API is the API the tokens are issued for, when the client asked for one
	API                      *RequestedAPIDto  `json:"api,omitempty"`
	ReauthenticationRequired bool              `json:"reauthenticationRequired"`
	Client                   ClientMetaDataDto `json:"client"`
}

type AuthorizedClientDto struct {
	Scope      string            `json:"scope"`
	Client     ClientMetaDataDto `json:"client"`
	LastUsedAt datatype.DateTime `json:"lastUsedAt"`
}

type ClientPreviewDto struct {
	IdToken     map[string]any `json:"idToken"`
	AccessToken map[string]any `json:"accessToken"`
	UserInfo    map[string]any `json:"userInfo"`
}

type AccessibleClientDto struct {
	ClientMetaDataDto
	LastUsedAt *datatype.DateTime `json:"lastUsedAt"`
}
