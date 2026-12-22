package appconfig

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/userfields"
)

func TestUpdateConfigTool(t *testing.T) {
	call := mcp.Call{Principal: adminAccess}

	t.Run("stores the given settings as strings and leaves the others", func(t *testing.T) {
		setUIConfigDisabled(t, false)
		svc := newActorBackedService(t)

		_, err := svc.updateConfigTool(t.Context(), call, updateConfigInput{
			SessionDuration:           new(60),
			EmailsVerified:            new(true),
			SignupDefaultCustomClaims: &[]dto.CustomClaimDto{{Key: "department", Value: "sales"}},
			CIMDURLAllowlist:          &[]string{"https://app.example.com/*"},
			UserFields:                &[]userfields.Field{{Key: "department", Label: "Department", Type: userfields.TypeText, UserAccess: userfields.AccessEditable}},
		})
		require.NoError(t, err)
		cfg, err := svc.GetConfig(t.Context())
		require.NoError(t, err)
		assert.Equal(t, AppConfigValue("60"), cfg.SessionDuration)
		assert.Equal(t, AppConfigValue("true"), cfg.EmailsVerified)
		assert.JSONEq(t, `[{"key":"department","value":"sales"}]`, cfg.SignupDefaultCustomClaims.String())
		assert.Equal(t, AppConfigValue(`["https://app.example.com/*"]`), cfg.CIMDURLAllowlist)
		assert.Equal(t, "Department", cfg.ParsedUserFields().Custom()[0].Label)
		assert.Equal(t, getDefaultConfig().AppName, cfg.AppName)

		// An empty list clears the setting instead of being left out
		_, err = svc.updateConfigTool(t.Context(), call, updateConfigInput{CIMDURLAllowlist: &[]string{}})
		require.NoError(t, err)
		cfg, err = svc.GetConfig(t.Context())
		require.NoError(t, err)
		assert.Equal(t, AppConfigValue("[]"), cfg.CIMDURLAllowlist)
	})

	t.Run("rejects a setting set in the environment", func(t *testing.T) {
		setUIConfigDisabled(t, false)
		t.Setenv("APP_NAME", "Env App")
		svc := newActorBackedService(t)

		_, err := svc.updateConfigTool(t.Context(), call, updateConfigInput{AppName: new("UI App"), SessionDuration: new(60)})
		require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
		require.ErrorContains(t, err, "APP_NAME")

		cfg, err := svc.GetConfig(t.Context())
		require.NoError(t, err)
		assert.Equal(t, getDefaultConfig().SessionDuration, cfg.SessionDuration)

		result, err := svc.getConfigTool(t.Context(), call, struct{}{})
		require.NoError(t, err)
		assert.Equal(t, []string{"appName"}, result.(configResult).SetInEnvironment)
	})
}
