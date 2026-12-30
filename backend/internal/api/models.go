package api

import (
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/oidc"
)

// BuiltInAPIID is the ID of the API that represents Pocket ID itself, which Bootstrap writes on every startup and admins can only grant clients access to
// Compare it against the ID of a loaded row, never one from a request, since Postgres also matches other spellings of the same UUID
const BuiltInAPIID = "00000000-0000-0000-0000-000000000000"

type API struct {
	model.Base

	Name             string `sortable:"case-insensitive"`
	Audience         string `sortable:"case-insensitive"`
	UpdatedAt        *datatype.DateTime
	AllowCIMDClients bool `gorm:"column:allow_cimd_clients"`
	// AccessTokenSigningAlg signs the access tokens issued for the API, where an empty one follows the default key
	AccessTokenSigningAlg string
	// ClientID is the client the API itself authenticates with, which may exchange the access tokens the API receives
	ClientID *string

	Permissions []Permission `gorm:"foreignKey:APIID;references:ID;constraint:OnDelete:CASCADE"`
}

type Permission struct {
	model.Base

	APIID                 string `gorm:"column:api_id"`
	Key                   string `sortable:"true"`
	Name                  string
	Description           *string
	AllowedForCIMDClients bool `gorm:"column:allowed_for_cimd_clients"`
	Icon                  string
}

func (Permission) TableName() string { return "api_permissions" }

type ClientAllowedAPI struct {
	ClientID    string
	APIID       string `gorm:"column:api_id"`
	SubjectType oidc.SubjectType
}

func (ClientAllowedAPI) TableName() string {
	return "clients_allowed_apis"
}

type ClientAllowedAPIPermission struct {
	ClientID        string
	APIPermissionID string
	SubjectType     oidc.SubjectType
}

func (ClientAllowedAPIPermission) TableName() string {
	return "clients_allowed_api_permissions"
}
