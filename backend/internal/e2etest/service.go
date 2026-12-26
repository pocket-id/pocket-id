//go:build e2etest

package e2etest

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"
	"uuid"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/italypaleale/francis/actor"
	francishost "github.com/italypaleale/francis/host"
	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/pocket-id/fosite/v2"
	"github.com/pocket-id/fosite/v2/compose"
	fositejwt "github.com/pocket-id/fosite/v2/token/jwt"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/api"
	"github.com/pocket-id/pocket-id/backend/internal/apikey"
	"github.com/pocket-id/pocket-id/backend/internal/appassets"
	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/emailverification"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/oidc"
	"github.com/pocket-id/pocket-id/backend/internal/onetimeaccess"
	"github.com/pocket-id/pocket-id/backend/internal/session"
	"github.com/pocket-id/pocket-id/backend/internal/signingkey"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/usersignup"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
	"github.com/pocket-id/pocket-id/backend/internal/webauthn"
)

// LdapSyncer runs a full LDAP synchronization
type LdapSyncer interface {
	SyncAll(ctx context.Context, dbConfig *appconfig.AppConfigModel) error
}

type Service struct {
	db                *gorm.DB
	actors            francishost.Host
	signingKey        *signingkey.Key
	internalTokenKeys *internaltoken.Keys
	appConfigService  *appconfig.AppConfigService
	ldapSyncer        LdapSyncer
	fileStorage       storage.FileStorage
	externalIdPKey    jwk.Key

	// resetID is the reset this replica loaded its keys for, guarded by resetMu
	resetMu sync.Mutex
	resetID string
}

//nolint:gosec // G101 false positive: fixtures the E2E tests share, not credentials
const (
	e2eRefreshTokenUserID              = "f4b89dc2-62fb-46bf-9f5f-c34f4eafe93e"
	e2eRefreshTokenClientID            = "3654a746-35d4-4321-ac61-0bdcff2b4055"
	e2eRefreshTokenValidFixtureToken   = "ou87UDg249r1StBLYkMEqy9TXDbV5HmGuDpMcZDo"
	e2eRefreshTokenExpiredFixtureToken = "X4vqwtRyCUaq51UafHea4Fsg8Km6CAns6vp3tuX4"
	e2eEmailVerificationUserID         = "1cd19686-f9a6-43f4-a41f-14a0bf5b4036"
	e2eEmailVerificationUserEmail      = "craig.federighi@test.com"
	e2eEmailVerificationToken          = "2FZFSoupBdHyqIL65bWTsgCgHIhxlXup"
	e2eSessionIDPrefix                 = "e2e-session-"
	e2eSessionSecret                   = "Tq4mV8cY2nB6xR1wK9pL3sD7fG5hJ0zA"

	// authenticationMethodPhishingResistant is how a passkey sign-in is recorded
	authenticationMethodPhishingResistant = "phr"

	// testInstanceID is the instance ID every reset switches to, which the key that encrypts the seeded JWK is derived from
	testInstanceID = "test-instance-id"
	// resetMarkerKey is the kv row that names the last reset, so the replicas that didn't handle it notice it
	resetMarkerKey = "e2e_reset"
)

const (
	accessTokenDuration  = time.Duration(model.DefaultAccessTokenDurationMinutes) * time.Minute
	refreshTokenDuration = time.Duration(model.DefaultRefreshTokenDurationMinutes) * time.Minute
	e2eSessionDuration   = 24 * time.Hour
)

// Initializes the "external IdP"
// This creates a new "issuing authority" containing a public JWKS
// It also stores the private key internally that will be used to issue JWTs
func (s *Service) initExternalIdP() error {
	// Every replica derives the same key with the same ID, so a token one of them signs verifies against the JWKS another one serves
	scalar := sha256.Sum256([]byte("pocket-id-e2e-external-idp"))
	rawKey, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), scalar[:])
	if err != nil {
		return fmt.Errorf("failed to derive private key: %w", err)
	}

	s.externalIdPKey, err = jwkutils.ImportRawKey(rawKey, jwa.ES256().String(), "")
	if err != nil {
		return fmt.Errorf("failed to import private key: %w", err)
	}

	return s.externalIdPKey.Set(jwk.KeyIDKey, "e2e-external-idp")
}

// seededClientCredentials returns credentials holding a single client secret with the given value, which E2E tests use to authenticate as the client
func seededClientCredentials(secretID string, value string) model.ClientCredentials {
	return model.ClientCredentials{
		Secrets: seededClientSecrets(secretID, value),
	}
}

// seededClientSecrets returns a single never-expiring client secret with the given value
func seededClientSecrets(secretID string, value string) []model.ClientSecret {
	return []model.ClientSecret{
		{
			ID:        secretID,
			Algorithm: model.ClientSecretHashSHA256,
			Hash:      utils.CreateSha256Hash(value),
			Prefix:    value[:model.ClientSecretPrefixLength],
			CreatedAt: datatype.DateTime(time.Now()),
		},
	}
}

