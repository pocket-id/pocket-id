package cookie

import (
	"strings"

	"github.com/pocket-id/pocket-id/backend/internal/common"
)

// #nosec G101 -- cookie name, not a credential
var (
	KnownBrowserCookieName          = "__Host-known_browser"
	SessionTokenCookieName          = "__Host-session_token"
	SessionIdCookieName             = "__Host-session"
	DeviceTokenCookieName           = "__Host-device_token"
	DeviceLoginTokenCookieName      = "__Secure-device_login_token"
	ReauthenticationTokenCookieName = "__Secure-reauthentication_token"
	InteractionCookieName           = "__Host-interaction"
)

func init() {
	if strings.HasPrefix(common.EnvConfig.AppURL, "http://") {
		KnownBrowserCookieName = "known_browser"
		SessionTokenCookieName = "session_token"
		SessionIdCookieName = "session"
		DeviceTokenCookieName = "device_token"
		DeviceLoginTokenCookieName = "device_login_token"
		ReauthenticationTokenCookieName = "reauthentication_token"
		InteractionCookieName = "interaction"
	}
}

// SessionBindingCookieName is the name of the short-lived cookie that proves the browser of a device-bound session still holds its device key
func SessionBindingCookieName(sessionID string) string {
	return "__Host-session_binding_" + sessionID
}
