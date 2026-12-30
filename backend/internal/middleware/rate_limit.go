package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/italypaleale/francis/builtin/ratelimit"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
)

// Rate-limit policy names
// Each constant names a limiter registered on the actor host and is the value passed to Add to select that limiter
const (
	RateLimitAPI                     = "api"
	RateLimitSignup                  = "signup"
	RateLimitUpdateOwnAccount        = "update-own-account"
	RateLimitWebauthnLogin           = "webauthn-login"
	RateLimitWebauthnReauthenticate  = "webauthn-reauthenticate"
	RateLimitOneTimeAccessToken      = "one-time-access-token"
	RateLimitOneTimeAccessEmail      = "one-time-access-email"
	RateLimitDeviceLoginCreate       = "device-login-create"
	RateLimitDeviceLoginExchange     = "device-login-exchange"
	RateLimitDeviceLoginVerification = "device-login-verification"
	RateLimitOIDCDeviceCode          = "oidc-device-code"
	RateLimitSendEmailVerification   = "send-email-verification"
	RateLimitVerifyEmail             = "verify-email"
	RateLimitInternal                = "internal"
	RateLimitAuthorizationRequest    = "authorization-request"
	RateLimitWebauthnLoginStart      = "webauthn-login-start"
	RateLimitWebauthnRegister        = "webauthn-register"
	RateLimitProfilePictureUpload    = "profile-picture-upload"
	RateLimitNewMetadataClient       = "new-metadata-client"
)

// RateLimitPolicy is the configuration for a single rate-limit actor
// Each policy maps to one Francis rate-limit actor type, and policies can be shared across routes
// Routes key their policy by client IP (by /64 for IPv6) with Add, or by user ID with AddPerUser when they require a signed-in user, so people behind the same IP don't share a budget
// The send-email-verification and update-own-account policies aren't applied to routes: the emailverification and users modules key them by user ID themselves
type RateLimitPolicy struct {
	// Name must be unique across policies and must not contain '/'
	Name string
	// Rate is the number of calls admitted per Per window
	Rate int
	// Per is the window the rate applies over
	Per time.Duration
	// Burst is the token bucket's capacity, i.e. how many calls may be admitted instantly before throttling kicks in
	Burst int
}

// RateLimitPolicies returns the configuration for every rate-limit policy
// The slice is built on each call so the policies are not retained at the package level, and the actor host registers one limiter per entry
func RateLimitPolicies() []RateLimitPolicy {
	return []RateLimitPolicy{
		{Name: RateLimitAPI, Rate: 100, Per: time.Second, Burst: 300},
		{Name: RateLimitSignup, Rate: 2, Per: time.Minute, Burst: 10},
		{Name: RateLimitUpdateOwnAccount, Rate: 2, Per: time.Minute, Burst: 10},
		{Name: RateLimitWebauthnLogin, Rate: 1, Per: 5 * time.Second, Burst: 10},
		{Name: RateLimitWebauthnReauthenticate, Rate: 1, Per: 10 * time.Second, Burst: 5},
		{Name: RateLimitOneTimeAccessToken, Rate: 1, Per: 10 * time.Second, Burst: 5},
		{Name: RateLimitOneTimeAccessEmail, Rate: 2, Per: 10 * time.Minute, Burst: 5},
		{Name: RateLimitDeviceLoginCreate, Rate: 1, Per: 10 * time.Second, Burst: 5},
		{Name: RateLimitDeviceLoginExchange, Rate: 1, Per: 2 * time.Second, Burst: 10},
		{Name: RateLimitDeviceLoginVerification, Rate: 1, Per: 10 * time.Second, Burst: 5},
		{Name: RateLimitOIDCDeviceCode, Rate: 1, Per: 10 * time.Second, Burst: 10},
		{Name: RateLimitSendEmailVerification, Rate: 2, Per: 10 * time.Minute, Burst: 3},
		{Name: RateLimitVerifyEmail, Rate: 1, Per: 10 * time.Second, Burst: 5},
		{Name: RateLimitInternal, Rate: 20, Per: time.Second, Burst: 20},
		{Name: RateLimitAuthorizationRequest, Rate: 10, Per: time.Second, Burst: 100},
		{Name: RateLimitWebauthnLoginStart, Rate: 1, Per: time.Second, Burst: 20},
		{Name: RateLimitWebauthnRegister, Rate: 1, Per: 5 * time.Second, Burst: 10},
		{Name: RateLimitProfilePictureUpload, Rate: 1, Per: time.Second, Burst: 10},
		{Name: RateLimitNewMetadataClient, Rate: 1, Per: time.Minute, Burst: 10},
	}
}

