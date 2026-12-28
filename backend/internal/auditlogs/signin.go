package auditlogs

import (
	"context"
	"log/slog"

	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// CreateSignIn records a successful login and applies the user's notification preference
// The caller must send the notification only after the login commits
func (s *service) CreateSignIn(ctx context.Context, event Event, ipAddress, userAgent, userID, browserToken string, tx *gorm.DB) SignInResult {
	// A client that hangs up must neither lose the entry nor turn the history lookup into "no new browser"
	ctx = context.WithoutCancel(ctx)

	// Compare the sign-in history against the User-Agent as it is stored
	userAgent = utils.TruncateUserAgent(userAgent)

	data := Data{}
	if s.isNewBrowser(ctx, tx, userID, userAgent) {
		data["newBrowser"] = "true"
	}
	entry, created := s.Create(ctx, event, ipAddress, userAgent, userID, data, tx)
	result := SignInResult{AuditLog: entry, Created: created}
	if !created {
		return result
	}

	// A failed lookup must not fail the sign-in, which only costs the user this notification
	var preference model.UserPreference
	err := tx.WithContext(ctx).Where("user_id = ?", userID).First(&preference).Error
	if err != nil {
		slog.ErrorContext(ctx, "Failed to load the user's notification preference", slog.Any("error", err))
		return result
	}

	// Only notifications for unrecognized browsers need the persistent browser cookie
	switch preference.SignInNotifications {
	case model.SignInNotificationsAlways:
		result.Notify = true
		return result
	case model.SignInNotificationsUnrecognizedBrowser:
		known, token, err := s.rememberBrowser(userID, browserToken)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to remember sign-in browser", slog.Any("error", err))
		}
		result.KnownBrowserToken = token
		if known {
			return result
		}
	default:
		return result
	}

	// A browser without the cookie is still recognized by an earlier successful sign-in from the same address and User-Agent
	var count int64
	query := tx.WithContext(ctx).Model(&AuditLog{}).
		Where("user_id = ? AND user_agent = ? AND id <> ?", userID, userAgent, entry.ID).
		Where("event IN ?", signInEvents)
	if entry.IpAddress == nil {
		query = query.Where("ip_address IS NULL")
	} else {
		query = query.Where("ip_address = ?", *entry.IpAddress)
	}
	if err := query.Count(&count).Error; err != nil {
		slog.ErrorContext(ctx, "Failed to check sign-in history", slog.Any("error", err))
		return result
	}
	result.Notify = count == 0
	return result
}

var signInEvents = []Event{EventSignIn, EventOneTimeAccessTokenSignIn, EventRemoteSignIn}

const maxComparedBrowsers = 50

// isNewBrowser reports whether the user has signed in before, but never with this browser on this operating system
// It ignores versions, so a browser update is not a new browser, and it never flags an account's first sign-in
func (s *service) isNewBrowser(ctx context.Context, tx *gorm.DB, userID, userAgent string) bool {
	// Only the most recent browsers count, so a user who signed in with many User-Agents can't slow down later sign-ins that run in the login transaction
	var agents []string
	err := tx.WithContext(ctx).Model(&AuditLog{}).
		Where("user_id = ? AND event IN ?", userID, signInEvents).
		Group("user_agent").
		Order("MAX(created_at) DESC").
		Limit(maxComparedBrowsers).
		Pluck("user_agent", &agents).
		Error
	if err != nil {
		slog.ErrorContext(ctx, "Failed to check sign-in browsers", slog.Any("error", err))
		return false
	}
	if len(agents) == 0 {
		return false
	}

	family := browserFamily(userAgent)
	for _, agent := range agents {
		if browserFamily(agent) == family {
			return false
		}
	}
	return true
}

func browserFamily(userAgent string) string {
	ua := utils.ParseUserAgent(userAgent)
	return ua.Name + "|" + ua.OS
}

// maxHourlyUnconfirmedNotifications limits the sign-in notifications to an address the user entered without confirming it
const maxHourlyUnconfirmedNotifications = 5

// SendSignInNotification sends only after the caller has completed the login successfully
func (s *service) SendSignInNotification(ctx context.Context, result SignInResult) {
	if !result.Created || !result.Notify {
		return
	}
	entry := result.AuditLog
	ipAddress := ""
	if entry.IpAddress != nil {
		ipAddress = *entry.IpAddress
	}
	background.Go(func() {
		// This runs in background, so use a context without cancellation (or it would be stopped when the request ends)
		// We still want to have a context derived from the request's to carry over tracing info
		innerCtx := context.WithoutCancel(ctx)

		// This runs after the request has completed, so we resolve the current config rather than threading the request's snapshot into the goroutine
		dbConfig, innerErr := s.appConfigService.GetConfig(innerCtx)
		if innerErr != nil {
			slog.ErrorContext(innerCtx, "Failed to load app configuration to send notification email", slog.Any("error", innerErr))
			return
		}

		// Notifications are on by default, so an instance with emails turned off must not fail to send one on every sign-in
		if !dbConfig.SmtpEnabled.IsTrue() {
			return
		}

		// Note we don't use the transaction here because this is running in background
		var user model.User
		innerErr = s.db.
			WithContext(innerCtx).
			Where("id = ?", entry.UserID).
			First(&user).
			Error
		if innerErr != nil {
			slog.ErrorContext(innerCtx, "Failed to load user from database to send notification email", slog.Any("error", innerErr))
			return
		}

		if user.Email == nil {
			return
		}

		// An address the user entered without confirming it may be a stranger's, whom signing in again and again must not flood
		// Such an email leaves out the texts the sender can choose, which are the name and all of the User-Agent but the operating system
		fullName, device := user.FullName(), s.DeviceStringFromUserAgent(entry.UserAgent)
		if user.EmailUnconfirmed {
			fullName, device = "", utils.ParseUserAgent(entry.UserAgent).OS
			allowed, _, innerErr := s.unconfirmedLimiter.Allow(innerCtx, user.ID)
			if innerErr != nil {
				slog.ErrorContext(innerCtx, "Failed to check the limit of notification emails", slog.Any("error", innerErr))
				return
			}
			if !allowed {
				return
			}
		}

		innerErr = s.emailSender.SendNewLogin(
			innerCtx,
			dbConfig,
			fullName,
			*user.Email,
			user.Locale,
			ipAddress,
			entry.Country,
			entry.City,
			device,
			signInMethod(entry.Event),
			entry.CreatedAt.UTC(),
		)
		if innerErr != nil {
			slog.ErrorContext(innerCtx, "Failed to send notification email", slog.Any("error", innerErr), slog.String("address", *user.Email))
			return
		}
	})
}

// signInMethod returns the email message key that describes the successful login rather than the credential used to approve another device
func signInMethod(event Event) string {
	switch event { //nolint:exhaustive // Other audit events are not sign-ins
	case EventSignIn:
		return "sign_in_method_passkey"
	case EventOneTimeAccessTokenSignIn:
		return "sign_in_method_one_time_code"
	case EventRemoteSignIn:
		return "sign_in_method_another_device"
	default:
		return "unknown"
	}
}

// SignInResult defers notification delivery until the login has committed
type SignInResult struct {
	AuditLog          AuditLog
	Created           bool
	Notify            bool
	KnownBrowserToken string
}
