package webauthn

import (
	"github.com/go-webauthn/webauthn/protocol"

	"github.com/pocket-id/pocket-id/backend/internal/dto"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
)

type WebauthnCredentialDto struct {
	ID              string                            `json:"id"`
	Name            string                            `json:"name"`
	CredentialID    string                            `json:"credentialID"`
	AttestationType string                            `json:"attestationType"`
	Transport       []protocol.AuthenticatorTransport `json:"transport"`

	BackupEligible bool `json:"backupEligible"`
	BackupState    bool `json:"backupState"`

	AAGUID                    string `json:"aaguid"`
	HasIcon                   bool   `json:"hasIcon"`
	AttestationVerified       bool   `json:"attestationVerified"`
	VerifiedAuthenticatorName string `json:"verifiedAuthenticatorName,omitempty"`

	Outdated bool `json:"outdated"`
	Replaced bool `json:"replaced"`

	CreatedAt datatype.DateTime `json:"createdAt"`
}

type loginDto struct {
	dto.UserDto
	OutdatedPasskeyID string `json:"outdatedPasskeyId,omitempty"`
}

// relatedOriginsDto tells browsers which other origins may use the passkeys of the domain it is served on
// See https://www.w3.org/TR/webauthn-3/#sctn-related-origins
type relatedOriginsDto struct {
	Origins []string `json:"origins"`
}

type domainMoveDto struct {
	PreviousDomain   string             `json:"previousDomain,omitempty"`
	AppsUpdated      bool               `json:"appsUpdated"`
	UsersAffected    int64              `json:"usersAffected"`
	UsersRemaining   int64              `json:"usersRemaining"`
	UsersRemindable  int64              `json:"usersRemindable"`
	RemindedAt       *datatype.DateTime `json:"remindedAt,omitempty"`
	OutdatedPasskeys int64              `json:"outdatedPasskeys"`
}

type domainMoveUpdateDto struct {
	AppsUpdated bool `json:"appsUpdated"`
}

type remainingUserDto struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	Email       *string `json:"email"`
	FirstName   string  `json:"firstName"`
	LastName    string  `json:"lastName"`
	DisplayName string  `json:"displayName"`
}

type webauthnCredentialUpdateDto struct {
	Name string `json:"name" binding:"required,min=1,max=50"`
}

// passkeyEndpointsDto is the W3C passkey endpoints document, which tells a credential manager where a user adds and manages passkeys
// See https://www.w3.org/TR/passkey-endpoints/
type passkeyEndpointsDto struct {
	Enroll string `json:"enroll,omitempty"`
	Manage string `json:"manage,omitempty"`
}