// RateLimitingEnabled reports whether rate limits apply, which they don't when disabled by config or in test environments
func RateLimitingEnabled() bool {
	return !common.EnvConfig.DisableRateLimiting && !common.EnvConfig.AppEnv.IsTest()
}

type RateLimitMiddleware struct {
	services map[string]*ratelimit.RateLimitService
}

func NewRateLimitMiddleware(services map[string]*ratelimit.RateLimitService) *RateLimitMiddleware {
	return &RateLimitMiddleware{
		services: services,
	}
}

// Add limits the requests of each client IP
func (m *RateLimitMiddleware) Add(policy string) gin.HandlerFunc {
	return m.limit(policy, func(c *gin.Context) string { return rateLimitKey(c.ClientIP()) })
}

// AddPerUser limits the requests of each signed-in user, wherever they come from
func (m *RateLimitMiddleware) AddPerUser(policy string) gin.HandlerFunc {
	return m.limit(policy, func(c *gin.Context) string {
		userID := authz.PrincipalFrom(c).UserID
		// The static API key and clients that act as themselves belong to no user
		if userID == "" {
			return rateLimitKey(c.ClientIP())
		}
		return userID
	})
}

func (m *RateLimitMiddleware) limit(policy string, key func(c *gin.Context) string) gin.HandlerFunc {
	if !RateLimitingEnabled() {
		return func(c *gin.Context) {
			c.Next()
		}
	}

	// A missing service means the policy was never registered on the actor host, which is a development-time error
	svc := m.services[policy]
	if svc == nil {
		return func(c *gin.Context) {
			_ = c.Error(apperror.Internal(fmt.Errorf("rate limiter service is not configured for policy %q", policy)))
			c.Abort()
		}
	}

	return func(c *gin.Context) {
		allowed, retryAfter := admit(c.Request.Context(), svc, policy, key(c))
		if !allowed {
			// Advertise when the caller may retry, mapping the limiter's delay onto a structured application error
			_ = c.Error(apperror.TooManyRequests().WithRetryAfter(retryAfter))
			c.Abort()
			return
		}

		c.Next()
	}
}

// AllowByIP returns a check for handlers that only limit some of their requests, which uses up the budget of the client IP each time it is called
func (m *RateLimitMiddleware) AllowByIP(policy string) func(c *gin.Context) bool {
	return func(c *gin.Context) bool {
		if !RateLimitingEnabled() {
			return true
		}
		allowed, _ := admit(c.Request.Context(), m.services[policy], policy, rateLimitKey(c.ClientIP()))
		return allowed
	}
}

// admit is a non-blocking token-bucket check, which consumes a slot and reports whether the call is admitted right now
func admit(ctx context.Context, svc *ratelimit.RateLimitService, policy, key string) (allowed bool, retryAfter time.Duration) {
	allowed, retryAfter, err := svc.Allow(ctx, key)
	// A client can cancel its request context by half-closing the connection, so a cancelled request is turned away instead of skipping the limit
	// The error doesn't tell, because a limiter on another replica reports the cancellation as an error of its own
	if err != nil && ctx.Err() != nil {
		return false, 0
	}
	if err != nil {
		// Fail open so a limiter error does not turn away otherwise-valid traffic
		slog.WarnContext(ctx, "Rate limiter unavailable, allowing request", slog.String("policy", policy), slog.Any("error", err))
		return true, 0
	}
	return allowed, retryAfter
}

// rateLimitKey keys IPv6 clients by their /64, since a single host usually controls a whole /64 and could otherwise get a fresh budget per address
func rateLimitKey(clientIP string) string {
	// Gin reports no address for a client on an IPv6 link-local one, and the limiter refuses an empty key
	// Clients without a usable address therefore share one budget instead of skipping the limit
	addr, err := netip.ParseAddr(clientIP)
	if err != nil {
		return "unknown"
	}

	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}

	// Limiter keys must not contain '/', so the prefix is represented by its first address
	return netip.PrefixFrom(addr, 64).Masked().Addr().String()
}
