package oidc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/outbound"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestCIMDClientLimitsResponseHeaders(t *testing.T) {
	// Exercise both transport paths so hostname exceptions cannot bypass the header limit
	for _, allowlist := range []string{"loopback", "localhost"} {
		t.Run(allowlist, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				size := 1024
				if r.URL.Path == "/oversized" {
					size = 40 * 1024
				}
				w.Header().Set("X-Padding", strings.Repeat("a", size))
				w.WriteHeader(http.StatusOK)
			}))
			t.Cleanup(server.Close)

			// Use the production outbound transport and CIMD client construction
			clients, err := outbound.New(&common.EnvConfigSchema{OutboundAllowedHostsClientMetadata: allowlist})
			require.NoError(t, err)
			resolver := newCIMDClientResolver(&Store{}, cimdResolverConfig{transport: clients.Transport(outbound.PurposeClientMetadata)})
			provider, ok := resolver.resolver.Fetcher.(fosite.CIMDSecureHTTPClientProvider)
			require.True(t, ok)
			client := provider.CIMDHTTPClient()
			serverURL := server.URL
			if allowlist == "localhost" {
				serverURL = strings.Replace(serverURL, "127.0.0.1", "localhost", 1)
			}

			// Normal headers must still succeed while oversized headers fail before the body is read
			for _, path := range []string{"/normal", "/oversized"} {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, serverURL+path, nil)
				require.NoError(t, err)
				res, err := client.Do(req)
				if res != nil {
					_ = res.Body.Close()
				}
				if path == "/oversized" {
					require.ErrorContains(t, err, "response headers exceeded")
				} else {
					require.NoError(t, err)
				}
			}
		})
	}
}

// A client ID the outbound policy blocks will never become reachable, so it must not be answered as a temporary failure that invites a retry
func TestCIMDClientBlockedDestinationIsNotTemporary(t *testing.T) {
	clients, err := outbound.New(&common.EnvConfigSchema{})
	require.NoError(t, err)
	store := NewStore(testutils.NewDatabaseForTest(t), nil)
	resolver := newCIMDClientResolver(store, cimdResolverConfig{
		getURLAllowlist: func() []string { return []string{"*"} },
		transport:       clients.Transport(outbound.PurposeClientMetadata),
	})

	_, err = resolver.ResolveClient(t.Context(), "https://10.0.0.1/oauth/client", store.GetClient)
	require.ErrorIs(t, err, fosite.ErrCIMDFetchRefused)
	require.NotErrorIs(t, err, fosite.ErrCIMDTemporarilyUnavailable)
}

func TestBuildClientFromMetadata(t *testing.T) {
	const id = "https://app.example.com/oauth/client"

	t.Run("public client maps to PKCE", func(t *testing.T) {
		doc := &fosite.ClientMetadataDocument{
			ClientID:                id,
			ClientName:              "Example App",
			RedirectURIs:            []string{"https://app.example.com/callback"},
			PostLogoutRedirectURIs:  []string{"https://app.example.com/logout"},
			TokenEndpointAuthMethod: "none",
		}
		c, err := buildClientFromMetadata(doc, id)
		require.NoError(t, err)
		assert.Equal(t, id, c.ID)
		assert.Equal(t, "Example App", c.Name)
		assert.True(t, c.IsPublic)
		assert.True(t, c.PkceEnabled)
		assert.True(t, c.IsMetadataDocument())
		assert.Equal(t, []string{"https://app.example.com/callback"}, []string(c.CallbackURLs))
		assert.Equal(t, []string{"https://app.example.com/logout"}, []string(c.LogoutCallbackURLs))
		assert.Equal(t, []string{"authorization_code"}, []string(c.MetadataGrantTypes))
		assert.Empty(t, c.Credentials.FederatedIdentities)
		assert.Equal(t, model.DefaultAccessTokenDurationMinutes, c.AccessTokenDurationMinutes)
		assert.Equal(t, model.DefaultRefreshTokenDurationMinutes, c.RefreshTokenDurationMinutes)
	})

	t.Run("unsupported grant types are dropped", func(t *testing.T) {
		doc := &fosite.ClientMetadataDocument{
			ClientID:                id,
			RedirectURIs:            []string{"https://app.example.com/callback"},
			TokenEndpointAuthMethod: "none",
			GrantTypes:              []string{"authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:jwt-bearer"},
		}
		c, err := buildClientFromMetadata(doc, id)
		require.NoError(t, err)
		assert.Equal(t, []string{"authorization_code", "refresh_token"}, []string(c.MetadataGrantTypes))
	})

	t.Run("documents without a supported initiating grant are rejected", func(t *testing.T) {
		doc := &fosite.ClientMetadataDocument{
			ClientID:                id,
			RedirectURIs:            []string{"https://app.example.com/callback"},
			TokenEndpointAuthMethod: "none",
			GrantTypes:              []string{"refresh_token", "urn:ietf:params:oauth:grant-type:jwt-bearer"},
		}
		_, err := buildClientFromMetadata(doc, id)
		require.ErrorIs(t, err, errInitiatingGrantRequired)
	})

	t.Run("name falls back to the client ID host", func(t *testing.T) {
		c, err := buildClientFromMetadata(&fosite.ClientMetadataDocument{ClientID: id, TokenEndpointAuthMethod: "none"}, id)
		require.NoError(t, err)
		assert.Equal(t, "app.example.com", c.Name)
	})
}

