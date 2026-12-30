package oidc

import (
	"context"
	"strings"

	"github.com/pocket-id/fosite/v2"
	fositeoauth2 "github.com/pocket-id/fosite/v2/handler/oauth2"
	"github.com/pocket-id/fosite/v2/handler/openid"
	"github.com/pocket-id/fosite/v2/handler/rfc8628"
	"github.com/pocket-id/fosite/v2/handler/rfc8693"
	"github.com/pocket-id/fosite/v2/token/jwt"
)

// strategyProvider hands every Fosite handler the token strategy it needs
type strategyProvider struct {
	opaque      fositeoauth2.CoreStrategy
	accessToken fositeoauth2.AccessTokenStrategy
	device      *deviceStrategy
	idToken     openid.OpenIDConnectTokenStrategy

	tokenExchangePolicy
	jwt.Signer
}

var (
	_ fositeoauth2.AuthorizeCodeStrategyProvider = (*strategyProvider)(nil)
	_ fositeoauth2.AccessTokenStrategyProvider   = (*strategyProvider)(nil)
	_ fositeoauth2.RefreshTokenStrategyProvider  = (*strategyProvider)(nil)
	_ openid.OpenIDConnectTokenStrategyProvider  = (*strategyProvider)(nil)
	_ rfc8628.DeviceRateLimitStrategyProvider    = (*strategyProvider)(nil)
	_ rfc8628.DeviceCodeStrategyProvider         = (*strategyProvider)(nil)
	_ rfc8628.UserCodeStrategyProvider           = (*strategyProvider)(nil)
	_ rfc8693.Policy                             = (*strategyProvider)(nil)
	_ jwt.Signer                                 = (*strategyProvider)(nil)
)

func (s *strategyProvider) AuthorizeCodeStrategy() fositeoauth2.AuthorizeCodeStrategy {
	return s.opaque
}

func (s *strategyProvider) AccessTokenStrategy() fositeoauth2.AccessTokenStrategy {
	return s.accessToken
}

func (s *strategyProvider) RefreshTokenStrategy() fositeoauth2.RefreshTokenStrategy {
	return legacyRefreshTokenStrategy{s.opaque}
}

// legacyRefreshTokenPrefix started refresh tokens before they took the pid prefix
const legacyRefreshTokenPrefix = "pocket_id_rt_" // #nosec G101 -- token prefix, not a credential

// legacyRefreshTokenStrategy keeps refresh tokens issued with the legacy prefix working until they are rotated or expire
type legacyRefreshTokenStrategy struct {
	fositeoauth2.RefreshTokenStrategy
}

func (s legacyRefreshTokenStrategy) ValidateRefreshToken(ctx context.Context, r fosite.Requester, token string) error {
	// Fosite also accepts a token without any prefix, so removing the legacy one is enough
	return s.RefreshTokenStrategy.ValidateRefreshToken(ctx, r, strings.TrimPrefix(token, legacyRefreshTokenPrefix))
}

func (s *strategyProvider) OpenIDConnectTokenStrategy() openid.OpenIDConnectTokenStrategy {
	return s.idToken
}

func (s *strategyProvider) DeviceRateLimitStrategy() rfc8628.DeviceRateLimitStrategy {
	return s.device
}

func (s *strategyProvider) DeviceCodeStrategy() rfc8628.DeviceCodeStrategy {
	return s.device
}

func (s *strategyProvider) UserCodeStrategy() rfc8628.UserCodeStrategy {
	return s.device
}
