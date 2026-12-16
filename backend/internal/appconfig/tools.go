package appconfig

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/userfields"
)

// RegisterTools registers the MCP tools for reading and changing the application configuration
func (s *AppConfigService) RegisterTools(t *mcp.Tools) {
	mcp.AddTool(t, mcp.Tool{
		Name:        "get_application_configuration",
		Description: "Get every setting of the application configuration. Passwords are redacted. Settings listed in setInEnvironment are set through environment variables and can't be changed with update_application_configuration, and with uiConfigDisabled no setting can.",
		Effect:      mcp.ReadOnly,
	}, authz.ConfigRead, s.getConfigTool)
	mcp.AddTool(t, mcp.Tool{
		Name: "update_application_configuration",
		Description: "Change settings of the application configuration. Only the given settings change, and an empty string resets a text setting to its default. " +
			"Changing any ldap* or smtp* setting or cimdUrlAllowlist needs the admin-access:write scope. " +
			"Passwords can't be set here, so changing smtpHost, smtpPort or ldapUrl while a password is stored fails, and the admin has to make that change in the Pocket ID settings. " +
			"Ask before weakening security: open sign-ups let anyone join the default groups and claims, emailLoginCodes lets whoever reads a user's mailbox sign in as them (and emailLoginCodesForAdmins as an admin), emailsVerified trusts every new email address, and a very short sessionDuration signs users out constantly.",
		Effect: mcp.Write,
	}, authz.ConfigWrite, s.updateConfigTool)
}

// updateConfigInput leaves out the passwords, which must not pass through a chat, and appearance, which the frontend defines
type updateConfigInput struct {
	AppName                            *string               `json:"appName,omitempty" jsonschema:"Name shown in the UI and emails, at most 30 characters"`
	SessionDuration                    *int                  `json:"sessionDuration,omitempty" jsonschema:"Minutes a sign-in lasts"`
	HomePageURL                        *string               `json:"homePageUrl,omitempty" jsonschema:"Page users land on after signing in to Pocket ID"`
	EmailsVerified                     *bool                 `json:"emailsVerified,omitempty" jsonschema:"Whether new email addresses count as verified without a check"`
	AllowOwnAccountEdit                *bool                 `json:"allowOwnAccountEdit,omitempty" jsonschema:"Whether users may edit their own name, username and email"`
	AllowUserSignups                   *string               `json:"allowUserSignups,omitempty" jsonschema:"Who may sign up: disabled, withToken (with a sign-up link) or open (anyone)"`
	SignupDefaultUserGroupIDs          *[]string             `json:"signupDefaultUserGroupIDs,omitempty" jsonschema:"IDs of the groups new sign-ups join, replacing the current ones"`
	SignupDefaultCustomClaims          *[]dto.CustomClaimDto `json:"signupDefaultCustomClaims,omitempty" jsonschema:"Custom claims new sign-ups get, replacing the current ones"`
	UserFields                         *[]userfields.Field   `json:"userFields,omitempty" jsonschema:"Fields of the user profile, replacing the current ones. The built-in keys first_name, last_name, display_name and email take only required, userAccess (hidden, readonly or editable) and groupAccess, a list of groupId and userAccess that overrides userAccess for the members of a group, where the most permissive match wins and which replaces userAccess, so it can also restrict. Other keys are custom fields that need a label and may have a type (text, multiline, boolean or select), options, pattern and maxLength"`
	PreferGroupCustomClaims            *bool                 `json:"preferGroupCustomClaims,omitempty" jsonschema:"Whether the custom claim values of a user's groups win over the user's own value for the same key in tokens"`
	RequireUserEmail                   *bool                 `json:"requireUserEmail,omitempty" jsonschema:"Whether every user must have an email address"`
	SmtpEnabled                        *bool                 `json:"smtpEnabled,omitempty" jsonschema:"Whether Pocket ID sends emails, which needs smtpHost and smtpFrom"`
	SmtpHost                           *string               `json:"smtpHost,omitempty"`
	SmtpPort                           *int                  `json:"smtpPort,omitempty"`
	SmtpFrom                           *string               `json:"smtpFrom,omitempty" jsonschema:"Sender email address"`
	SmtpUser                           *string               `json:"smtpUser,omitempty"`
	SmtpTls                            *string               `json:"smtpTls,omitempty" jsonschema:"none, starttls or tls"`
	SmtpSkipCertVerify                 *bool                 `json:"smtpSkipCertVerify,omitempty"`
	EmailVerification                  *string               `json:"emailVerification,omitempty" jsonschema:"disabled, optional or required, where required withholds the scopes of users until they verify their email and needs SMTP"`
	LdapEnabled                        *bool                 `json:"ldapEnabled,omitempty"`
	LdapUrl                            *string               `json:"ldapUrl,omitempty"`
	LdapBindDn                         *string               `json:"ldapBindDn,omitempty"`
	LdapBase                           *string               `json:"ldapBase,omitempty" jsonschema:"Base DN to search users and groups in"`
	LdapUserSearchFilter               *string               `json:"ldapUserSearchFilter,omitempty"`
	LdapUserGroupSearchFilter          *string               `json:"ldapUserGroupSearchFilter,omitempty"`
	LdapSkipCertVerify                 *bool                 `json:"ldapSkipCertVerify,omitempty"`
	LdapAttributeUserUniqueIdentifier  *string               `json:"ldapAttributeUserUniqueIdentifier,omitempty"`
	LdapAttributeUserUsername          *string               `json:"ldapAttributeUserUsername,omitempty"`
	LdapAttributeUserEmail             *string               `json:"ldapAttributeUserEmail,omitempty"`
	LdapAttributeUserFirstName         *string               `json:"ldapAttributeUserFirstName,omitempty"`
	LdapAttributeUserLastName          *string               `json:"ldapAttributeUserLastName,omitempty"`
	LdapAttributeUserDisplayName       *string               `json:"ldapAttributeUserDisplayName,omitempty"`
	LdapAttributeUserProfilePicture    *string               `json:"ldapAttributeUserProfilePicture,omitempty"`
	LdapAttributeUserLanguage          *string               `json:"ldapAttributeUserLanguage,omitempty"`
	LdapAttributeGroupMember           *string               `json:"ldapAttributeGroupMember,omitempty"`
	LdapAttributeGroupUniqueIdentifier *string               `json:"ldapAttributeGroupUniqueIdentifier,omitempty"`
	LdapAttributeGroupName             *string               `json:"ldapAttributeGroupName,omitempty"`
	LdapAdminGroupName                 *string               `json:"ldapAdminGroupName,omitempty" jsonschema:"Name of the LDAP group whose members become admins"`
	LdapSoftDeleteUsers                *bool                 `json:"ldapSoftDeleteUsers,omitempty" jsonschema:"Whether users that leave LDAP are disabled instead of deleted"`
	LdapAllowProfilePictureOverride    *bool                 `json:"ldapAllowProfilePictureOverride,omitempty"`
	WebauthnUserVerification           *string               `json:"webauthnUserVerification,omitempty" jsonschema:"required or preferred, for new passkeys"`
	WebauthnAllowSyncedPasskeys        *bool                 `json:"webauthnAllowSyncedPasskeys,omitempty" jsonschema:"Whether new passkeys may be synced between devices"`
	WebauthnAuthenticatorAttachment    *string               `json:"webauthnAuthenticatorAttachment,omitempty" jsonschema:"any, platform or cross-platform, for new passkeys"`
	WebauthnAttestation                *string               `json:"webauthnAttestation,omitempty" jsonschema:"none, verified, l1, l2 or l3, the certification new passkeys need"`
	DeviceLoginEnabled                 *bool                 `json:"deviceLoginEnabled,omitempty" jsonschema:"Whether users may sign in by scanning a QR code with a signed-in device"`
	EmailLoginCodes                    *string               `json:"emailLoginCodes,omitempty" jsonschema:"disabled, enabled or optIn: whether anyone may request a login code by email for a user, where optIn only sends codes to users who turned them on, which needs SMTP"`
	EmailLoginCodesForAdmins           *bool                 `json:"emailLoginCodesForAdmins,omitempty" jsonschema:"Whether admins can get login codes by email too"`
	CIMDURLAllowlist                   *[]string             `json:"cimdUrlAllowlist,omitempty" jsonschema:"URL patterns of the client metadata documents apps may sign in with, where * matches any characters, replacing the current ones"`
	AutoCreateClientSecret             *bool                 `json:"autoCreateClientSecret,omitempty" jsonschema:"Whether a new client gets a secret right away"`
	EnabledFeatures                    *[]string             `json:"enabledFeatures,omitempty" jsonschema:"Optional features whose pages the admin UI shows, out of ldap, scim, customClaims, apis, apiKeys, cimd, federatedCredentials and claimMappings, replacing the current ones"`
}

