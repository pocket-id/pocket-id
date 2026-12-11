package dto

import (
	"errors"

	"github.com/gin-gonic/gin/binding"

	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
)

type UserDto struct {
	ID            string                `json:"id"`
	Username      string                `json:"username"`
	Email         *string               `json:"email"`
	EmailVerified bool                  `json:"emailVerified"`
	FirstName     string                `json:"firstName"`
	LastName      *string               `json:"lastName"`
	DisplayName   string                `json:"displayName"`
	IsAdmin       bool                  `json:"isAdmin"`
	Locale        *string               `json:"locale"`
	CustomClaims  []CustomClaimDto      `json:"customClaims"`
	UserGroups    []UserGroupMinimalDto `json:"userGroups"`
	LdapID        *string               `json:"ldapId"`
	Disabled      bool                  `json:"disabled"`

	EmailVerificationDeadline *datatype.DateTime `json:"emailVerificationDeadline,omitempty"`
}

// UserSummaryDto is a user in a list, without the claims and groups that only loading the user itself returns
type UserSummaryDto struct {
	ID            string  `json:"id"`
	Username      string  `json:"username"`
	Email         *string `json:"email"`
	EmailVerified bool    `json:"emailVerified"`
	DisplayName   string  `json:"displayName"`
	IsAdmin       bool    `json:"isAdmin"`
	Disabled      bool    `json:"disabled"`
	LdapID        *string `json:"ldapId"`
}

type UserCreateDto struct {
	ID            string   `json:"id" binding:"omitempty,uuid"`
	Username      string   `json:"username" binding:"required,username,min=1,max=50" unorm:"nfc"`
	Email         *string  `json:"email" binding:"omitempty,email" unorm:"nfc"`
	EmailVerified bool     `json:"emailVerified"`
	FirstName     string   `json:"firstName" binding:"max=50" unorm:"nfc"`
	LastName      string   `json:"lastName" binding:"max=50" unorm:"nfc"`
	DisplayName   string   `json:"displayName" binding:"max=100" unorm:"nfc"`
	IsAdmin       bool     `json:"isAdmin"`
	Locale        *string  `json:"locale"`
	Disabled      bool     `json:"disabled"`
	UserGroupIds  []string `json:"userGroupIds"`
	LdapID        string   `json:"-"`
	// CustomClaims replaces the sign-up defaults when it is given, where an empty list leaves the new user without claims
	CustomClaims *[]CustomClaimDto `json:"customClaims" binding:"omitempty,dive"`
}

func (u UserCreateDto) Validate() error {
	e, ok := binding.Validator.Engine().(interface {
		Struct(s any) error
	})
	if !ok {
		return errors.New("validator does not implement the expected interface")
	}

	return e.Struct(u)
}

type UserPreferencesDto struct {
	SignInNotifications              string             `json:"signInNotifications" binding:"required,oneof=disabled always unrecognizedBrowser"`
	APIKeyExpiryEmails               bool               `json:"apiKeyExpiryEmails"`
	EmailLoginCodes                  *bool              `json:"emailLoginCodes"`
	PinnedApps                       []string           `json:"pinnedApps" binding:"required,max=100,dive,max=128"`
	BackupPasskeyReminderDismissedAt *datatype.DateTime `json:"backupPasskeyReminderDismissedAt"`
}

type EmailVerificationDto struct {
	Token string `json:"token" binding:"required"`
}

type UserUpdateUserGroupDto struct {
	UserGroupIds []string `json:"userGroupIds" binding:"required"`
}
