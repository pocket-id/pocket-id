package middleware

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/francis/builtin/ratelimit"
	"github.com/italypaleale/francis/host/local"
	"github.com/italypaleale/francis/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// startRateLimitServices registers one rate-limit actor per policy on an in-memory test actor host and returns the bound services keyed by policy name
func startRateLimitServices(t *testing.T, policies ...RateLimitPolicy) map[string]*ratelimit.RateLimitService {
	t.Helper()

	limiters := make(map[string]*ratelimit.RateLimit, len(policies))
	h := testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		for _, p := range policies {
			rl, err := ratelimit.New(p.Name, ratelimit.WithRate(p.Rate), ratelimit.WithPer(p.Per), ratelimit.WithBurst(p.Burst))
			require.NoError(t, err)
			limiters[p.Name] = rl

			err = h.RegisterBuiltInActor(rl)
			require.NoError(t, err)
		}
	})

	services := make(map[string]*ratelimit.RateLimitService, len(limiters))
	svc := h.Service()
	for name, rl := range limiters {
		services[name] = rl.Service(svc)
	}

	return services
}

// newRateLimitRouter builds a gin engine that runs the rate-limit middleware for the given policy on GET /test
// Trusted proxies are disabled so ClientIP resolves to the request's RemoteAddr, and the error handler turns the middleware's error into a 429 response
func newRateLimitRouter(t *testing.T, services map[string]*ratelimit.RateLimitService, policy string) *gin.Engine {
	t.Helper()

	r := gin.New()

	err := r.SetTrustedProxies(nil)
	require.NoError(t, err)

	r.Use(NewErrorHandlerMiddleware().Add())

	mw := NewRateLimitMiddleware(services)
	r.GET("/test", mw.Add(policy), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	return r
}

// doRateLimitRequest sends a GET /test request as the given client IP and returns the response recorder
func doRateLimitRequest(ctx context.Context, r *gin.Engine, ip string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/test", nil)
	req.RemoteAddr = net.JoinHostPort(ip, "12345")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestRateLimitMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// The middleware reads the global config, so restore it after the test
	originalEnvConfig := common.EnvConfig
	t.Cleanup(func() {
		common.EnvConfig = originalEnvConfig
	})

	common.EnvConfig.AppEnv = common.AppEnvProduction
	common.EnvConfig.DisableRateLimiting = false

	// A slow refill (one token per hour) with a burst of 2 means the first two calls for a key are admitted and the third is rejected, with no refill during the test
	const policy = "test-limit"
	services := startRateLimitServices(t, RateLimitPolicy{Name: policy, Rate: 1, Per: time.Hour, Burst: 2})

	t.Run("rejects requests over the limit and sets Retry-After", func(t *testing.T) {
		r := newRateLimitRouter(t, services, policy)
		const ip = "203.0.113.1"

		require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, ip).Code)
		require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, ip).Code)

		w := doRateLimitRequest(t.Context(), r, ip)
		require.Equal(t, http.StatusTooManyRequests, w.Code)
		assert.NotEmpty(t, w.Header().Get("Retry-After"), "a throttled response should advertise Retry-After")
	})

	t.Run("limits each client IP independently", func(t *testing.T) {
		r := newRateLimitRouter(t, services, policy)

		// Exhaust the budget for the first IP
		require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, "203.0.113.2").Code)
		require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, "203.0.113.2").Code)
		require.Equal(t, http.StatusTooManyRequests, doRateLimitRequest(t.Context(), r, "203.0.113.2").Code)

		// A different IP still has its full budget
		require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, "203.0.113.3").Code)
	})

	t.Run("limits IPv6 clients by their /64", func(t *testing.T) {
		r := newRateLimitRouter(t, services, policy)

		require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, "2001:db8:0:1::1").Code)
		require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, "2001:db8:0:1::2").Code)
		require.Equal(t, http.StatusTooManyRequests, doRateLimitRequest(t.Context(), r, "2001:db8:0:1:ffff:ffff:ffff:ffff").Code)

		require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, "2001:db8:0:2::1").Code)
	})

	t.Run("limits each user independently of their IP", func(t *testing.T) {
		r := gin.New()
		r.Use(NewErrorHandlerMiddleware().Add(), func(c *gin.Context) {
			authz.SetPrincipal(c, &authz.Principal{UserID: c.Query("user")})
		})
		r.GET("/test", NewRateLimitMiddleware(services).AddPerUser(policy), func(c *gin.Context) {
			c.Status(http.StatusOK)
		})
		request := func(user, ip string) int {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/test?user="+user, nil)
			req.RemoteAddr = net.JoinHostPort(ip, "12345")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			return w.Code
		}

		require.Equal(t, http.StatusOK, request("tim", "203.0.113.9"))
		require.Equal(t, http.StatusOK, request("tim", "203.0.113.10"))
		require.Equal(t, http.StatusTooManyRequests, request("tim", "203.0.113.11"))
		require.Equal(t, http.StatusOK, request("craig", "203.0.113.9"))

		// Requests without a user are limited by their IP
		require.Equal(t, http.StatusOK, request("", "203.0.113.12"))
		require.Equal(t, http.StatusOK, request("", "203.0.113.12"))
		require.Equal(t, http.StatusTooManyRequests, request("", "203.0.113.12"))
	})

	t.Run("turns away cancelled requests", func(t *testing.T) {
		r := newRateLimitRouter(t, services, policy)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		w := doRateLimitRequest(ctx, r, "203.0.113.8")
		require.NotEqual(t, "ok", w.Body.String())
	})

	t.Run("allows all requests when rate limiting is disabled", func(t *testing.T) {
		common.EnvConfig.DisableRateLimiting = true
		t.Cleanup(func() { common.EnvConfig.DisableRateLimiting = false })

		r := newRateLimitRouter(t, services, policy)
		for range 5 {
			require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, "203.0.113.4").Code)
		}
	})

	t.Run("skips rate limiting in the test environment", func(t *testing.T) {
		common.EnvConfig.AppEnv = common.AppEnvTest
		t.Cleanup(func() { common.EnvConfig.AppEnv = common.AppEnvProduction })

		r := newRateLimitRouter(t, services, policy)
		for range 5 {
			require.Equal(t, http.StatusOK, doRateLimitRequest(t.Context(), r, "203.0.113.5").Code)
		}
	})

	t.Run("fails with 500 when the policy is not registered", func(t *testing.T) {
		// An unknown policy has no bound service, which is a configuration error surfaced as a 500
		r := newRateLimitRouter(t, services, "does-not-exist")
		w := doRateLimitRequest(t.Context(), r, "203.0.113.6")
		require.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Contains(t, w.Body.String(), `"code":"internal_error"`)
		assert.NotContains(t, w.Body.String(), "rate limiter service is not configured")
	})
}

// canceledActorHost fails like a limiter on another replica does when the request is canceled
type canceledActorHost struct {
	actor.Host
}

func (canceledActorHost) Invoke(context.Context, string, string, string, any, ...actor.InvokeOption) (actor.Envelope, error) {
	return nil, protocol.NewError(protocol.ErrCodeCanceled, "canceled")
}

func TestRateLimitRefusesCanceledRequestsOfRemoteLimiters(t *testing.T) {
	limiter, err := ratelimit.New("test", ratelimit.WithRate(1), ratelimit.WithPer(time.Minute), ratelimit.WithBurst(1))
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	allowed, _ := admit(ctx, limiter.Service(actor.NewService(canceledActorHost{})), "test", "key")
	require.False(t, allowed)
}

func TestRateLimitKey(t *testing.T) {
	tests := map[string]string{
		"203.0.113.7":          "203.0.113.7",
		"::ffff:203.0.113.7":   "203.0.113.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::",
		"fe80::1%eth0":         "fe80::",
		"":                     "unknown",
		"203.0.113.7/1":        "unknown",
	}
	for in, want := range tests {
		assert.Equal(t, want, rateLimitKey(in), in)
	}
}
