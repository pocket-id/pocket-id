package model

import datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"

// When a user gets an email about a sign-in to their account
const (
	SignInNotificationsDisabled            = "disabled"
	SignInNotificationsAlways              = "always"
	SignInNotificationsUnrecognizedBrowser = "unrecognizedBrowser"
)

// UserPreference holds the choices a user makes for their own account
// Every user has a row from the moment they are created, with the defaults the schema sets
type UserPreference struct {
	UserID              string `gorm:"primaryKey"`
	SignInNotifications string
	APIKeyExpiryEmails  bool
	// EmailLoginCodes is nil until the user chooses, which leaves it to the admin's default
	EmailLoginCodes *bool
	PinnedApps      datatype.StringList
	// BackupPasskeyReminderDismissedAt is when the user last hid the reminder to add a second passkey, which comes back after a while
	BackupPasskeyReminderDismissedAt *datatype.DateTime
}