func TestCIMDPolicyValidate(t *testing.T) {
	policy := cimdPolicy{}

	for _, test := range []struct {
		name          string
		grantTypes    []string
		responseTypes []string
		wantError     string
	}{
		{name: "defaults are supported"},
		{name: "authorization code and refresh token are supported", grantTypes: []string{"authorization_code", "refresh_token"}},
		{name: "device code is supported", grantTypes: []string{string(fosite.GrantTypeDeviceCode)}},
		{name: "unsupported grant types are ignored", grantTypes: []string{"authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:jwt-bearer"}},
		{name: "client credentials cannot initiate authorization", grantTypes: []string{"client_credentials"}, wantError: "must enable"},
		{name: "refresh token cannot initiate authorization", grantTypes: []string{"refresh_token"}, wantError: "must enable"},
		{name: "unsupported response types are ignored", responseTypes: []string{"code", "token"}},
		{name: "response types without code are rejected", responseTypes: []string{"token"}, wantError: "response type"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := policy.ValidateCIMDClient(t.Context(), &fosite.ClientMetadataDocument{
				TokenEndpointAuthMethod: "none",
				GrantTypes:              test.grantTypes,
				ResponseTypes:           test.responseTypes,
			})
			if test.wantError == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, test.wantError)
		})
	}

	for _, test := range []struct {
		name      string
		method    string
		supported []string
		wantError bool
	}{
		{name: "omitted authentication methods declare a public client"},
		{name: "preferred private_key_jwt without a supported list is rejected", method: "private_key_jwt", wantError: true},
		{name: "preferred private_key_jwt with none in the supported list is accepted", method: "private_key_jwt", supported: []string{"none", "private_key_jwt"}},
		{name: "supported list without none is rejected", method: "none", supported: []string{"private_key_jwt"}, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := policy.ValidateCIMDClient(t.Context(), &fosite.ClientMetadataDocument{
				TokenEndpointAuthMethod:           test.method,
				TokenEndpointAuthMethodsSupported: test.supported,
			})
			if test.wantError {
				require.ErrorContains(t, err, "token endpoint authentication method")
				return
			}
			require.NoError(t, err)
		})
	}
}

// A client ID is the audience of the client's login tokens, so it must not be one an API accepts
func TestCIMDPolicyRejectsAPIAudienceAsClientID(t *testing.T) {
	const audience = "https://api.example.com/orders"
	policy := cimdPolicy{
		getURLAllowlist: func() []string { return []string{"*"} },
		apiAccess:       userAccess(map[string][]string{audience: nil}),
	}

	require.ErrorContains(t, policy.AllowCIMDClient(t.Context(), audience), "audience of an API")
	require.ErrorContains(t, policy.AllowCIMDClient(t.Context(), audience+"/"), "audience of an API")
	require.NoError(t, policy.AllowCIMDClient(t.Context(), "https://app.example.com/oauth/client"))
}

func TestMetadataClientChanges(t *testing.T) {
	base := model.Client{
		Name:               "App",
		CallbackURLs:       datatype.StringList{"https://app/cb"},
		LogoutCallbackURLs: datatype.StringList{"https://app/lo"},
		IsPublic:           true,
	}

	t.Run("no changes", func(t *testing.T) {
		assert.Empty(t, metadataClientChanges(base, base))
	})

	t.Run("redirect_uris change", func(t *testing.T) {
		next := base
		next.CallbackURLs = datatype.StringList{"https://app/other"}
		assert.Equal(t, []string{"redirect_uris"}, metadataClientChanges(base, next))
	})

	t.Run("auth method change", func(t *testing.T) {
		next := base
		next.IsPublic = false
		got := metadataClientChanges(base, next)
		assert.Contains(t, got, "token_endpoint_auth_method")
	})

	t.Run("grant types change", func(t *testing.T) {
		next := base
		next.MetadataGrantTypes = datatype.StringList{"authorization_code", "refresh_token"}
		assert.Contains(t, metadataClientChanges(base, next), "grant_types")
	})
}

