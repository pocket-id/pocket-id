package oidc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestClientPreviewBuilderUsesFositeTokenStrategies(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	signerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	// #nosec G101
	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: signerKey}, Config{
		BaseURL:           "https://issuer.example.com",
		TokenBaseURL:      "https://issuer.example.com",
		Secret:            []byte("test-secret"),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)

	builder := newClientPreviewBuilder(newClaimsService(db, nil, "https://issuer.example.com", nil, appconfig.StaticResolver{}), provider.tokenStrategies)

	const (
		userID   = "test-user"
		clientID = "test-client"
	)
	email := "user@example.com"
	require.NoError(t, db.Create(&model.User{
		ID:            userID,
		Username:      "test-user",
		Email:         &email,
		EmailVerified: true,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:                         clientID,
		Name:                       "Test Client",
		AccessTokenDurationMinutes: 2 * 60,
	}).Error)

	preview, err := builder.BuildClientPreview(t.Context(), model.Client{
		ID:                         clientID,
		Name:                       "Test Client",
		AccessTokenDurationMinutes: 2 * 60,
	}, userID, []string{"openid", "email"}, "phr")
	require.NoError(t, err)

	require.Equal(t, "https://issuer.example.com", preview.AccessToken["iss"])
	require.Equal(t, clientID, preview.AccessToken["client_id"])
	require.ElementsMatch(t, []string{"openid", "email"}, stringSliceClaim(t, preview.AccessToken["scp"]))
	// The identity scopes add the issuer to the audience so the previewed token would also work at /userinfo
	require.ElementsMatch(t, []string{clientID, "https://issuer.example.com"}, stringSliceClaim(t, preview.AccessToken["aud"]))
	require.NotContains(t, preview.AccessToken, "type")
	issuedAt, ok := preview.AccessToken["iat"].(time.Time)
	require.Truef(t, ok, "expected time.Time iat, got %T", preview.AccessToken["iat"])
	expiresAt, ok := preview.AccessToken["exp"].(time.Time)
	require.Truef(t, ok, "expected time.Time exp, got %T", preview.AccessToken["exp"])
	require.Equal(t, 2*time.Hour, expiresAt.Sub(issuedAt))

	require.Equal(t, userID, preview.IDToken["sub"])
	// ID tokens carry the "type" marker (so the end-session endpoint can reject access tokens
	// passed as id_token_hint) and the amr from the authentication method.
	require.Equal(t, string(IDTokenType), preview.IDToken["type"])
	require.ElementsMatch(t, []string{"phr"}, stringSliceClaim(t, preview.IDToken["amr"]))

	require.Equal(t, email, preview.UserInfo["email"])
	require.Equal(t, true, preview.UserInfo["email_verified"])

	t.Run("LDAP attributes follow the profile scope", func(t *testing.T) {
		builder := newClientPreviewBuilder(ldapTestClaims(t, db, "https://issuer.example.com", "directory"), provider.tokenStrategies)
		preview, err := builder.BuildClientPreview(t.Context(), model.Client{ID: clientID, Name: "Test Client", AccessTokenDurationMinutes: 120}, "directory", []string{"openid", "profile"}, "phr")
		require.NoError(t, err)
		require.Equal(t, "10", preview.IDToken["mail_quota"])
		require.Equal(t, "10", preview.UserInfo["mail_quota"])
		require.NotContains(t, preview.AccessToken, "mail_quota")
	})
}

func TestClientPreviewBuilderIgnoresUnknownScopes(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	signerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	// #nosec G101
	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: signerKey}, Config{
		BaseURL:           "https://issuer.example.com",
		TokenBaseURL:      "https://issuer.example.com",
		Secret:            []byte("test-secret"),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)

	require.NoError(t, db.Create(&model.User{
		ID:       "test-user",
		Username: "test-user",
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   "test-client",
		Name: "Test Client",
	}).Error)

	// The preview mirrors the authorize endpoint: unknown scopes are dropped
	// from the previewed tokens instead of failing the preview.
	builder := newClientPreviewBuilder(newClaimsService(db, nil, "https://issuer.example.com", nil, appconfig.StaticResolver{}), provider.tokenStrategies)
	preview, err := builder.BuildClientPreview(t.Context(), model.Client{
		ID:   "test-client",
		Name: "Test Client",
	}, "test-user", []string{"openid", "unknown"}, "")
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"openid"}, stringSliceClaim(t, preview.AccessToken["scp"]))
}

