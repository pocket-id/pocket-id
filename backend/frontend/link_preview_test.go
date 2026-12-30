package frontend

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pocket-id/pocket-id/backend/internal/common"
)

func TestLinkPreviewTags(t *testing.T) {
	originalAppURL := common.EnvConfig.AppURL
	common.EnvConfig.AppURL = "https://id.example.com"
	t.Cleanup(func() { common.EnvConfig.AppURL = originalAppURL })

	texts := map[string]map[string]string{
		"en": {
			"sign_in_to_appname":                    "Sign in to {appName}",
			"auth_confirm_its_you_to_continue":      "Confirm it’s you",
			"auth_login_code_from_link_description": "Continue with your login code",
			"auth_accept_invite":                    "Accept invite",
			"signup":                                "Sign up",
			"auth_create_your_account":              "Create your {appName} account",
		},
		"de": {
			"sign_in_to_appname":               "Anmelden bei {appName}",
			"auth_confirm_its_you_to_continue": "Bestätige, dass du es bist",
		},
	}

	tests := []struct {
		name           string
		path           string
		acceptLanguage string
		title          string
		description    string
	}{
		{"login code", "lc/s3cret", "", "Sign in to Homelab", "Continue with your login code"},
		{"signup token", "st/s3cret", "", "Accept invite", "Create your Homelab account"},
		{"open signup", "signup", "", "Sign up", "Create your Homelab account"},
		{"page behind the sign-in", "settings/apps", "", "Sign in to Homelab", "Confirm it’s you"},
		{"translated", "", "de-CH,de;q=0.9", "Anmelden bei Homelab", "Bestätige, dass du es bist"},
		{"unknown language", "", "tlh", "Sign in to Homelab", "Confirm it’s you"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The exact output also proves that the login code or signup token in the path stays out of the tags
			assert.Equal(t,
				`<meta property="og:title" content="`+tt.title+`" />`+
					`<meta property="og:description" content="`+tt.description+`" />`+
					`<meta property="og:url" content="https://id.example.com" />`+
					`<meta property="og:image" content="https://id.example.com/api/application-assets/square-logo" />`,
				linkPreviewTags(texts, tt.path, tt.acceptLanguage, "Homelab"),
			)
		})
	}

	t.Run("app name can't leave its attribute", func(t *testing.T) {
		tags := linkPreviewTags(texts, "", "", `"><script>`)
		assert.Contains(t, tags, `content="Sign in to &#34;&gt;&lt;script&gt;"`)
	})
}