func TestRefreshMetadataClient(t *testing.T) {
	const id = "https://8.8.8.8/oauth/client"
	body := `{"client_id":"https://8.8.8.8/oauth/client","client_name":"App","redirect_uris":["https://app/cb"],"token_endpoint_auth_method":"none"}`

	t.Run("empty allowlist", func(t *testing.T) {
		s := newMetadataStore(t, nil, func() []string { return nil })
		_, err := s.RefreshMetadataClient(t.Context(), id)
		require.Error(t, err)
	})

	t.Run("non-URL id", func(t *testing.T) {
		s := newMetadataStore(t, nil)
		_, err := s.RefreshMetadataClient(t.Context(), "not-a-url")
		require.Error(t, err)
	})

	t.Run("unknown client yields not found", func(t *testing.T) {
		s := newMetadataStore(t, nil)
		_, err := s.RefreshMetadataClient(t.Context(), id)
		require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	})

	t.Run("non-metadata client is rejected", func(t *testing.T) {
		s := newMetadataStore(t, nil)
		seed := model.Client{Base: model.Base{ID: id}, Name: "Standard"}
		require.NoError(t, s.db.Create(&seed).Error)
		_, err := s.RefreshMetadataClient(t.Context(), id)
		require.Error(t, err)
		require.NotErrorIs(t, err, gorm.ErrRecordNotFound)
	})

	t.Run("forces re-fetch even when cache is fresh", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp})

		fresh := datatype.DateTime(time.Now().Add(time.Hour))
		seed := model.Client{
			Base:                        model.Base{ID: id},
			Name:                        "Old",
			IsPublic:                    true,
			PkceEnabled:                 true,
			ClientType:                  model.ClientTypeCIMD,
			MetadataExpiresAt:           &fresh,
			AccessTokenDurationMinutes:  2 * 60,
			RefreshTokenDurationMinutes: 7 * 24 * 60,
		}
		require.NoError(t, s.db.Create(&seed).Error)

		// A normal lookup still returns the cached value.
		fc, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "Old", fc.(Client).Name)

		// A forced refresh re-fetches and updates the cached client.
		c, err := s.RefreshMetadataClient(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "App", c.Name)
		assert.True(t, c.IsMetadataDocument())
		assert.Equal(t, int64(2*60), c.AccessTokenDurationMinutes)
		assert.Equal(t, int64(7*24*60), c.RefreshTokenDurationMinutes)
	})
}

type metadataStore struct {
	*Store
	resolver *cimdClientResolver
}

func (s *metadataStore) GetClient(ctx context.Context, id string) (fosite.Client, error) {
	client, err := s.resolver.ResolveClient(ctx, id, s.Store.GetClient)
	if err == nil {
		return client, nil
	}
	if errors.Is(err, fosite.ErrNotFound) {
		return nil, fosite.ErrNotFound
	}
	if fosite.LooksLikeCIMDURL(id) {
		return nil, fosite.ErrInvalidClient.WithHint("The client metadata document could not be resolved.").WithWrap(err).WithDebug(err.Error())
	}
	return nil, err
}

func (s *metadataStore) RefreshMetadataClient(ctx context.Context, id string) (model.Client, error) {
	return s.resolver.RefreshMetadataClient(ctx, id)
}

func newMetadataStore(t *testing.T, responses map[string]*http.Response, allowlists ...func() []string) *metadataStore {
	t.Helper()
	getAllowlist := func() []string { return []string{"*"} }
	if len(allowlists) > 0 {
		getAllowlist = allowlists[0]
	}
	store := NewStore(testutils.NewDatabaseForTest(t), nil)
	return &metadataStore{
		Store: store,
		resolver: newCIMDClientResolver(store, cimdResolverConfig{
			getURLAllowlist: getAllowlist,
			transport:       &testutils.MockRoundTripper{Responses: responses},
		}),
	}
}

func TestGetClient_CIMDURLAllowlist(t *testing.T) {
	const id = "https://8.8.8.8/oauth/client"
	body := `{"client_id":"https://8.8.8.8/oauth/client","client_name":"App","redirect_uris":["https://app/cb"],"token_endpoint_auth_method":"none"}`

	t.Run("empty allowlist denies without fetching", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp},
			func() []string { return nil },
		)
		_, err := s.GetClient(t.Context(), id)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)

		var count int64
		require.NoError(t, s.db.Model(&model.Client{}).Where("id = ?", id).Count(&count).Error)
		assert.Equal(t, int64(0), count)
	})

	t.Run("non-matching allowlist denies", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp},
			func() []string { return []string{"https://other.example.com/**"} },
		)
		_, err := s.GetClient(t.Context(), id)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
	})

	t.Run("matching allowlist allows", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp},
			func() []string { return []string{"https://8.8.8.8/**"} },
		)
		fc, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, id, fc.(Client).ID)
	})

	t.Run("refresh denied when not allowlisted", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp},
			func() []string { return nil },
		)
		_, err := s.RefreshMetadataClient(t.Context(), id)
		require.Error(t, err)
	})
}

func TestNewMetadataClientsAreLimited(t *testing.T) {
	const known, added, refused = "https://8.8.8.8/known", "https://8.8.8.8/added", "https://8.8.8.8/refused"
	responses := map[string]*http.Response{}
	for _, id := range []string{known, added, refused} {
		responses[id] = testutils.NewMockResponse(http.StatusOK, `{"client_id":"`+id+`","client_name":"App","redirect_uris":["https://app/cb"],"token_endpoint_auth_method":"none"}`) //nolint:bodyclose // mock response, no real body
	}
	s := newMetadataStore(t, responses)
	_, err := s.GetClient(t.Context(), known)
	require.NoError(t, err)

	// The caller may add a single client
	budget := 1
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/", limitNewMetadataClients(func(*gin.Context) bool {
		budget--
		return budget >= 0
	}), func(c *gin.Context) {
		_, err = s.GetClient(c.Request.Context(), c.Query("id"))
	})
	resolve := func(id string) error {
		engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?id="+id, nil))
		return err
	}

	require.ErrorIs(t, resolve("unknown-id"), fosite.ErrNotFound)
	require.NoError(t, resolve(added))
	require.ErrorIs(t, resolve(refused), fosite.ErrCIMDTemporarilyUnavailable)
	_, err = s.firstClientByID(t.Context(), refused)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	// Clients that exist already stay usable
	require.NoError(t, resolve(known))
	require.NoError(t, resolve(added))
}