func TestClientPreviewBuilderReleasesCustomScopeClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	signerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	// #nosec G101
	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: signerKey}, Config{
		BaseURL:           "https://issuer.example.com",
		TokenBaseURL:      "https://issuer.example.com",
		Secret:            []byte("test-secret"),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)

	require.NoError(t, db.Create(&claimmappingpolicy.CustomScope{Key: "kuber", Name: "Kubernetes", Description: "Your cluster"}).Error)
	policy := claimmappingpolicy.ClaimMappingPolicy{
		ID:   "kubernetes-policy",
		Name: "Kubernetes",
		ClaimMappings: claimmappingpolicy.ClaimMappings{
			{ClaimName: "cluster", SourceType: claimmappingpolicy.MappingSourceStatic, SourceValue: "prod", Scope: []string{"kuber"}, IDToken: true},
		},
	}
	require.NoError(t, db.Create(&policy).Error)
	client := model.Client{ID: "test-client", Name: "Test Client", ClaimMappingPolicyId: &policy.ID}
	require.NoError(t, db.Create(&client).Error)
	require.NoError(t, db.Create(&model.User{ID: "test-user", Username: "test-user"}).Error)

	builder := newClientPreviewBuilder(newClaimsService(db, nil, "https://issuer.example.com", nil, appconfig.StaticResolver{}), provider.tokenStrategies)
	preview, err := builder.BuildClientPreview(t.Context(), client, "test-user", []string{"openid", "kuber"}, "")
	require.NoError(t, err)
	require.Equal(t, "prod", preview.IDToken["cluster"])
}

// The built-in policy must release the client's groups with their own scope, so a client gets them without a policy of its own
func TestClientPreviewBuilderReleasesClientGroupsWithTheirScope(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	signerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	// #nosec G101
	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: signerKey}, Config{
		BaseURL:           "https://issuer.example.com",
		TokenBaseURL:      "https://issuer.example.com",
		Secret:            []byte("test-secret"),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)

	developers := model.UserGroup{ID: "group-1", Name: "developers", FriendlyName: "Developers"}
	admins := model.UserGroup{ID: "group-2", Name: "admins", FriendlyName: "Admins"}
	require.NoError(t, db.Create(&[]model.UserGroup{developers, admins}).Error)
	user := model.User{ID: "test-user", Username: "test-user"}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Model(&user).Association("UserGroups").Append(&developers, &admins))
	client := model.Client{ID: "test-client", Name: "Test Client", IsGroupRestricted: true, AllowedUserGroups: []model.UserGroup{admins}}
	require.NoError(t, db.Create(&client).Error)

	builder := newClientPreviewBuilder(newClaimsService(db, nil, "https://issuer.example.com", nil, appconfig.StaticResolver{}), provider.tokenStrategies)
	preview, err := builder.BuildClientPreview(t.Context(), client, "test-user", []string{"openid", "client_groups"}, "")
	require.NoError(t, err)
	require.Equal(t, []string{"admins"}, stringSliceClaim(t, preview.IDToken["client_groups"]))
	require.NotContains(t, preview.IDToken, "groups")
}

func TestClientPreviewBuilderWithoutOpenIDScope(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	signerKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	// #nosec G101
	provider, err := newProvider(NewStore(db, nil), nil, nil, testTokenSigner{key: signerKey}, Config{
		BaseURL:           "https://issuer.example.com",
		TokenBaseURL:      "https://issuer.example.com",
		Secret:            []byte("test-secret"),
		InternalTokenKeys: testInternalTokenKeys,
	}, nil)
	require.NoError(t, err)

	require.NoError(t, db.Create(&model.User{
		ID:       "test-user",
		Username: "test-user",
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   "test-client",
		Name: "Test Client",
	}).Error)

	builder := newClientPreviewBuilder(newClaimsService(db, nil, "https://issuer.example.com", nil, appconfig.StaticResolver{}), provider.tokenStrategies)
	preview, err := builder.BuildClientPreview(t.Context(), model.Client{
		ID:   "test-client",
		Name: "Test Client",
	}, "test-user", []string{"email"}, "")
	require.NoError(t, err)

	require.Nil(t, preview.IDToken, "no ID token is issued without the openid scope")
	require.Nil(t, preview.UserInfo, "userinfo rejects tokens without the openid scope")
	require.ElementsMatch(t, []string{"email"}, stringSliceClaim(t, preview.AccessToken["scp"]))
}

func stringSliceClaim(t *testing.T, value any) []string {
	t.Helper()

	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		values := make([]string, 0, len(typed))
		for _, item := range typed {
			value, ok := item.(string)
			require.Truef(t, ok, "expected string claim item, got %T", item)
			values = append(values, value)
		}
		return values
	case string:
		return []string{typed}
	default:
		require.Failf(t, "unexpected claim type", "expected string slice claim, got %T", value)
		return nil
	}
}
