package model

import (
	"cmp"
	"database/sql/driver"
	"encoding/json"
	"slices"
	"time"

	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

type UserAuthorizedClient struct {
	Scope      datatype.StringList
	LastUsedAt datatype.DateTime `sortable:"true"`

	UserID string `gorm:"primary_key;"`
	User   User

	ClientID string `gorm:"primary_key;"`
	Client   Client
}

// ClientType identifies how a client was registered.
type ClientType string

const (
	ClientTypeStandard ClientType = "standard"
	ClientTypeCIMD     ClientType = "cimd"

	// DefaultAccessTokenDurationMinutes is the access-token lifetime used for new clients
	DefaultAccessTokenDurationMinutes int64 = 60
	// DefaultRefreshTokenDurationMinutes is the refresh-token lifetime used for new clients
	DefaultRefreshTokenDurationMinutes int64 = 30 * 24 * 60
	// MinTokenDurationMinutes is the shortest configurable token lifetime
	MinTokenDurationMinutes int64 = 1
	// MaxTokenDurationMinutes is the longest configurable token lifetime
	MaxTokenDurationMinutes int64 = 365 * 24 * 60

	// MaxClientSecrets is the number of secrets a single client can have at the same time, including expired ones
	MaxClientSecrets = 20
	// ClientSecretPrefixLength is how many leading characters of a client secret are kept in clear text so admins can tell secrets apart
	ClientSecretPrefixLength = 4
)

type Client struct {
	Base

	Name                                string `sortable:"case-insensitive"`
	Notes                               string
	CallbackURLs                        datatype.StringList
	LogoutCallbackURLs                  datatype.StringList
	BackchannelLogoutURL                string
	ImageType                           *string
	DarkImageType                       *string
	IsPublic                            bool `filterable:"true"`
	PkceEnabled                         bool `sortable:"true" filterable:"true"`
	RequiresReauthentication            bool `sortable:"true" filterable:"true"`
	RequiresPushedAuthorizationRequests bool `sortable:"true" filterable:"true"`
	SkipConsent                         bool `sortable:"true" filterable:"true"`
	DeviceCodeDisabled                  bool
	TokenSigningAlg                     string
	Disabled                            bool `sortable:"true" filterable:"true"`
	Credentials                         ClientCredentials
	LaunchURL                           *string
	IsGroupRestricted                   bool       `sortable:"true" filterable:"true"`
	PkceSupported                       bool       `sortable:"true" filterable:"true"`
	ClientType                          ClientType `gorm:"default:standard" sortable:"true" filterable:"true"`
	MetadataExpiresAt                   *datatype.DateTime
	MetadataGrantTypes                  datatype.StringList
	AccessTokenDurationMinutes          int64 `gorm:"default:60"`
	RefreshTokenDurationMinutes         int64 `gorm:"default:43200"`

	AllowedUserGroups     []UserGroup `gorm:"many2many:clients_allowed_user_groups;"`
	CreatedByID           *string
	CreatedBy             *User
	UserAuthorizedClients []UserAuthorizedClient `gorm:"foreignKey:ClientID;references:ID"`
	ClaimMappingPolicyId  *string
}

// IsValidTokenDurationMinutes reports whether a duration is within the configurable range
func IsValidTokenDurationMinutes(minutes int64) bool {
	return minutes >= MinTokenDurationMinutes && minutes <= MaxTokenDurationMinutes
}

func (c Client) HasLogo() bool {
	return c.ImageType != nil && *c.ImageType != ""
}

func (c Client) HasDarkLogo() bool {
	return c.DarkImageType != nil && *c.DarkImageType != ""
}

// DeviceCodeEnabled reports whether the client may use the device authorization grant
// The column stores the inverse so every client, however it is created, has the grant unless an admin turns it off
func (c Client) DeviceCodeEnabled() bool {
	return !c.DeviceCodeDisabled
}

// IsMetadataDocument reports whether the client was synthesized from an OAuth
// Client ID Metadata Document. Its ID is then the https URL of the document.
func (c Client) IsMetadataDocument() bool {
	return c.ClientType == ClientTypeCIMD
}

// FederatedIdentity returns the first federated identity that trusts the subject of the issuer
// An identity without a subject trusts the client's own ID
func (c Client) FederatedIdentity(issuer, subject string) (ClientFederatedIdentity, bool) {
	for _, fi := range c.Credentials.FederatedIdentities {
		if fi.Issuer == issuer && cmp.Or(fi.Subject, c.ID) == subject {
			return fi, true
		}
	}

	return ClientFederatedIdentity{}, false
}

type ClientCredentials struct { //nolint:recvcheck
	FederatedIdentities []ClientFederatedIdentity `json:"federatedIdentities,omitempty"`
	Secrets             []ClientSecret            `json:"secrets,omitempty"`
}

// ClientSecretHashAlgorithm identifies how the hash of a client secret was computed
type ClientSecretHashAlgorithm string

const (
	// ClientSecretHashSHA256 is used by every client secret generated by Pocket ID
	// A plain hash is enough because client secrets are generated with enough entropy that they cannot be brute-forced
	ClientSecretHashSHA256 ClientSecretHashAlgorithm = "sha256"

	// ClientSecretHashBcrypt is only found on secrets migrated from the single-secret column that Pocket ID used before it supported multiple secrets
	// Those hashes cannot be converted to SHA-256, so they are kept as-is and verified with bcrypt until the admin rotates the secret
	ClientSecretHashBcrypt ClientSecretHashAlgorithm = "bcrypt"
)

// ClientSecret is a single client secret of a client, stored hashed in the credentials JSON document
type ClientSecret struct {
	ID        string                    `json:"id"`
	Algorithm ClientSecretHashAlgorithm `json:"alg"`
	Hash      string                    `json:"hash"`
	// Prefix is empty for secrets migrated from the single-secret column, whose value was never stored
	Prefix    string             `json:"prefix,omitempty"`
	CreatedAt datatype.DateTime  `json:"createdAt"`
	ExpiresAt *datatype.DateTime `json:"expiresAt,omitempty"`
}

// IsActive reports whether the secret can still be used to authenticate the client
func (s ClientSecret) IsActive() bool {
	return !s.IsExpiredAt(time.Now())
}

// IsExpiredAt reports whether the secret is expired at the given time
// Secrets without an expiration date are always valid
func (s ClientSecret) IsExpiredAt(now time.Time) bool {
	return s.ExpiresAt != nil && !now.Before(s.ExpiresAt.ToTime())
}

// EncodedHash returns the secret's hash with its algorithm prepended, in the format "<alg>:<hash>"
// Fosite compares hashes without any other context, so the algorithm has to travel alongside the hash
func (s ClientSecret) EncodedHash() []byte {
	return []byte(string(s.Algorithm) + ":" + s.Hash)
}

// ActiveSecrets returns the secrets that have not expired yet, ordered from the most recently created to the oldest
func (cc ClientCredentials) ActiveSecrets() []ClientSecret {
	now := time.Now()
	active := make([]ClientSecret, 0, len(cc.Secrets))
	for _, secret := range cc.Secrets {
		if !secret.IsExpiredAt(now) {
			active = append(active, secret)
		}
	}

	// Sort the copy so the primary hash is always the most recently created active secret
	slices.SortStableFunc(active, func(a, b ClientSecret) int {
		return b.CreatedAt.ToTime().Compare(a.CreatedAt.ToTime())
	})

	return active
}

type ClientFederatedIdentity struct {
	Issuer           string            `json:"issuer"`
	Subject          string            `json:"subject,omitempty"`
	Audience         string            `json:"audience,omitempty"`
	JWKS             string            `json:"jwks,omitempty"`       // URL of the JWKS - mutually exclusive with PublicKeys
	PublicKeys       []json.RawMessage `json:"publicKeys,omitempty"` // Raw JWKs - mutually exclusive with JWKS
	ReplayProtection bool              `json:"replayProtection,omitempty"`
}

func (cc *ClientCredentials) Scan(value any) error {
	return utils.UnmarshalJSONFromDatabase(cc, value)
}

func (cc ClientCredentials) Value() (driver.Value, error) {
	return json.Marshal(cc)
}