func TestGetClient_MetadataDocument(t *testing.T) {
	const id = "https://8.8.8.8/oauth/client"
	body := `{"client_id":"https://8.8.8.8/oauth/client","client_name":"App","redirect_uris":["https://app/cb"],"token_endpoint_auth_method":"none"}`

	t.Run("non-URL id falls through to the database", func(t *testing.T) {
		s := newMetadataStore(t, nil)
		_, err := s.GetClient(t.Context(), "does-not-exist")
		require.ErrorIs(t, err, fosite.ErrNotFound)
	})

	t.Run("allowlist changes apply without rebuilding the store", func(t *testing.T) {
		allowlist := []string(nil)
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp},
			func() []string { return allowlist },
		)

		_, err := s.GetClient(t.Context(), id)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)

		allowlist = []string{"https://8.8.8.8/**"}
		fc, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, id, fc.(Client).ID)

		allowlist = nil
		_, err = s.GetClient(t.Context(), id)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
	})

	t.Run("pre-registered URL client takes precedence", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp},
			func() []string { return nil },
		)
		seed := model.Client{Base: model.Base{ID: id}, Name: "Standard"}
		require.NoError(t, s.db.Create(&seed).Error)

		resolved, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "Standard", resolved.(Client).Name)

		stored, err := s.firstClientByID(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "Standard", stored.Name)
		assert.False(t, stored.IsMetadataDocument())
	})

	// Clients are persisted, so a document that forbids caching is kept for the minimum lifetime instead of being refused
	t.Run("no-store metadata is cached for the minimum lifetime", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		resp.Header.Set("Cache-Control", "no-store")
		s := newMetadataStore(t, map[string]*http.Response{id: resp})

		_, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)

		stored, err := s.firstClientByID(t.Context(), id)
		require.NoError(t, err)
		require.NotNil(t, stored.MetadataExpiresAt)
		assert.WithinDuration(t, time.Now().Add(time.Minute), stored.MetadataExpiresAt.ToTime(), 10*time.Second)
	})

	t.Run("private_key_jwt metadata is rejected and not persisted", func(t *testing.T) {
		privateKeyBody := `{"client_id":"https://8.8.8.8/oauth/client","redirect_uris":["https://app/cb"],"token_endpoint_auth_method":"private_key_jwt","jwks_uri":"https://8.8.4.4/jwks"}` //nolint:gosec // G101 false positive: authentication method name, not a credential
		resp := testutils.NewMockResponse(http.StatusOK, privateKeyBody)                                                                                                                     //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp})

		_, err := s.GetClient(t.Context(), id)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)

		var count int64
		require.NoError(t, s.db.Model(&model.Client{}).Where("id = ?", id).Count(&count).Error)
		assert.Zero(t, count)
	})

	t.Run("ChatGPT's metadata resolves to a public client", func(t *testing.T) {
		const chatGPTID = "https://chatgpt.com/oauth/client.json"
		chatGPTBody := `{"client_id":"https://chatgpt.com/oauth/client.json","client_uri":"https://chatgpt.com/","redirect_uris":["https://chatgpt.com/connector_platform_oauth_redirect"],"token_endpoint_auth_method":"private_key_jwt","token_endpoint_auth_methods_supported":["none","private_key_jwt"],"grant_types":["authorization_code","refresh_token","urn:ietf:params:oauth:grant-type:jwt-bearer"],"response_types":["code"],"client_name":"ChatGPT","logo_uri":"https://persistent.oaistatic.com/sonic/misc/openai-logo.png","token_endpoint_auth_signing_alg":"RS256","jwks_uri":"https://chatgpt.com/oauth/jwks.json"}` //nolint:gosec // G101 false positive: authentication method names, not credentials
		resp := testutils.NewMockResponse(http.StatusOK, chatGPTBody)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{chatGPTID: resp})

		_, err := s.GetClient(t.Context(), chatGPTID)
		require.NoError(t, err)

		stored, err := s.firstClientByID(t.Context(), chatGPTID)
		require.NoError(t, err)
		assert.Equal(t, "ChatGPT", stored.Name)
		assert.True(t, stored.IsPublic)
		assert.True(t, stored.PkceEnabled)
		assert.Equal(t, []string{"authorization_code", "refresh_token"}, []string(stored.MetadataGrantTypes))
	})

	t.Run("disabled metadata client is refused without fetching but can be refreshed", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp})
		expired := datatype.DateTime(time.Now().Add(-time.Hour))
		seed := model.Client{
			Base:              model.Base{ID: id},
			Name:              "Old",
			IsPublic:          true,
			PkceEnabled:       true,
			ClientType:        model.ClientTypeCIMD,
			MetadataExpiresAt: &expired,
			Disabled:          true,
		}
		require.NoError(t, s.db.Create(&seed).Error)

		_, err := s.GetClient(t.Context(), id)
		require.True(t, apperror.IsCode(err, apperror.CodeClientDisabled), "expected a disabled client error, got %v", err)
		stored, err := s.firstClientByID(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "Old", stored.Name, "the expired metadata document must not be fetched for a disabled client")

		refreshed, err := s.RefreshMetadataClient(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "App", refreshed.Name)
		assert.True(t, refreshed.Disabled)
	})

	t.Run("cached authenticated metadata client is rejected", func(t *testing.T) {
		s := newMetadataStore(t, nil)
		fresh := datatype.DateTime(time.Now().Add(time.Hour))
		seed := model.Client{
			Base:              model.Base{ID: id},
			ClientType:        model.ClientTypeCIMD,
			MetadataExpiresAt: &fresh,
			Credentials: model.ClientCredentials{FederatedIdentities: []model.ClientFederatedIdentity{{
				Issuer: id,
				JWKS:   "https://8.8.4.4/jwks",
			}}},
		}
		require.NoError(t, s.db.Create(&seed).Error)

		_, err := s.GetClient(t.Context(), id)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
	})

	t.Run("cached authenticated metadata client is replaced when the document becomes public", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp})
		fresh := datatype.DateTime(time.Now().Add(time.Hour))
		seed := model.Client{
			Base:              model.Base{ID: id},
			ClientType:        model.ClientTypeCIMD,
			MetadataExpiresAt: &fresh,
			Credentials: model.ClientCredentials{FederatedIdentities: []model.ClientFederatedIdentity{{
				Issuer: id,
				JWKS:   "https://8.8.4.4/jwks",
			}}},
		}
		require.NoError(t, s.db.Create(&seed).Error)

		resolved, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		client := resolved.(Client)
		assert.True(t, client.Client.IsPublic)
		assert.True(t, client.PkceEnabled)
		assert.Empty(t, client.Credentials.FederatedIdentities)
	})

	t.Run("fetches, upserts, and reuses the cache", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		resp.Header.Set("Cache-Control", "max-age=600")
		s := newMetadataStore(t, map[string]*http.Response{id: resp})

		fc, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		c := fc.(Client).Client
		assert.Equal(t, id, c.ID)
		assert.True(t, c.IsMetadataDocument())
		assert.True(t, c.IsPublic)
		require.NotNil(t, c.MetadataExpiresAt)

		var count int64
		require.NoError(t, s.db.Model(&model.Client{}).Where("id = ?", id).Count(&count).Error)
		assert.Equal(t, int64(1), count)

		fc2, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "App", fc2.(Client).Name)
	})

	// A display-only change must not cost the user their consent
	t.Run("refetch when stale preserves consent", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp})

		stale := datatype.DateTime(time.Now().Add(-time.Hour))
		seed := model.Client{
			Base: model.Base{ID: id}, Name: "Old", IsPublic: true, PkceEnabled: true, SkipConsent: true,
			ClientType:        model.ClientTypeCIMD,
			CallbackURLs:      datatype.StringList{"https://app/cb"},
			MetadataExpiresAt: &stale,
		}
		require.NoError(t, s.db.Create(&seed).Error)
		require.NoError(t, s.db.Exec(
			"INSERT INTO user_authorized_clients (client_id, user_id, scope, last_used_at) VALUES (?, ?, ?, ?)",
			id, "user-1", "openid", time.Now()).Error)

		fc, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, "App", fc.(Client).Name)
		assert.True(t, fc.(Client).SkipConsent)

		var consent int64
		require.NoError(t, s.db.Table("user_authorized_clients").
			Where("client_id = ?", id).Count(&consent).Error)
		assert.Equal(t, int64(1), consent)
	})

	// Whoever controls the document could otherwise repoint an already-consented user's authorization code at a URL of their choosing, with no prompt
	t.Run("changed redirect_uris revoke consent", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp})

		stale := datatype.DateTime(time.Now().Add(-time.Hour))
		seed := model.Client{
			Base: model.Base{ID: id}, Name: "App", IsPublic: true, PkceEnabled: true, SkipConsent: true,
			ClientType:        model.ClientTypeCIMD,
			CallbackURLs:      datatype.StringList{"https://app/previous-cb"},
			MetadataExpiresAt: &stale,
		}
		require.NoError(t, s.db.Create(&seed).Error)
		require.NoError(t, s.db.Exec(
			"INSERT INTO user_authorized_clients (client_id, user_id, scope, last_used_at) VALUES (?, ?, ?, ?)",
			id, "user-1", "openid", time.Now()).Error)
		require.NoError(t, s.CreateRefreshTokenSession(t.Context(), "refresh", "", newTestRequester("request", id, "user-1", "")))

		fc, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
		assert.False(t, fc.(Client).SkipConsent, "the consent screen must come back for a client that is no longer the one it was turned off for")

		var consent int64
		require.NoError(t, s.db.Table("user_authorized_clients").
			Where("client_id = ?", id).Count(&consent).Error)
		assert.Zero(t, consent, "consent must not survive a redirect_uris change")
		_, err = s.GetRefreshTokenSession(t.Context(), "refresh", nil)
		require.ErrorIs(t, err, fosite.ErrNotFound, "tokens must not survive the consent they were issued under")
	})

	// A document that names another client ID means the URL no longer belongs to the client users consented to
	t.Run("client_id mismatch revokes consent and tokens", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, `{"client_id":"https://8.8.8.8/oauth/other"}`) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp})

		stale := datatype.DateTime(time.Now().Add(-time.Hour))
		seed := model.Client{
			Base: model.Base{ID: id}, Name: "App", IsPublic: true, PkceEnabled: true,
			ClientType:        model.ClientTypeCIMD,
			MetadataExpiresAt: &stale,
		}
		require.NoError(t, s.db.Create(&seed).Error)
		require.NoError(t, s.db.Exec(
			"INSERT INTO user_authorized_clients (client_id, user_id, scope, last_used_at) VALUES (?, ?, ?, ?)",
			id, "user-1", "openid", time.Now()).Error)
		require.NoError(t, s.CreateRefreshTokenSession(t.Context(), "refresh", "", newTestRequester("request", id, "user-1", "")))

		_, err := s.GetClient(t.Context(), id)
		require.ErrorIs(t, err, fosite.ErrCIMDClientIDMismatch)

		var consent int64
		require.NoError(t, s.db.Table("user_authorized_clients").
			Where("client_id = ?", id).Count(&consent).Error)
		assert.Zero(t, consent)
		_, err = s.GetRefreshTokenSession(t.Context(), "refresh", nil)
		require.ErrorIs(t, err, fosite.ErrNotFound)
	})

	t.Run("failed consent revocation rolls back refreshed metadata", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp})

		stale := datatype.DateTime(time.Now().Add(-time.Hour))
		seed := model.Client{
			Base: model.Base{ID: id}, Name: "App", IsPublic: true, PkceEnabled: true,
			ClientType:        model.ClientTypeCIMD,
			CallbackURLs:      datatype.StringList{"https://app/previous-cb"},
			MetadataExpiresAt: &stale,
		}
		require.NoError(t, s.db.Create(&seed).Error)
		require.NoError(t, s.db.Exec(
			"INSERT INTO user_authorized_clients (client_id, user_id, scope, last_used_at) VALUES (?, ?, ?, ?)",
			id, "user-1", "openid", time.Now()).Error)
		require.NoError(t, s.db.Exec(`
			CREATE TRIGGER reject_cimd_consent_delete
			BEFORE DELETE ON user_authorized_clients
			BEGIN
				SELECT RAISE(ABORT, 'consent deletion blocked');
			END;
		`).Error)

		_, err := s.GetClient(t.Context(), id)
		require.Error(t, err)

		stored, err := s.firstClientByID(t.Context(), id)
		require.NoError(t, err)
		assert.Equal(t, []string{"https://app/previous-cb"}, []string(stored.CallbackURLs))
		var consent int64
		require.NoError(t, s.db.Table("user_authorized_clients").Where("client_id = ?", id).Count(&consent).Error)
		assert.Equal(t, int64(1), consent)
	})
}