//nolint:gocognit
func (s *Service) SeedDatabase(baseURL string) error {
	// The tests listen for requests of Pocket ID on their own host, which a container reaches under another name
	testHost := cmp.Or(os.Getenv("E2E_TEST_HOST"), "host.docker.internal")

	err := s.db.Transaction(func(tx *gorm.DB) error {
		users := []model.User{
			{
				Base: model.Base{
					ID: "f4b89dc2-62fb-46bf-9f5f-c34f4eafe93e",
				},
				Username:      "tim",
				Email:         new("tim.cook@test.com"),
				EmailVerified: true,
				FirstName:     "Tim",
				LastName:      "Cook",
				DisplayName:   "Tim Cook",
				IsAdmin:       true,
			},
			{
				Base: model.Base{
					ID: "1cd19686-f9a6-43f4-a41f-14a0bf5b4036",
				},
				Username:      "craig",
				Email:         new("craig.federighi@test.com"),
				EmailVerified: false,
				FirstName:     "Craig",
				LastName:      "Federighi",
				DisplayName:   "Craig Federighi",
				IsAdmin:       false,
			},
			{
				Base: model.Base{
					ID: "d9256384-98ad-49a7-bc58-99ad0b4dc23c",
				},
				Username:    "eddy",
				Email:       new("eddy.cue@test.com"),
				FirstName:   "Eddy",
				LastName:    "Cue",
				DisplayName: "Eddy Cue",
				IsAdmin:     false,
			},
		}
		for _, user := range users {
			if err := tx.Create(&user).Error; err != nil {
				return err
			}
			if err := tx.Select("UserID").Create(&model.UserPreference{UserID: user.ID}).Error; err != nil {
				return err
			}
		}

		userGroups := []model.UserGroup{
			{
				Base: model.Base{
					ID: "c7ae7c01-28a3-4f3c-9572-1ee734ea8368",
				},
				Name:         "developers",
				FriendlyName: "Developers",
				Users:        []model.User{users[0], users[1]},
			},
			{
				Base: model.Base{
					ID: "adab18bf-f89d-4087-9ee1-70ff15b48211",
				},
				Name:         "designers",
				FriendlyName: "Designers",
				Users:        []model.User{users[0]},
			},
		}
		for _, group := range userGroups {
			if err := tx.Create(&group).Error; err != nil {
				return err
			}
		}

		// The built-in claim mapping policy and API are seeded at boot, so they have to be recreated after the database reset
		if err := claimmappingpolicy.Bootstrap(context.Background(), tx); err != nil {
			return err
		}
		if err := api.Bootstrap(context.Background(), tx, common.EnvConfig.AppURL); err != nil {
			return err
		}

		clients := []model.Client{
			{
				Base: model.Base{
					ID: "3654a746-35d4-4321-ac61-0bdcff2b4055",
				},
				Name:                 "Nextcloud",
				Notes:                "Nextcloud reads its OIDC settings from the user_oidc app",
				LaunchURL:            new("https://nextcloud.local"),
				Credentials:          seededClientCredentials("2f1b8f1a-1d3e-4f0c-9c1a-000000000001", "w2mUeZISmEvIDMEDvpY0PnxQIpj1m3zY"),
				CallbackURLs:         datatype.StringList{"http://nextcloud.localhost/auth/callback"},
				LogoutCallbackURLs:   datatype.StringList{"http://nextcloud.localhost/auth/logout/callback"},
				BackchannelLogoutURL: "http://" + testHost + ":18124/nextcloud",
				ImageType:            new("png"),
				CreatedByID:          new(users[0].ID),
			},
			{
				Base: model.Base{
					ID: "606c7782-f2b1-49e5-8ea9-26eb1b06d018",
				},
				Name:              "Immich",
				LaunchURL:         new("https://immich.local"),
				Credentials:       seededClientCredentials("2f1b8f1a-1d3e-4f0c-9c1a-000000000002", "PYjrE9u4v9GVqXKi52eur0eb2Ci4kc0x"),
				CallbackURLs:      datatype.StringList{"http://immich.localhost/auth/callback"},
				CreatedByID:       new(users[1].ID),
				IsGroupRestricted: true,
				AllowedUserGroups: []model.UserGroup{
					userGroups[1],
				},
			},
			{
				Base: model.Base{
					ID: "7c21a609-96b5-4011-9900-272b8d31a9d1",
				},
				Name:                 "Tailscale",
				Credentials:          seededClientCredentials("2f1b8f1a-1d3e-4f0c-9c1a-000000000003", "n4VfQeXlTzA6yKpWbR9uJcMdSx2qH0Lo"),
				CallbackURLs:         datatype.StringList{"http://tailscale.localhost/auth/callback"},
				LogoutCallbackURLs:   datatype.StringList{"http://tailscale.localhost/auth/logout/callback"},
				BackchannelLogoutURL: "http://" + testHost + ":18124/tailscale",
				IsGroupRestricted:    true,
				DeviceCodeDisabled:   true,
				CreatedByID:          new(users[0].ID),
				AllowedUserGroups: []model.UserGroup{
					userGroups[0],
				},
			},
			{
				Base: model.Base{
					ID: "c48232ff-ff65-45ed-ae96-7afa8a9b443b",
				},
				Name:              "Federated",
				CallbackURLs:      datatype.StringList{"http://federated.localhost/auth/callback"},
				CreatedByID:       new(users[1].ID),
				AllowedUserGroups: []model.UserGroup{},
				Credentials: model.ClientCredentials{
					Secrets: seededClientSecrets("2f1b8f1a-1d3e-4f0c-9c1a-000000000004", "PYjrE9u4v9GVqXKi52eur0eb2Ci4kc0x"),
					FederatedIdentities: []model.ClientFederatedIdentity{
						{
							Issuer:   "https://external-idp.local",
							Audience: "api://PocketID",
							Subject:  "c48232ff-ff65-45ed-ae96-7afa8a9b443b",
							JWKS:     baseURL + "/api/externalidp/jwks.json",
						},
					},
				},
			},
			{
				Base: model.Base{
					ID: "c46d2090-37a0-4f2b-8748-6aa53b0c1afa",
				},
				Name:              "SCIM Client",
				Credentials:       seededClientCredentials("2f1b8f1a-1d3e-4f0c-9c1a-000000000005", "nQbiuMRG7FpdK2EnDd5MBivWQeKFXohn"),
				CallbackURLs:      datatype.StringList{"http://scimclient.localhost/auth/callback"},
				CreatedByID:       new(users[0].ID),
				IsGroupRestricted: true,
				AllowedUserGroups: []model.UserGroup{
					userGroups[0],
					userGroups[1],
				},
			},
			{
				Base: model.Base{
					ID: "a1b2c3d4-e5f6-7890-abcd-ef0000000001",
				},
				Name:         "PAR Test Client",
				Credentials:  seededClientCredentials("2f1b8f1a-1d3e-4f0c-9c1a-000000000006", "w2mUeZISmEvIDMEDvpY0PnxQIpj1m3zY"),
				CallbackURLs: datatype.StringList{"http://par-client.localhost/auth/callback"},
				CreatedByID:  new(users[0].ID),
			},
			{
				Base: model.Base{
					ID: "e1f2a3b4-c5d6-7890-abcd-ef0000000002",
				},
				Name:         "Skip Consent Client",
				Credentials:  seededClientCredentials("2f1b8f1a-1d3e-4f0c-9c1a-000000000007", "w2mUeZISmEvIDMEDvpY0PnxQIpj1m3zY"),
				CallbackURLs: datatype.StringList{"http://skip-consent.localhost/auth/callback"},
				CreatedByID:  new(users[0].ID),
				// Trusted client that bypasses the consent screen by default
				SkipConsent: true,
			},
		}
		for _, client := range clients {
			if err := tx.Create(&client).Error; err != nil {
				return err
			}
		}

		farFuture := datatype.DateTime(time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC))
		oauth2Session := oidc.OAuth2Session{
			Base: model.Base{
				ID: "551ab785-c830-47d3-8a07-60c9f3bb4859",
			},
			Kind:        "access_token",
			Key:         utils.CreateSha256Hash("cross-database-test-session"),
			RequestID:   "cross-database-test-request",
			ClientID:    clients[0].ID,
			Active:      true,
			RequestData: `{"client_id":"3654a746-35d4-4321-ac61-0bdcff2b4055","session":{"subject":"f4b89dc2-62fb-46bf-9f5f-c34f4eafe93e","id_token_claims":{"jti":"cross-database-test-id-token-jti"}}}`,
			ExpiresAt:   &farFuture,
		}
		if err := tx.Create(&oauth2Session).Error; err != nil {
			return err
		}

		if err := tx.Table("oauth2_jtis").Create(map[string]any{
			"id":         "bd0c8bf2-66ec-487a-9dd5-7d9d78d73543",
			"created_at": datatype.DateTime(time.Now()),
			"jti":        "cross-database-test-jti",
			"expires_at": farFuture,
		}).Error; err != nil {
			return err
		}

		interactionSession := oidc.InteractionSession{
			Base: model.Base{
				ID: "aaf5dd23-cd1f-4748-a2aa-baa6af94d800",
			},
			Scopes:          datatype.StringList{"openid"},
			ClientID:        clients[0].ID,
			ConsentRequired: true,
			RequestedAt:     farFuture,
			Parameters: oidc.InteractionSessionParameters{
				"client_id": clients[0].ID,
			},
		}
		if err := tx.Create(&interactionSession).Error; err != nil {
			return err
		}

		reauthenticationToken := webauthn.ReauthenticationToken{
			Base: model.Base{
				ID: "71839ace-d978-4e6f-8fb1-b8648a21031b",
			},
			Token:     "cross-database-reauthentication-token",
			ExpiresAt: farFuture,
			UserID:    users[0].ID,
		}
		if err := tx.Create(&reauthenticationToken).Error; err != nil {
			return err
		}

		userAuthorizedClients := []model.UserAuthorizedClient{
			{
				Scope:      datatype.StringList{"openid", "profile", "email"},
				UserID:     users[0].ID,
				ClientID:   clients[0].ID,
				LastUsedAt: datatype.DateTime(time.Date(2025, 8, 1, 13, 0, 0, 0, time.UTC)),
			},
			{
				Scope:      datatype.StringList{"openid", "profile", "email"},
				UserID:     users[0].ID,
				ClientID:   clients[2].ID,
				LastUsedAt: datatype.DateTime(time.Date(2025, 8, 10, 14, 0, 0, 0, time.UTC)),
			},
			{
				Scope:      datatype.StringList{"openid", "profile", "email"},
				UserID:     users[1].ID,
				ClientID:   clients[3].ID,
				LastUsedAt: datatype.DateTime(time.Date(2025, 8, 12, 12, 0, 0, 0, time.UTC)),
			},
			{
				Scope:      datatype.StringList{"openid", "profile", "email"},
				UserID:     users[0].ID,
				ClientID:   clients[5].ID,
				LastUsedAt: datatype.DateTime(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)),
			},
		}
		for _, userAuthorizedClient := range userAuthorizedClients {
			if err := tx.Create(&userAuthorizedClient).Error; err != nil {
				return err
			}
		}

		ordersAPI := api.API{
			Base: model.Base{
				ID: "f6a8b3c1-2d4e-4a6b-8c9d-0e1f2a3b4c5d",
			},
			Name:     "Orders API",
			Audience: "https://api.orders.test",
		}
		if err := tx.Create(&ordersAPI).Error; err != nil {
			return err
		}

		apiPermissions := []api.Permission{
			{
				Base: model.Base{
					ID: "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
				},
				APIID:       ordersAPI.ID,
				Key:         "read:orders",
				Name:        "Read orders",
				Description: new("Read order data"),
				Icon:        "cart-large-2",
			},
			{
				Base: model.Base{
					ID: "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e",
				},
				APIID:       ordersAPI.ID,
				Key:         "write:orders",
				Name:        "Write orders",
				Description: new("Create and modify orders"),
				Icon:        "pen-new-square",
			},
		}
		for _, permission := range apiPermissions {
			if err := tx.Create(&permission).Error; err != nil {
				return err
			}
		}

		// Immich may reach the Orders API for both subject types, which is what the permission grants below build on
		allowedAPIs := []api.ClientAllowedAPI{
			{
				ClientID:    clients[1].ID,
				APIID:       ordersAPI.ID,
				SubjectType: oidc.SubjectTypeUser,
			},
			{
				ClientID:    clients[1].ID,
				APIID:       ordersAPI.ID,
				SubjectType: oidc.SubjectTypeClient,
			},
		}
		for _, allowed := range allowedAPIs {
			if err := tx.Create(&allowed).Error; err != nil {
				return err
			}
		}

		// Immich is allowed to request read:orders on behalf of users and to obtain write:orders for itself via the client credentials grant
		allowedAPIPermissions := []api.ClientAllowedAPIPermission{
			{
				ClientID:        clients[1].ID,
				APIPermissionID: apiPermissions[0].ID,
				SubjectType:     oidc.SubjectTypeUser,
			},
			{
				ClientID:        clients[1].ID,
				APIPermissionID: apiPermissions[1].ID,
				SubjectType:     oidc.SubjectTypeClient,
			},
		}
		for _, allowed := range allowedAPIPermissions {
			if err := tx.Create(&allowed).Error; err != nil {
				return err
			}
		}

		// To generate a new key pair, run the following command:
		// openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 | \
		// openssl pkcs8 -topk8 -nocrypt | tee >(openssl pkey -pubout)

		publicKeyPasskey1, _ := base64.StdEncoding.DecodeString("pQMmIAEhWCDBw6jkpXXr0pHrtAQetxiR5cTcILG/YGDCdKrhVhNDHCJYIIu12YrF6B7Frwl3AUqEpdrYEwj3Fo3XkGgvrBIJEUmGAQI=")
		publicKeyPasskey2, _ := base64.StdEncoding.DecodeString("pSJYIPmc+FlEB0neERqqscxKckGF8yq1AYrANiloshAUAouHAQIDJiABIVggj4qA0PrZzg8Co1C27nyUbzrp8Ewjr7eOlGI2LfrzmbI=")
		webauthnCredentials := []webauthn.WebauthnCredential{
			{
				Name:            "Passkey 1",
				CredentialID:    []byte("test-credential-tim"),
				PublicKey:       publicKeyPasskey1,
				AttestationType: "none",
				Transport:       webauthn.AuthenticatorTransportList{protocol.Internal},
				UserID:          users[0].ID,
			},
			{
				Name:            "Passkey 2",
				CredentialID:    []byte("test-credential-craig"),
				PublicKey:       publicKeyPasskey2,
				AttestationType: "none",
				Transport:       webauthn.AuthenticatorTransportList{protocol.Internal},
				UserID:          users[1].ID,
			},
		}
		for _, credential := range webauthnCredentials {
			if err := tx.Create(&credential).Error; err != nil {
				return err
			}
		}

		webauthnSession := webauthn.WebauthnSession{
			Challenge:        "challenge",
			ExpiresAt:        datatype.DateTime(time.Now().Add(1 * time.Hour)),
			UserVerification: "preferred",
			CredentialParams: webauthn.CredentialParameters{
				{Type: "public-key", Algorithm: -7},
				{Type: "public-key", Algorithm: -257},
			},
		}
		if err := tx.Create(&webauthnSession).Error; err != nil {
			return err
		}

		apiKeys := []apikey.ApiKey{
			{
				Base: model.Base{
					ID: "5f1fa856-c164-4295-961e-175a0d22d725",
				},
				Name:      "Test API Key",
				Key:       "6c34966f57ef2bb7857649aff0e7ab3ad67af93c846342ced3f5a07be8706c20",
				UserID:    users[0].ID,
				ExpiresAt: datatype.DateTime(time.Now().Add(30 * 24 * time.Hour)),
				Scopes:    apikey.AllScopes(),
			},
			{
				Base: model.Base{
					ID: "98900330-7a7b-48fe-881b-2cc6ad049976",
				},
				Name:      "Expired API Key",
				Key:       "141ff8ac9db640ba93630099de83d0ead8e7ac673e3a7d31b4fd7ff2252e6389",
				UserID:    users[0].ID,
				ExpiresAt: datatype.DateTime(time.Now().Add(-20 * 24 * time.Hour)),
				Scopes:    apikey.AllScopes(),
			},
		}
		for _, apiKey := range apiKeys {
			if err := tx.Create(&apiKey).Error; err != nil {
				return err
			}
		}

		keyValues := []model.KV{
			{
				Key: jwkutils.PrivateKeyDBKey,
				// {"alg":"RS256","d":"mvMDWSdPPvcum0c0iEHE2gbqtV2NKMmLwrl9E6K7g8lTV95SePLnW_bwyMPV7EGp7PQk3l17I5XRhFjze7GqTnFIOgKzMianPs7jv2ELtBMGK0xOPATgu1iGb70xZ6vcvuEfRyY3dJ0zr4jpUdVuXwKmx9rK4IdZn2dFCKfvSuspqIpz11RhF1ALrqDLkxGVv7ZwNh0_VhJZU9hcjG5l6xc7rQEKpPRkZp0IdjkGS8Z0FskoVaiRIWAbZuiVFB9WCW8k1czC4HQTPLpII01bUQx2ludbm0UlXRgVU9ptUUbU7GAImQqTOW8LfPGklEvcgzlIlR_oqw4P9yBxLi-yMQ","dp":"pvNCSnnhbo8Igw9psPR-DicxFnkXlu_ix4gpy6efTrxA-z1VDFDioJ814vKQNioYDzpyAP1gfMPhRkvG_q0hRZsJah3Sb9dfA-WkhSWY7lURQP4yIBTMU0PF_rEATuS7lRciYk1SOx5fqXZd3m_LP0vpBC4Ujlq6NAq6CIjCnms","dq":"TtUVGCCkPNgfOLmkYXu7dxxUCV5kB01-xAEK2OY0n0pG8vfDophH4_D_ZC7nvJ8J9uDhs_3JStexq1lIvaWtG99RNTChIEDzpdn6GH9yaVcb_eB4uJjrNm64FhF8PGCCwxA-xMCZMaARKwhMB2_IOMkxUbWboL3gnhJ2rDO_QO0","e":"AQAB","kid":"8uHDw3M6rf8","kty":"RSA","n":"yaeEL0VKoPBXIAaWXsUgmu05lAvEIIdJn0FX9lHh4JE5UY9B83C5sCNdhs9iSWzpeP11EVjWp8i3Yv2CF7c7u50BXnVBGtxpZpFC-585UXacoJ0chUmarL9GRFJcM1nPHBTFu68aRrn1rIKNHUkNaaxFo0NFGl_4EDDTO8HwawTjwkPoQlRzeByhlvGPVvwgB3Fn93B8QJ_cZhXKxJvjjrC_8Pk76heC_ntEMru71Ix77BoC3j2TuyiN7m9RNBW8BU5q6lKoIdvIeZfTFLzi37iufyfvMrJTixp9zhNB1NxlLCeOZl2MXegtiGqd2H3cbAyqoOiv9ihUWTfXj7SxJw","p":"_Yylc9e07CKdqNRD2EosMC2mrhrEa9j5oY_l00Qyy4-jmCA59Q9viyqvveRo0U7cRvFA5BWgWN6GGLh1DG3X-QBqVr0dnk3uzbobb55RYUXyPLuBZI2q6w2oasbiDwPdY7KpkVv_H-bpITQlyDvO8hhucA6rUV7F6KTQVz8M3Ms","q":"y5p3hch-7jJ21TkAhp_Vk1fLCAuD4tbErwQs2of9ja8sB4iJOs5Wn6HD3P7Mc8Plye7qaLHvzc8I5g0tPKWvC0DPd_FLPXiWwMVAzee3NUX_oGeJNOQp11y1w_KqdO9qZqHSEPZ3NcFL_SZMFgggxhM1uzRiPzsVN0lnD_6prZU","qi":"2Grt6uXHm61ji3xSdkBWNtUnj19vS1-7rFJp5SoYztVQVThf_W52BAiXKBdYZDRVoItC_VS2NvAOjeJjhYO_xQ_q3hK7MdtuXfEPpLnyXKkmWo3lrJ26wbeF6l05LexCkI7ShsOuSt-dsyaTJTszuKDIA6YOfWvfo3aVZmlWRaI","use":"sig"}
				Value: new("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"),
			},
			{
				Key: jwkutils.PrivateKeysDBKey,
				// The keys of the other algorithms, so a reset does not generate new ones: PS256 PwTJyrowZvU, ES256 qwnyJtHwejw, ES384 ZZYM1APSHxM, ML-DSA-65 cOSb2Ezi6dQ, ML-DSA-87 m99lUHfKE-E
				Value: new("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"),
			},
			{
				Key: jwkutils.SessionKeyDBKey,
				// {"alg":"HS256","k":"5un_Rh6BPDVwGwRWPC_-w-HvT4BuUq5vYE4a2z4IL1k","kid":"YC7IX6YEFJc","kty":"oct","use":"sig"}
				Value: new("6puTIBpn0u2Y8FJQ9C4gxuzORTgMmac9Tz9B2epw212hlaepET06ca/CPnwdirCNNg/tLG1wXd2MNSEMgZAnl1cPkF9hPabrRW+SUYpFDLu4yE9w5uc6ns//9pphedK5vS190oXcE7FaWBoso789JuQ0yoicNEnjAAjBWExnp0dXXufmXzUZSnKQ"),
			},
		}

		for _, kv := range keyValues {
			if err := tx.Create(&kv).Error; err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return err
	}

	// Actor-backed token fixtures are seeded separately from the database transaction to avoid invoking actors while SQLite holds a transaction
	err = s.seedOneTimeAccessTokens(context.Background())
	if err != nil {
		return fmt.Errorf("failed to seed one-time access tokens: %w", err)
	}

	err = s.seedSignupTokens(context.Background())
	if err != nil {
		return fmt.Errorf("failed to seed signup tokens: %w", err)
	}

	err = s.seedEmailVerificationToken(context.Background())
	if err != nil {
		return fmt.Errorf("failed to seed email verification token: %w", err)
	}

	_, err = s.SeedSession(context.Background(), "tim")
	if err != nil {
		return fmt.Errorf("failed to seed session: %w", err)
	}

	return nil
}

