package frontend

import (
	"html"
	"strings"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/i18n"
)

// linkPreviewTags returns the Open Graph tags chat apps show for a link to the page at the path
// The texts are UI messages by locale and key, which frontend/vite-plugin-link-previews.ts picks
func linkPreviewTags(texts map[string]map[string]string, path, acceptLanguage, appName string) string {
	// Crawlers are signed out, so every page they can't open is described as the sign-in page
	title, description := "sign_in_to_appname", "auth_confirm_its_you_to_continue"
	switch {
	case strings.HasPrefix(path, "lc/"):
		description = "auth_login_code_from_link_description"
	case strings.HasPrefix(path, "st/"):
		title, description = "auth_accept_invite", "auth_create_your_account"
	case path == "signup":
		title, description = "signup", "auth_create_your_account"
	}

	locale := "en"
	match := i18n.Match(acceptLanguage)
	if match != nil {
		locale = *match
	}
	text := func(key string) string {
		return html.EscapeString(strings.ReplaceAll(texts[locale][key], "{appName}", appName))
	}

	// The URL leaves out the path, because it can hold a login code or signup token
	appURL := html.EscapeString(common.EnvConfig.AppURL)
	return `<meta property="og:title" content="` + text(title) + `" />` +
		`<meta property="og:description" content="` + text(description) + `" />` +
		`<meta property="og:url" content="` + appURL + `" />` +
		`<meta property="og:image" content="` + appURL + `/api/application-assets/square-logo" />`
}