// Pocket ID matches administrator-registered callback URLs as wildcard patterns, so a self-asserted "*" would otherwise match every redirect URI in existence
func TestBuildClientFromMetadata_RejectsPatternRedirectURIs(t *testing.T) {
	const id = "https://app.example.com/oauth/client"

	unsupportedByPocketID := []string{
		"*",
		"https://*.example.com/cb",
		"javascript:alert(1)",
		"https:/api/webauthn/logout",
		"https:api/webauthn/logout",
	}
	for _, uri := range unsupportedByPocketID {
		t.Run("redirect_uris "+uri, func(t *testing.T) {
			doc := &fosite.ClientMetadataDocument{
				ClientID:                id,
				RedirectURIs:            []string{uri},
				TokenEndpointAuthMethod: "none",
			}
			_, err := buildClientFromMetadata(doc, id)
			require.Error(t, err)
		})
	}

	// post_logout_redirect_uris go through the same validation
	doc := &fosite.ClientMetadataDocument{
		ClientID:                id,
		RedirectURIs:            []string{"https://app.example.com/cb"},
		PostLogoutRedirectURIs:  []string{"*"},
		TokenEndpointAuthMethod: "none",
	}
	_, err := buildClientFromMetadata(doc, id)
	require.Error(t, err)

	// Exact URLs stay allowed
	doc.PostLogoutRedirectURIs = []string{"https://app.example.com/logout"}
	_, err = buildClientFromMetadata(doc, id)
	require.NoError(t, err)
}

