//go:build e2etest

package e2etest

import (
	"fmt"

	"github.com/gin-gonic/gin"
	francishost "github.com/italypaleale/francis/host"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
	"github.com/pocket-id/pocket-id/backend/internal/session"
	"github.com/pocket-id/pocket-id/backend/internal/signingkey"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
)

type Dependencies struct {
	DB                *gorm.DB
	Actors            francishost.Host
	AppConfig         *appconfig.AppConfigService
	SigningKey        *signingkey.Key
	InternalTokenKeys *internaltoken.Keys
	Sessions          *session.Module
	LdapSyncer        LdapSyncer
	FileStorage       storage.FileStorage
}

// Module exposes the endpoints that only builds for the end-to-end tests contain
type Module struct {
	handler *handler
}

func New(deps Dependencies) (*Module, error) {
	service := &Service{
		db:                deps.DB,
		actors:            deps.Actors,
		appConfigService:  deps.AppConfig,
		signingKey:        deps.SigningKey,
		internalTokenKeys: deps.InternalTokenKeys,
		sessions:          deps.Sessions,
		ldapSyncer:        deps.LdapSyncer,
		fileStorage:       deps.FileStorage,
	}
	err := service.initExternalIdP()
	if err != nil {
		return nil, fmt.Errorf("failed to initialize external IdP: %w", err)
	}
	return &Module{handler: &handler{service: service}}, nil
}

// Middleware makes every replica answer with the keys of the last reset, whichever replica handled it
func (m *Module) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		err := m.handler.service.ReloadKeysAfterReset(c.Request.Context())
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		c.Next()
	}
}

// RegisterRoutes mounts the endpoints the Playwright suite uses to reset the instance and to mint tokens
func (m *Module) RegisterRoutes(r *authz.Router) {
	r.POST("/test/reset", authz.Public, httpserver.Handle(m.handler.resetAndSeedHandler))
	r.POST("/test/accesstoken", authz.Public, httpserver.Handle(m.handler.signAccessToken))
	r.POST("/test/refreshtoken", authz.Public, httpserver.Handle(m.handler.signRefreshToken))
	r.POST("/test/sessiontoken", authz.Public, httpserver.Handle(m.handler.signSessionToken))

	r.GET("/externalidp/jwks.json", authz.Public, httpserver.Handle(m.handler.externalIdPJWKS))
	r.POST("/externalidp/sign", authz.Public, httpserver.Handle(m.handler.externalIdPSignToken))
}