// SeedSession creates or restores the browser session a user has in the E2E tests, which is in sudo mode, and returns its token
// Tim's session is shared by the tests, so every reset restores it in case a test signed out
func (s *Service) SeedSession(ctx context.Context, username string) (string, error) {
	var user model.User
	err := s.db.WithContext(ctx).Where("username = ?", username).First(&user).Error
	if err != nil {
		return "", err
	}

	now := time.Now()
	sessionID := e2eSessionIDPrefix + username
	_, err = s.actors.Service().Invoke(ctx, session.ActorType, user.ID, session.MethodCreate, session.Session{
		ID:                   sessionID,
		TokenHash:            utils.CreateSha256Hash(e2eSessionSecret),
		AuthenticationMethod: authenticationMethodPhishingResistant,
		CreatedAt:            now,
		LastActiveAt:         now,
		ExpiresAt:            now.Add(e2eSessionDuration),
		SudoStartedAt:        now,
		SudoUsedAt:           now,
	})
	return user.ID + "." + sessionID + "." + e2eSessionSecret, err
}

// seedEmailVerificationToken replaces the outstanding verification state so every E2E reset starts from the same valid token
func (s *Service) seedEmailVerificationToken(ctx context.Context) error {
	state := emailverification.State{
		TokenHash: utils.CreateSha256Hash(e2eEmailVerificationToken),
		Email:     e2eEmailVerificationUserEmail,
		ExpiresAt: time.Now().Add(24 * time.Hour).Round(time.Second),
	}

	_, err := s.actors.Service().Invoke(ctx, emailverification.ActorType, e2eEmailVerificationUserID, emailverification.MethodIssue, state)
	return err
}