func TestMatchRedirectURI_MetadataClientExactMatchSucceeds(t *testing.T) {
	metadataClient := Client{Client: model.Client{
		Base:         model.Base{ID: "https://app.example.com/oauth/client"},
		ClientType:   model.ClientTypeCIMD,
		CallbackURLs: datatype.StringList{"https://app.example.com/callback"},
	}}

	matched, err := matchRedirectURI("https://app.example.com/callback", metadataClient)
	require.NoError(t, err)
	require.NotNil(t, matched)
	assert.Equal(t, "https://app.example.com/callback", matched.String())
}

func TestMatchRedirectURI_MetadataClientIsNotAPattern(t *testing.T) {
	metadataClient := Client{Client: model.Client{
		Base:         model.Base{ID: "https://app.example.com/oauth/client"},
		ClientType:   model.ClientTypeCIMD,
		CallbackURLs: datatype.StringList{"https://@id.example.com:8443@evil.example/callback", "http://localhost:3000/callback"},
	}}

	// As a callback URL pattern, the URI's userinfo would end at the first @ and leave Pocket ID's own host
	_, err := matchRedirectURI("https://id.example.com:8443/callback", metadataClient)
	require.Error(t, err)

	// Loopback redirect URIs still match on any port
	matched, err := matchRedirectURI("http://localhost:4000/callback", metadataClient)
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:4000/callback", matched.String())
}

