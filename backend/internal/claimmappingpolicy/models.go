package claimmappingpolicy

import (
	"database/sql/driver"
	"encoding/json"

	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// BuiltInClaimMappingPolicyID is the ID of the policy that Bootstrap writes on every startup, which is read-only except for its default flag
const BuiltInClaimMappingPolicyID = "00000000-0000-0000-0000-000000000000"

// ClaimMappingPolicy defines a set of claim mappings that can be applied to a client.
// There's only one default claim mapping set, but additional sets can be created for specific clients if needed.
type ClaimMappingPolicy struct {
	model.Base

	Name      string `sortable:"case-insensitive"`
	IsDefault bool   `sortable:"true"`

	ClaimMappings ClaimMappings
}

func (ClaimMappingPolicy) TableName() string { return "claim_mapping_policies" }

// CustomScope is an admin-defined OIDC scope that claim mappings can be released with, like the built-in ones
// A client may request it when its claim mapping policy releases at least one claim with it
type CustomScope struct {
	model.Base

	Key         string `sortable:"true"`
	Name        string `sortable:"case-insensitive"`
	Description string
	Icon        string

	// Policies holds the names of the policies that release claims with the scope, and is only filled when listing
	Policies []string `gorm:"-"`
}

func (CustomScope) TableName() string { return "custom_scopes" }

// ClaimMappings used to store the claim mappings as json in the database.
type ClaimMappings []ClaimMapping //nolint:recvcheck

func (ocm *ClaimMappings) Scan(value any) error {
	return utils.UnmarshalJSONFromDatabase(ocm, value)
}

func (ocm ClaimMappings) Value() (driver.Value, error) {
	return json.Marshal(ocm)
}

// ClaimMapping defines how a claim is mapped from a source to a target claim name
// It can be used to map claims from user fields, custom claims, or static values to a specific claim name in the token
// The claim can be included in the access token and/or ID token, following the scope of the request.
type ClaimMapping struct {
	ClaimName   string                 `json:"claimName"`
	SourceType  ClaimMappingSourceType `json:"sourceType"`
	SourceValue string                 `json:"sourceValue"`
	Scope       datatype.StringList    `json:"scope"`
	AccessToken bool                   `json:"accessToken"`
	IDToken     bool                   `json:"idToken"`
	UserInfo    bool                   `json:"userInfo"`
}

type ClaimMappingSourceType string

const (
	MappingSourceUserField   ClaimMappingSourceType = "user_field"
	MappingSourceCustomClaim ClaimMappingSourceType = "custom_claim"
	MappingSourceStatic      ClaimMappingSourceType = "static"
)

type UserField string

const (
	UserFieldID            UserField = "id"
	UserFieldEmail         UserField = "email"
	UserFieldEmailVerified UserField = "email_verified"
	UserFieldFirstName     UserField = "first_name"
	UserFieldLastName      UserField = "last_name"
	UserFieldDisplayName   UserField = "display_name"
	UserFieldFullName      UserField = "full_name"
	UserFieldUsername      UserField = "username"
	UserFieldLocale        UserField = "locale"
	UserFieldPicture       UserField = "picture"
	UserFieldGroups        UserField = "groups"
	UserFieldClientGroups  UserField = "client_groups"
)