// seedSignupTokens seeds the signup tokens used by E2E tests into the signup token singleton actor.
// The already-expired fixture token is intentionally not seeded, since the actor would purge it right away via its cleanup alarm.
func (s *Service) seedSignupTokens(ctx context.Context) error {
	now := time.Now().Round(time.Second)
	tokens := map[string]usersignup.SignupTokenState{
		"VALID1234567890A": {
			ID:           "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
			ExpiresAt:    now.Add(24 * time.Hour),
			UsageLimit:   1,
			UsageCount:   0,
			UserGroupIDs: []string{"c7ae7c01-28a3-4f3c-9572-1ee734ea8368"},
			CreatedAt:    now,
		},
		"PARTIAL567890ABC": {
			ID:         "dc3c9c96-714e-48eb-926e-2d7c7858e6cf",
			ExpiresAt:  now.Add(7 * 24 * time.Hour),
			UsageLimit: 5,
			UsageCount: 2,
			CreatedAt:  now,
		},
		"FULLYUSED567890C": {
			ID:         "f1b1678b-7720-4d8b-8f91-1dbff1e2d02b",
			ExpiresAt:  now.Add(24 * time.Hour),
			UsageLimit: 1,
			UsageCount: 1, // Usage limit reached
			CreatedAt:  now,
		},
	}

	// The actor state store isn't wiped by ResetDatabase, so remove any signup token left over from a previous test first
	err := s.deleteAllSignupTokens(ctx)
	if err != nil {
		return err
	}

	// Each signup token is its own actor, whose actor ID is the token's hash
	for token, state := range tokens {
		state.Prefix = token[:4]
		_, err = s.actors.Service().Invoke(ctx, usersignup.SignupTokenActorType, utils.CreateSha256Hash(token), usersignup.SignupTokenMethodCreate, state)
		if err != nil {
			return fmt.Errorf("failed to seed signup token %q: %w", token, err)
		}
	}

	return nil
}