// A document declaring only authorization_code must not silently receive refresh_token and device_code
func TestClient_DeclaredCapabilitiesAreEnforced(t *testing.T) {
	t.Run("grant types are restricted to the declaration", func(t *testing.T) {
		client := Client{Client: model.Client{
			ClientType:         model.ClientTypeCIMD,
			IsPublic:           true,
			MetadataGrantTypes: datatype.StringList{"authorization_code"},
		}}
		assert.Equal(t, fosite.Arguments{"authorization_code"}, client.GetGrantTypes())
	})

	t.Run("declared refresh_token is honoured", func(t *testing.T) {
		client := Client{Client: model.Client{
			ClientType:         model.ClientTypeCIMD,
			IsPublic:           true,
			MetadataGrantTypes: datatype.StringList{"authorization_code", "refresh_token"},
		}}
		assert.Equal(t, fosite.Arguments{"authorization_code", "refresh_token"}, client.GetGrantTypes())
	})

	t.Run("an empty declaration uses the RFC default", func(t *testing.T) {
		client := Client{Client: model.Client{ClientType: model.ClientTypeCIMD, IsPublic: true}}
		assert.Equal(t, fosite.Arguments{"authorization_code"}, client.GetGrantTypes())
	})

	t.Run("registered clients are unaffected", func(t *testing.T) {
		client := Client{Client: model.Client{
			ClientType:         model.ClientTypeStandard,
			IsPublic:           true,
			MetadataGrantTypes: datatype.StringList{"authorization_code"},
		}}
		assert.Contains(t, client.GetGrantTypes(), "refresh_token")
	})
}

func TestBuildClientFromMetadata_RecordsDeclaredCapabilities(t *testing.T) {
	const id = "https://app.example.com/oauth/client"

	t.Run("declared values are recorded", func(t *testing.T) {
		doc := &fosite.ClientMetadataDocument{
			ClientID:                id,
			RedirectURIs:            []string{"https://app.example.com/cb"},
			TokenEndpointAuthMethod: "none",
			GrantTypes:              []string{"authorization_code", "refresh_token"},
		}
		client, err := buildClientFromMetadata(doc, id)
		require.NoError(t, err)
		assert.Equal(t, datatype.StringList{"authorization_code", "refresh_token"}, client.MetadataGrantTypes)
	})

	t.Run("omitted grant_types defaults to authorization_code", func(t *testing.T) {
		doc := &fosite.ClientMetadataDocument{
			ClientID:                id,
			RedirectURIs:            []string{"https://app.example.com/cb"},
			TokenEndpointAuthMethod: "none",
		}
		client, err := buildClientFromMetadata(doc, id)
		require.NoError(t, err)
		assert.Equal(t, datatype.StringList{"authorization_code"}, client.MetadataGrantTypes)
	})
}

// The allowlist is the operator's only gate on which URLs may become clients, and it is matched with the same wildcard syntax as callback URLs
func TestCIMDURLAllowlist_HostilePatterns(t *testing.T) {
	const id = "https://8.8.8.8/oauth/client"
	body := `{"client_id":"https://8.8.8.8/oauth/client","client_name":"App","redirect_uris":["https://app/cb"],"token_endpoint_auth_method":"none"}`

	denied := []struct {
		name      string
		allowlist []string
	}{
		{"empty list denies", nil},
		{"different host denies", []string{"https://other.example.com/**"}},
		{"different scheme denies", []string{"http://8.8.8.8/**"}},
		{"host as a path segment denies", []string{"https://evil.example/8.8.8.8/**"}},
		{"prefix of the host denies", []string{"https://8.8.8.8.evil.example/**"}},
	}
	for _, tc := range denied {
		t.Run(tc.name, func(t *testing.T) {
			resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
			s := newMetadataStore(t, map[string]*http.Response{id: resp}, func() []string { return tc.allowlist })
			_, err := s.GetClient(t.Context(), id)
			require.ErrorIs(t, err, fosite.ErrInvalidClient)

			var count int64
			require.NoError(t, s.db.Model(&model.Client{}).Where("id = ?", id).Count(&count).Error)
			assert.Zero(t, count, "a denied client must never be persisted")
		})
	}

	// "*" matches everything, which is the fully open configuration and the operator's choice rather than a bug
	t.Run("bare wildcard allows everything", func(t *testing.T) {
		resp := testutils.NewMockResponse(http.StatusOK, body) //nolint:bodyclose // mock response, no real body
		s := newMetadataStore(t, map[string]*http.Response{id: resp}, func() []string { return []string{"*"} })
		_, err := s.GetClient(t.Context(), id)
		require.NoError(t, err)
	})
}