type configResult struct {
	Settings         map[string]string `json:"settings"`
	SetInEnvironment []string          `json:"setInEnvironment"`
	UIConfigDisabled bool              `json:"uiConfigDisabled"`
}

func (s *AppConfigService) getConfigTool(ctx context.Context, _ mcp.Call, _ struct{}) (any, error) {
	variables, err := s.ListAppConfig(ctx, true)
	if err != nil {
		return nil, err
	}
	return toConfigResult(variables), nil
}

func (s *AppConfigService) updateConfigTool(ctx context.Context, call mcp.Call, input updateConfigInput) (any, error) {
	patch, err := s.configPatch(input)
	if err != nil {
		return nil, err
	}

	variables, err := s.UpdateAppConfig(ctx, dto.MergePatch[AppConfigUpdateDto](patch), call.Principal)
	if err != nil {
		return nil, err
	}
	return toConfigResult(variables), nil
}

// configPatch turns the given settings into the string values the configuration stores, as a merge patch
// The service silently skips a setting set in the environment, so it is rejected here to tell the model the change didn't happen
func (s *AppConfigService) configPatch(input updateConfigInput) (map[string]any, error) {
	// Encode the input to get only the given settings, keyed by their name
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	err = json.Unmarshal(encoded, &fields)
	if err != nil {
		return nil, err
	}

	patch := make(map[string]any, len(fields))
	for key, value := range fields {
		if _, overridden := s.envOverrides[key]; overridden {
			envName, _ := appConfigEnvName(key)
			return nil, apperror.ValidationMessage(fmt.Sprintf("%s is set through the environment variable %s and can't be changed here", key, envName))
		}

		// Strings are stored as they are, while booleans, numbers and lists are stored as their JSON
		var text string
		if json.Unmarshal(value, &text) != nil {
			text = string(value)
		}
		patch[key] = text
	}
	return patch, nil
}

func toConfigResult(variables []AppConfigVariable) configResult {
	result := configResult{
		Settings:         make(map[string]string, len(variables)),
		SetInEnvironment: []string{},
		UIConfigDisabled: common.EnvConfig.UiConfigDisabled,
	}
	for _, variable := range variables {
		result.Settings[variable.Key] = variable.Value
		if variable.EnvOverride {
			result.SetInEnvironment = append(result.SetInEnvironment, variable.Key)
		}
	}
	return result
}