// deleteAllSignupTokens removes every signup token currently stored in the actor state store
func (s *Service) deleteAllSignupTokens(ctx context.Context) error {
	var after string
	for {
		res, err := s.actors.Service().ListStates(ctx, usersignup.SignupTokenActorType, &actor.ListStatesOpts{After: after})
		if err != nil {
			return fmt.Errorf("failed to list signup tokens: %w", err)
		}

		for _, st := range res.States {
			_, err = s.actors.Service().Invoke(ctx, usersignup.SignupTokenActorType, st.ActorID, usersignup.SignupTokenMethodDelete, nil)
			if err != nil {
				return fmt.Errorf("failed to delete signup token %q: %w", st.ActorID, err)
			}
		}

		// An empty cursor means we've just read the last page
		after = res.AfterID()
		if after == "" {
			return nil
		}
	}
}

// seedOneTimeAccessTokens seeds the one-time access tokens used by E2E tests into the actor state store.
// Expired tokens are intentionally not seeded: with actor-backed storage an expired token is simply one that has no state, which the exchange flow already reports as invalid/expired.
func (s *Service) seedOneTimeAccessTokens(ctx context.Context) error {
	tokens := []struct {
		token string
		ttl   time.Duration
	}{
		{token: "HPe6k6u1DRRV", ttl: time.Hour}, //nolint:gosec // G101 false positive: a fixture the E2E tests share, not a credential
		{token: "0ne-t1me-t0ken", ttl: time.Hour},
	}

	for _, t := range tokens {
		state := onetimeaccess.TokenState{
			UserID:    e2eRefreshTokenUserID,
			ExpiresAt: time.Now().Add(t.ttl).Round(time.Second),
		}
		// Seed through the actor's "restore" method, which sets the state, rather than writing the state directly
		// If an actor for this token is still active from a previous test, for example one whose token was already consumed, invoking it refreshes its in-memory cache too, whereas a direct state write would leave that cache stale
		_, err := s.actors.Service().Invoke(ctx, onetimeaccess.TokenActorType, utils.CreateSha256Hash(t.token), onetimeaccess.TokenMethodRestore, state)
		if err != nil {
			return fmt.Errorf("failed to seed one-time access token %q: %w", t.token, err)
		}
	}

	return nil
}