// Section 3 constrains the Client Identifier URL, and none of these vectors may reach a fetch
func TestGetClient_HostileClientIDURLs(t *testing.T) {
	hostile := []string{
		"http://8.8.8.8/oauth/client",              // not https
		"https://8.8.8.8",                          // no path component
		"https://user:pass@8.8.8.8/oauth/client",   // userinfo
		"https://8.8.8.8/oauth/client#frag",        // fragment
		"https://8.8.8.8/oauth/client?x=1",         // query component
		"https://8.8.8.8/oauth/../client",          // dot segments
		"https://127.0.0.1/oauth/client",           // loopback
		"https://169.254.169.254/latest/meta-data", // cloud metadata
	}

	// Respellings of an allowlisted URL would each become a client of their own, so they are refused even when a document claims them
	respelled := []string{
		"https://APP.example.com/oauth/client",      // host case
		"HTTPS://app.example.com/oauth/client",      // scheme case
		"https://app.example.com:443/oauth/client",  // default port
		"https://app.example.com:/oauth/client",     // empty port
		"https://app.example.com:0443/oauth/client", // leading-zero port
	}

	for _, id := range append(hostile, respelled...) {
		t.Run(id, func(t *testing.T) {
			s := newMetadataStore(t, nil)
			if slices.Contains(respelled, id) {
				// Any fetch gets a document that claims the respelled client ID, so only the client ID itself can be refused
				body := `{"client_id":"` + id + `","client_name":"App","redirect_uris":["https://app/cb"],"token_endpoint_auth_method":"none"}`
				s.resolver = newCIMDClientResolver(s.Store, cimdResolverConfig{
					getURLAllowlist: func() []string { return []string{"*"} },
					transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
						return testutils.NewMockResponse(http.StatusOK, body), nil
					}),
				})
			}
			_, err := s.GetClient(t.Context(), id)
			require.Error(t, err, "must not be accepted as a Client Identifier URL")

			var count int64
			require.NoError(t, s.db.Model(&model.Client{}).Where("id = ?", id).Count(&count).Error)
			assert.Zero(t, count)
		})
	}
}

// A client stored under a respelled client ID before canonical spellings were required must stop resolving
func TestGetClient_NonCanonicalCachedClientIsRefused(t *testing.T) {
	const id = "https://APP.example.com/oauth/client"
	s := newMetadataStore(t, nil)

	fresh := datatype.DateTime(time.Now().Add(time.Hour))
	require.NoError(t, s.db.Create(&model.Client{
		Base:              model.Base{ID: id},
		Name:              "App",
		IsPublic:          true,
		PkceEnabled:       true,
		ClientType:        model.ClientTypeCIMD,
		MetadataExpiresAt: &fresh,
	}).Error)

	_, err := s.GetClient(t.Context(), id)
	require.ErrorIs(t, err, fosite.ErrInvalidClient)

	_, err = s.RefreshMetadataClient(t.Context(), id)
	require.ErrorContains(t, err, "canonical form")
}

// Section 5.2 forbids caching error responses or invalid documents, and section 5 requires every non-200 status to be treated as an error
func TestGetClient_MetadataFailuresAreNotPersisted(t *testing.T) {
	const id = "https://8.8.8.8/oauth/client"

	cases := []struct {
		name     string
		response *http.Response
	}{
		{"404", testutils.NewMockResponse(http.StatusNotFound, `{}`)},                                                                                                       //nolint:bodyclose // mock
		{"500", testutils.NewMockResponse(http.StatusInternalServerError, `{}`)},                                                                                            //nolint:bodyclose // mock
		{"204", testutils.NewMockResponse(http.StatusNoContent, ``)},                                                                                                        //nolint:bodyclose // mock
		{"invalid JSON", testutils.NewMockResponse(http.StatusOK, `{not json`)},                                                                                             //nolint:bodyclose // mock
		{"truncated JSON", testutils.NewMockResponse(http.StatusOK, `{"client_id":`)},                                                                                       //nolint:bodyclose // mock
		{"empty body", testutils.NewMockResponse(http.StatusOK, ``)},                                                                                                        //nolint:bodyclose // mock
		{"null body", testutils.NewMockResponse(http.StatusOK, `null`)},                                                                                                     //nolint:bodyclose // mock
		{"client_id mismatch", testutils.NewMockResponse(http.StatusOK, `{"client_id":"https://evil/x"}`)},                                                                  //nolint:bodyclose // mock
		{"empty grant_types", testutils.NewMockResponse(http.StatusOK, `{"client_id":"https://8.8.8.8/oauth/client","redirect_uris":["https://app/cb"],"grant_types":[]}`)}, //nolint:bodyclose // mock
		{"wrong client_id type", testutils.NewMockResponse(http.StatusOK, `{"client_id":123}`)},                                                                             //nolint:bodyclose // mock
		{"oversize document", testutils.NewMockResponse(http.StatusOK, `{"client_id":"https://8.8.8.8/oauth/client","padding":"`+strings.Repeat("a", 6*1024)+`"}`)},         //nolint:bodyclose // mock
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newMetadataStore(t, map[string]*http.Response{id: tc.response})
			_, err := s.GetClient(t.Context(), id)
			require.Error(t, err)

			var count int64
			require.NoError(t, s.db.Model(&model.Client{}).Where("id = ?", id).Count(&count).Error)
			assert.Zero(t, count, "a failed or invalid document must never be cached")
		})
	}

	t.Run("no response at all", func(t *testing.T) {
		s := newMetadataStore(t, nil)
		_, err := s.GetClient(t.Context(), id)
		require.Error(t, err)
	})
}