func (s *Service) ResetDatabase() error {
	return s.db.Transaction(func(tx *gorm.DB) (err error) {
		var tables []string

		// The "francis_" tables belong to the actor host and must be preserved: wiping them out from under the running host breaks it
		switch common.EnvConfig.DbProvider {
		case common.DbProviderSqlite:
			// Query to get all tables for SQLite
			err = tx.
				Raw(`SELECT name
					FROM sqlite_master
					WHERE type='table'
						AND name NOT LIKE 'sqlite_%'
						AND name NOT LIKE 'francis_%'
						AND name NOT LIKE 'goose_%'`).
				Scan(&tables).
				Error
			if err != nil {
				return fmt.Errorf("error loading table list: %w", err)
			}
		case common.DbProviderPostgres:
			// Query to get all tables for PostgreSQL
			err = tx.
				Raw(`SELECT tablename
					FROM pg_tables
					WHERE schemaname = 'public'
						AND tablename NOT LIKE 'francis_%'
						AND tablename NOT LIKE 'goose_%'`).
				Scan(&tables).
				Error
			if err != nil {
				return fmt.Errorf("error loading table list: %w", err)
			}
		default:
			return fmt.Errorf("unsupported database provider: %s", common.EnvConfig.DbProvider)
		}

		// Delete all rows from all tables, except the cursor of the audit log stream, without which its shipper stops until the next restart
		// The cursor stays valid, because the sequence that orders the audit log keeps growing across the reset
		for _, table := range tables {
			if table == "kv" {
				err = tx.Exec("DELETE FROM kv WHERE key <> ?", auditlogs.StreamCursorKey).Error
			} else {
				err = tx.Exec("DELETE FROM " + table).Error
			}
			if err != nil {
				return fmt.Errorf("error deleting from table '%s': %w", table, err)
			}
		}

		return nil
	})
}

func (s *Service) ResetApplicationAssets(ctx context.Context) error {
	err := s.fileStorage.DeleteAll(ctx, "/")
	if err != nil {
		slog.ErrorContext(ctx, "Error removing uploads", slog.Any("error", err))
		return err
	}

	// The database reset removed the asset rows too, so this records the bundled images again
	return appassets.Init(ctx, s.db, s.fileStorage)
}

func (s *Service) ResetAppConfig(ctx context.Context) error {
	// Reset all application configuration values through the singleton actor
	_, err := s.appConfigService.UpdateAppConfig(ctx, dto.Replace(appconfig.AppConfigUpdateDto{}), authz.Principal{Scopes: authz.NewScopeSet(authz.AdminAccessWrite)})
	if err != nil {
		return err
	}

	// Manually set the instance ID used to derive the JWK encryption key, so the seeded JWK can be decrypted
	// Persist the fixed test value so it survives an export/import round-trip
	err = s.db.WithContext(ctx).
		Exec(
			`INSERT INTO kv (key, value) VALUES ('instance_id', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
			testInstanceID,
		).
		Error
	if err != nil {
		return err
	}

	// The keys are encrypted with a key derived from the instance ID, so they're reloaded for the new one
	s.resetMu.Lock()
	defer s.resetMu.Unlock()
	err = s.reloadKeys(ctx)
	if err != nil {
		return err
	}

	// Name this reset once its keys are stored, which is when the other replicas can load them
	s.resetID = uuid.NewV4().String()
	return s.db.WithContext(ctx).Create(&model.KV{Key: resetMarkerKey, Value: &s.resetID}).Error
}

func (s *Service) reloadKeys(ctx context.Context) error {
	err := s.signingKey.Reload(ctx, testInstanceID)
	if err != nil {
		return err
	}
	return s.internalTokenKeys.Reload(ctx, testInstanceID)
}

// ReloadKeysAfterReset loads the keys of the last reset if another replica handled it, since each replica keeps its keys in memory
func (s *Service) ReloadKeysAfterReset(ctx context.Context) error {
	// No row means that no reset finished yet, or that one is replacing the data right now
	var row model.KV
	err := s.db.WithContext(ctx).Where("key = ?", resetMarkerKey).Limit(1).Find(&row).Error
	if err != nil || row.Value == nil {
		return err
	}

	s.resetMu.Lock()
	defer s.resetMu.Unlock()
	if *row.Value == s.resetID {
		return nil
	}
	err = s.reloadKeys(ctx)
	if err != nil {
		return err
	}
	s.resetID = *row.Value
	return nil
}

// SyncLdap triggers an LDAP synchronization
func (s *Service) SyncLdap(ctx context.Context) error {
	dbConfig, err := s.appConfigService.GetConfig(ctx)
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}
	return s.ldapSyncer.SyncAll(ctx, dbConfig)
}

// SetLdapTestConfig updates the LDAP configuration used by the end-to-end test server
func (s *Service) SetLdapTestConfig(ctx context.Context) error {
	err := s.appConfigService.UpdateAppConfigValues(ctx,
		"ldapUrl", "ldap://lldap:3890",
		"ldapBindDn", "uid=admin,ou=people,dc=pocket-id,dc=org",
		"ldapBindPassword", "admin_password",
		"ldapBase", "dc=pocket-id,dc=org",
		"ldapUserSearchFilter", "(objectClass=person)",
		"ldapUserGroupSearchFilter", "(objectClass=groupOfNames)",
		"ldapSkipCertVerify", "true",
		"ldapAttributeUserUniqueIdentifier", "uuid",
		"ldapAttributeUserUsername", "uid",
		"ldapAttributeUserEmail", "mail",
		"ldapAttributeUserFirstName", "givenName",
		"ldapAttributeUserLastName", "sn",
		"ldapAttributeGroupUniqueIdentifier", "uuid",
		"ldapAttributeGroupName", "uid",
		"ldapAttributeGroupMember", "member",
		"ldapAdminGroupName", "admin_group",
		"ldapSoftDeleteUsers", "true",
		"ldapEnabled", "true",
	)
	if err != nil {
		return fmt.Errorf("failed to set LDAP test config: %w", err)
	}

	return nil
}

func (s *Service) SignRefreshToken(ctx context.Context, userID, clientID, fixtureRefreshToken string) (string, error) {
	globalSecret, err := oidc.DeriveGlobalSecret(common.EnvConfig.EncryptionKey)
	if err != nil {
		return "", err
	}
	strategy := compose.NewOAuth2HMACStrategy(&fosite.Config{
		GlobalSecret:         globalSecret,
		RefreshTokenLifespan: refreshTokenDuration,
	})

	token, signature, err := strategy.GenerateRefreshToken(ctx, nil)
	if err != nil {
		return "", err
	}

	// The e2e API always returns a newly generated fosite token
	// The legacy fixture token only selects whether to seed the matching stored session as valid or expired
	session, ok := seededRefreshTokenSession(userID, clientID, fixtureRefreshToken)
	if !ok {
		return token, nil
	}
	session.Signature = signature

	if err := s.seedFositeTokenSession(ctx, session); err != nil {
		return "", err
	}

	return token, nil
}

func seededRefreshTokenSession(userID string, clientID string, fixtureRefreshToken string) (fositeTokenSession, bool) {
	expired, ok := seededRefreshTokenFixture(userID, clientID, fixtureRefreshToken)
	if !ok {
		return fositeTokenSession{}, false
	}

	expiresAt := time.Now().UTC().Add(24 * time.Hour)
	if expired {
		expiresAt = time.Now().UTC().Add(-24 * time.Hour)
	}

	return fositeTokenSession{
		Kind:                 "refresh_token",
		RequestID:            "e2e-refresh-" + utils.CreateSha256Hash(fixtureRefreshToken),
		UserID:               userID,
		ClientID:             clientID,
		AuthenticationMethod: authenticationMethodPhishingResistant,
		Scopes:               []string{"openid", "profile", "email"},
		TokenType:            fosite.RefreshToken,
		ExpiresAt:            expiresAt,
	}, true
}

func seededRefreshTokenFixture(userID string, clientID string, fixtureRefreshToken string) (expired bool, ok bool) {
	if userID != e2eRefreshTokenUserID || clientID != e2eRefreshTokenClientID {
		return false, false
	}

	switch fixtureRefreshToken {
	case e2eRefreshTokenValidFixtureToken:
		return false, true
	case e2eRefreshTokenExpiredFixtureToken:
		return true, true
	default:
		return false, false
	}
}

func (s *Service) SignAccessToken(ctx context.Context, userID, clientID string, expired bool) (string, error) {
	fositeConfig := &fosite.Config{
		AccessTokenLifespan: accessTokenDuration,
		AccessTokenIssuer:   common.EnvConfig.AppURL,
	}
	keyGetter := func(context.Context) (interface{}, error) {
		return s.signingKey.SigningKeys(), nil
	}
	strategy := oidc.NewAccessTokenStrategy(compose.NewOAuth2RFC9068JWTStrategy(keyGetter, fositeConfig), common.EnvConfig.AppURL, s.db)

	expiresAt := time.Now().UTC().Add(accessTokenDuration)
	if expired {
		expiresAt = time.Now().UTC().Add(-time.Minute)
	}

	session := fositeTokenSession{
		Kind:                 "access_token",
		RequestID:            "e2e-access-" + uuid.NewV4().String(),
		UserID:               userID,
		ClientID:             clientID,
		AuthenticationMethod: authenticationMethodPhishingResistant,
		Scopes:               []string{"openid", "profile", "email"},
		TokenType:            fosite.AccessToken,
		ExpiresAt:            expiresAt,
	}

	request := s.newFositeTokenRequest(session)
	token, signature, err := strategy.GenerateAccessToken(ctx, request)
	if err != nil {
		return "", err
	}

	session.Signature = signature
	err = s.seedFositeTokenSession(ctx, session)
	if err != nil {
		return "", err
	}

	return token, nil
}

type fositeTokenSession struct {
	Kind                 string
	Signature            string
	RequestID            string
	UserID               string
	ClientID             string
	AuthenticationMethod string
	Scopes               []string
	TokenType            fosite.TokenType
	ExpiresAt            time.Time
}

func (s *Service) seedFositeTokenSession(ctx context.Context, session fositeTokenSession) error {
	request := s.newFositeTokenRequest(session)

	store := oidc.
		NewStore(s.db, nil).
		WithIssuer(common.EnvConfig.AppURL)
	switch session.Kind {
	case "access_token":
		return store.CreateAccessTokenSession(ctx, session.Signature, request)
	case "refresh_token":
		return store.CreateRefreshTokenSession(ctx, session.Signature, "", request)
	default:
		return fmt.Errorf("unsupported token session kind %q", session.Kind)
	}
}

func (s *Service) newFositeTokenRequest(session fositeTokenSession) *fosite.Request {
	requestedAt := time.Now().UTC()

	oidcSession := &oidc.Session{
		Subject: session.UserID,
		Claims: &fositejwt.IDTokenClaims{
			RequestedAt:                     requestedAt,
			AuthTime:                        requestedAt,
			Subject:                         session.UserID,
			Issuer:                          common.EnvConfig.AppURL,
			AuthenticationMethodsReferences: []string{session.AuthenticationMethod},
		},
	}
	oidcSession.SetExpiresAt(session.TokenType, session.ExpiresAt)

	request := fosite.NewRequest()
	request.ID = session.RequestID
	request.RequestedAt = requestedAt
	request.Client = oidc.Client{Client: model.Client{Base: model.Base{ID: session.ClientID}}}
	request.RequestedScope = session.Scopes
	request.GrantedScope = session.Scopes
	request.RequestedAudience = fosite.Arguments{session.ClientID}
	request.GrantedAudience = fosite.Arguments{session.ClientID}
	request.Session = oidcSession

	return request
}

// GetExternalIdPJWKS returns the JWKS for the "external IdP"
func (s *Service) GetExternalIdPJWKS() (jwk.Set, error) {
	pubKey, err := s.externalIdPKey.PublicKey()
	if err != nil {
		return nil, fmt.Errorf("failed to get public key: %w", err)
	}

	set := jwk.NewSet()
	err = set.AddKey(pubKey)
	if err != nil {
		return nil, fmt.Errorf("failed to add public key to set: %w", err)
	}

	return set, nil
}

func (s *Service) SignExternalIdPToken(iss, sub, aud string) (string, error) {
	now := time.Now()
	token, err := jwt.NewBuilder().
		Subject(sub).
		Expiration(now.Add(time.Hour)).
		IssuedAt(now).
		JwtID(uuid.NewV4().String()).
		Issuer(iss).
		Audience([]string{aud}).
		Build()
	if err != nil {
		return "", fmt.Errorf("failed to build token: %w", err)
	}

	alg, _ := s.externalIdPKey.Algorithm()
	signed, err := jwt.Sign(token, jwt.WithKey(alg, s.externalIdPKey))
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return string(signed), nil
}
