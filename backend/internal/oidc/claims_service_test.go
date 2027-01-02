package oidc

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/pocket-id/fosite/v2"
	fositejwt "github.com/pocket-id/fosite/v2/token/jwt"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// TestClaimsServiceLoadGrantClaimsSource covers the per-grant re-validation that the token
// endpoint performs on every grant (notably refresh_token, which fosite replays without
// reloading the user). A disabled user, a user removed from a group-restricted client, or
// a deleted user must be rejected so they cannot keep minting tokens from a still-valid
// refresh token.
func TestClaimsServiceLoadGrantClaimsSource(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	claimsService := newClaimsService(db, nil, "", nil, appconfig.StaticResolver{})

	group := model.UserGroup{ID: "group-allowed", Name: "allowed", FriendlyName: "Allowed"}
	require.NoError(t, db.Create(&group).Error)

	enabledUser := model.User{ID: "user-enabled", Username: "enabled"}
	require.NoError(t, db.Create(&enabledUser).Error)
	require.NoError(t, db.Model(&enabledUser).Association("UserGroups").Append(&group))

	disabledUser := model.User{ID: "user-disabled", Username: "disabled", Disabled: true}
	require.NoError(t, db.Create(&disabledUser).Error)

	outsiderUser := model.User{ID: "user-outsider", Username: "outsider"}
	require.NoError(t, db.Create(&outsiderUser).Error)

	openClient := Client{ID: "client-open", Name: "Open"}
	restrictedClient := Client{
		ID:                "client-restricted",
		Name:              "Restricted",
		IsGroupRestricted: true,
		AllowedUserGroups: []model.UserGroup{group},
	}

	t.Run("empty subject is allowed (client_credentials)", func(t *testing.T) {
		src, err := claimsService.loadGrantClaimsSource(t.Context(), "", openClient)
		require.NoError(t, err)
		require.Nil(t, src)
	})

	t.Run("enabled user is allowed", func(t *testing.T) {
		src, err := claimsService.loadGrantClaimsSource(t.Context(), enabledUser.ID, openClient)
		require.NoError(t, err)
		require.Equal(t, enabledUser.ID, src.user.ID)
	})

	t.Run("disabled user is rejected with invalid_grant", func(t *testing.T) {
		_, err := claimsService.loadGrantClaimsSource(t.Context(), disabledUser.ID, openClient)
		require.ErrorIs(t, err, fosite.ErrInvalidGrant)
	})

	t.Run("user in an allowed group may use a group-restricted client", func(t *testing.T) {
		src, err := claimsService.loadGrantClaimsSource(t.Context(), enabledUser.ID, restrictedClient)
		require.NoError(t, err)
		require.Equal(t, enabledUser.ID, src.user.ID)
	})

	t.Run("user outside the allowed groups is rejected with access_denied", func(t *testing.T) {
		_, err := claimsService.loadGrantClaimsSource(t.Context(), outsiderUser.ID, restrictedClient)
		require.ErrorIs(t, err, fosite.ErrAccessDenied)
	})

	t.Run("deleted user is rejected with invalid_grant", func(t *testing.T) {
		_, err := claimsService.loadGrantClaimsSource(t.Context(), "does-not-exist", openClient)
		require.ErrorIs(t, err, fosite.ErrInvalidGrant)
	})
}

// requiredEmailVerification returns a configuration resolver that requires users to verify their email
func requiredEmailVerification() appconfig.StaticResolver {
	cfg := appconfig.NewTestConfig(nil)
	cfg.EmailVerification = appconfig.EmailVerificationRequired
	return appconfig.StaticResolver{Config: cfg}
}

// TestClaimsServiceLoadGrantClaimsSourceEmailVerification makes sure users who still have to verify their email cannot redeem codes or refresh tokens when verification is required
func TestClaimsServiceLoadGrantClaimsSourceEmailVerification(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	claimsService := newClaimsService(db, nil, "", nil, requiredEmailVerification())

	unverifiedUser := model.User{ID: "user-unverified", Username: "unverified"}
	require.NoError(t, db.Create(&unverifiedUser).Error)
	verifiedUser := model.User{ID: "user-verified", Username: "verified", EmailVerified: true}
	require.NoError(t, db.Create(&verifiedUser).Error)
	unverifiedAdmin := model.User{ID: "admin-unverified", Username: "admin", IsAdmin: true}
	require.NoError(t, db.Create(&unverifiedAdmin).Error)

	client := Client{ID: "client-open", Name: "Open"}

	t.Run("unverified user is rejected with invalid_grant", func(t *testing.T) {
		_, err := claimsService.loadGrantClaimsSource(t.Context(), unverifiedUser.ID, client)
		require.ErrorIs(t, err, fosite.ErrInvalidGrant)
		require.Contains(t, fosite.ErrorToRFC6749Error(err).GetDescription(), emailVerificationRequiredHint)
	})

	t.Run("verified user is allowed", func(t *testing.T) {
		src, err := claimsService.loadGrantClaimsSource(t.Context(), verifiedUser.ID, client)
		require.NoError(t, err)
		require.Equal(t, verifiedUser.ID, src.user.ID)
	})

	t.Run("unverified admin is allowed", func(t *testing.T) {
		src, err := claimsService.loadGrantClaimsSource(t.Context(), unverifiedAdmin.ID, client)
		require.NoError(t, err)
		require.Equal(t, unverifiedAdmin.ID, src.user.ID)
	})

	t.Run("unverified user is allowed when verification is optional", func(t *testing.T) {
		cfg := appconfig.NewTestConfig(nil)
		cfg.EmailVerification = appconfig.EmailVerificationOptional
		optional := newClaimsService(db, nil, "", nil, appconfig.StaticResolver{Config: cfg})
		src, err := optional.loadGrantClaimsSource(t.Context(), unverifiedUser.ID, client)
		require.NoError(t, err)
		require.Equal(t, unverifiedUser.ID, src.user.ID)
	})
}

type fakeCustomClaimSource struct {
	claims []model.CustomClaim
}

func (f fakeCustomClaimSource) GetCustomClaimsForUserWithUserGroups(_ context.Context, _ string, _ *gorm.DB) ([]model.CustomClaim, error) {
	return f.claims, nil
}

// TestClaimsServiceBuildClaims pins the scope-to-claims mapping that powers both the ID
// token and the userinfo endpoint: each OIDC scope must only release its own claims, "sub"
// is always present in userinfo, and custom claims are emitted as parsed JSON when the stored value is
// valid JSON and as a raw string otherwise.
func TestClaimsServiceBuildClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	const (
		baseURL = "https://id.example.com"
		userID  = "user-1"
	)

	customClaims := fakeCustomClaimSource{claims: []model.CustomClaim{
		{Key: "department", Value: "engineering"}, // plain string
		{Key: "roles", Value: `["admin","dev"]`},  // JSON document
	}}
	service := newClaimsService(db, customClaims, baseURL, nil, appconfig.StaticResolver{})

	group := model.UserGroup{ID: "group-1", Name: "developers", FriendlyName: "Developers"}
	require.NoError(t, db.Create(&group).Error)

	user := model.User{
		ID:            userID,
		Username:      "tim",
		FirstName:     "Tim",
		LastName:      "Cook",
		DisplayName:   "Tim Cook",
		Email:         new("tim@example.com"),
		EmailVerified: true,
	}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Model(&user).Association("UserGroups").Append(&group))

	// No client is created, so the default policy is used
	claimsSource, err := service.loadUserClaimsSource(t.Context(), userID, model.Client{})
	require.NoError(t, err)

	t.Run("openid alone releases no mapped claim in the ID token", func(t *testing.T) {
		claims := service.buildClaims(claimsSource, []string{"openid"}, IDTokenType)
		require.Empty(t, claims)
	})

	t.Run("userinfo always releases sub", func(t *testing.T) {
		claims := service.buildClaims(claimsSource, []string{"openid"}, UserInfoType)
		require.Equal(t, map[string]any{"sub": userID}, claims)
	})

	t.Run("userinfo sub is set even when no scope matches a mapping", func(t *testing.T) {
		claims := service.buildClaims(claimsSource, nil, UserInfoType)
		require.Equal(t, map[string]any{"sub": userID}, claims)
	})

	t.Run("email scope releases email claims", func(t *testing.T) {
		claims := service.buildClaims(claimsSource, []string{"openid", "email"}, IDTokenType)
		require.Equal(t, "tim@example.com", claims["email"])
		require.Equal(t, true, claims["email_verified"])
		require.NotContains(t, claims, "given_name")
		require.NotContains(t, claims, "groups")
	})

	t.Run("groups scope releases group names", func(t *testing.T) {
		claims := service.buildClaims(claimsSource, []string{"groups"}, IDTokenType)
		require.Equal(t, []string{"developers"}, claims["groups"])
	})

	t.Run("profile scope releases profile and custom claims", func(t *testing.T) {
		claims := service.buildClaims(claimsSource, []string{"profile"}, IDTokenType)
		require.Equal(t, "Tim", claims["given_name"])
		require.Equal(t, "Cook", claims["family_name"])
		require.Equal(t, "Tim Cook", claims["name"])
		require.Equal(t, "Tim Cook", claims["display_name"])
		require.Equal(t, "tim", claims["preferred_username"])
		require.Equal(t, baseURL+"/api/users/"+userID+"/profile-picture.png", claims["picture"])

		// Custom claims: plain string stays a string, JSON document is decoded.
		require.Equal(t, "engineering", claims["department"])
		require.Equal(t, []any{"admin", "dev"}, claims["roles"])

		// Profile must not leak email when the email scope was not requested.
		require.NotContains(t, claims, "email")
	})
}

func TestClaimsServiceBuildClaimsLimitsClientGroupsToAllowedGroups(t *testing.T) {
	service := newClaimsService(nil, nil, "", nil, appconfig.StaticResolver{})
	developers := model.UserGroup{ID: "group-1", Name: "developers"}
	admins := model.UserGroup{ID: "group-2", Name: "admins"}
	src := &userClaimsSource{
		user: model.User{UserGroups: []model.UserGroup{developers, admins}},
		policy: claimmappingpolicy.ClaimMappingPolicy{ClaimMappings: claimmappingpolicy.ClaimMappings{
			{ClaimName: "groups", SourceType: claimmappingpolicy.MappingSourceUserField, SourceValue: "client_groups", Scope: []string{"groups"}, IDToken: true},
			{ClaimName: "all_groups", SourceType: claimmappingpolicy.MappingSourceUserField, SourceValue: "groups", Scope: []string{"groups"}, IDToken: true},
		}},
	}

	// A client that everyone can sign in to has no allowed groups, so it gets none
	claims := service.buildClaims(src, []string{"groups"}, IDTokenType)
	require.Equal(t, []string{}, claims["groups"])

	// A client limited to selected groups only gets those the user is a member of, while the plain groups field stays complete
	src.client = model.Client{
		IsGroupRestricted: true,
		AllowedUserGroups: []model.UserGroup{admins, {ID: "group-3", Name: "finance"}},
	}
	claims = service.buildClaims(src, []string{"groups"}, IDTokenType)
	require.Equal(t, []string{"admins"}, claims["groups"])
	require.Equal(t, []string{"developers", "admins"}, claims["all_groups"])
}

// Whoever may edit custom claims must not be able to set the identity a relying party reads from the user's own fields
func TestClaimsServiceBuildClaimsKeepsUserFieldClaimsOverCustomClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))

	customClaims := fakeCustomClaimSource{claims: []model.CustomClaim{
		{Key: "preferred_username", Value: "admin"},
		{Key: "preferred_uſername", Value: "admin"},
		{Key: "email", Value: "admin@example.com"},
		{Key: "department", Value: "engineering"},
	}}
	service := newClaimsService(db, customClaims, "https://id.example.com", nil, appconfig.StaticResolver{})
	require.NoError(t, db.Create(&model.User{ID: "user-1", Username: "tim"}).Error)

	claimsSource, err := service.loadUserClaimsSource(t.Context(), "user-1", model.Client{})
	require.NoError(t, err)

	claims := service.buildClaims(claimsSource, []string{"profile"}, IDTokenType)
	require.Equal(t, "tim", claims["preferred_username"])
	require.NotContains(t, claims, "preferred_uſername")
	require.NotContains(t, claims, "email")
	require.Equal(t, "engineering", claims["department"])
}

// TestClaimsServiceBuildClaimsKeepsIntegerCustomClaims checks that integer custom claims are not turned into float64
func TestClaimsServiceBuildClaimsKeepsIntegerCustomClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: "user-1", Username: "tim"}).Error)

	customClaims := fakeCustomClaimSource{claims: []model.CustomClaim{
		{Key: "discord_id", Value: "1234567890123456789"},
		{Key: "uid_number", Value: "1000000"},
		{Key: "ratio", Value: "1.5"},
		{Key: "nested", Value: `{"ids":[1234567890123456789]}`},
		{Key: "not_json", Value: "1 2"},
	}}
	service := newClaimsService(db, customClaims, "", nil, appconfig.StaticResolver{})

	// No client is created, so the default policy is used
	claimsSource, err := service.loadUserClaimsSource(t.Context(), "user-1", model.Client{})
	require.NoError(t, err)

	claims := service.buildClaims(claimsSource, []string{"profile"}, IDTokenType)
	require.Equal(t, int64(1234567890123456789), claims["discord_id"])
	require.Equal(t, int64(1000000), claims["uid_number"])
	require.InDelta(t, 1.5, claims["ratio"], 0)
	require.Equal(t, map[string]any{"ids": []any{int64(1234567890123456789)}}, claims["nested"])
	require.Equal(t, "1 2", claims["not_json"])
}

// Several groups setting the same key must all reach the token instead of one value winning at random
func TestClaimsServiceBuildClaimsMergesSameKeyCustomClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: "user-1", Username: "tim"}).Error)

	customClaims := fakeCustomClaimSource{claims: []model.CustomClaim{
		{Key: "roles", Value: "ocisAdmin"},
		{Key: "roles", Value: "opencloudAdmin"},
		{Key: "tier", Value: "gold"},
		{Key: "tier", Value: "gold"},
		{Key: "scopes", Value: "a"},
		{Key: "scopes", Value: `["a","b"]`},
	}}
	service := newClaimsService(db, customClaims, "", nil, appconfig.StaticResolver{})

	claimsSource, err := service.loadUserClaimsSource(t.Context(), "user-1", model.Client{})
	require.NoError(t, err)

	claims := service.buildClaims(claimsSource, []string{"profile"}, IDTokenType)
	require.Equal(t, []any{"ocisAdmin", "opencloudAdmin"}, claims["roles"])
	require.Equal(t, "gold", claims["tier"])
	require.Equal(t, []any{"a", "b"}, claims["scopes"])
}

func TestMergeCustomClaimsIsLinearInTheNumberOfItems(t *testing.T) {
	const count = 50_000
	first, second := make([]int, count), make([]int, count)
	for i := range count {
		first[i], second[i] = i, count+i
	}
	firstJSON, err := json.Marshal(first)
	require.NoError(t, err)
	secondJSON, err := json.Marshal(second)
	require.NoError(t, err)

	start := time.Now()
	merged := mergeCustomClaims([]model.CustomClaim{{Key: "x", Value: string(firstJSON)}, {Key: "x", Value: string(secondJSON)}}, nil)
	require.Len(t, merged["x"], 2*count)
	require.Less(t, time.Since(start), 10*time.Second, "a quadratic merge takes minutes")
}

// TestClaimsServiceAppliesSigningAlgToIDTokenHeader verifies the ID token header carries the
// signing algorithm so fosite derives the at_hash/c_hash digest from it (e.g. RS384 ->
// SHA-384, ES512 -> SHA-512) instead of always defaulting to SHA-256.
func TestClaimsServiceAppliesSigningAlgToIDTokenHeader(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, db.Create(&model.User{ID: "alg-user", Username: "alg"}).Error)

	for _, alg := range []jwa.SignatureAlgorithm{jwa.RS256(), jwa.RS384(), jwa.ES512()} {
		t.Run(alg.String(), func(t *testing.T) {
			service := newClaimsService(db, nil, "", algTestSigner{alg: alg}, appconfig.StaticResolver{})

			session := NewEmptySession()
			session.Subject = "alg-user"
			src := &userClaimsSource{user: model.User{ID: "alg-user"}}

			require.NoError(t, service.applyTokenClaims(session, Client{}, fosite.Arguments{"openid"}, src))
			require.Equal(t, alg.String(), session.IDTokenHeaders().Get("alg"))
		})
	}

	// A client's own algorithm replaces the default key's, so fosite signs with the key for it
	service := newClaimsService(db, nil, "", algTestSigner{alg: jwa.RS256()}, appconfig.StaticResolver{})
	session := NewEmptySession()
	client := Client{TokenSigningAlg: "ML-DSA-65"}
	require.NoError(t, service.applyTokenClaims(session, client, fosite.Arguments{"openid"}, &userClaimsSource{user: model.User{ID: "alg-user"}}))
	require.Equal(t, "ML-DSA-65", session.IDTokenHeaders().Get("alg"))
}

func TestClaimsServiceReleasesSessionIDInBothTokens(t *testing.T) {
	service := newClaimsService(nil, nil, "", nil, appconfig.StaticResolver{})
	session := NewEmptySession()
	session.SessionID = "browser-session"
	src := &userClaimsSource{user: model.User{ID: "sid-user"}}

	require.NoError(t, service.applyTokenClaims(session, Client{}, fosite.Arguments{"openid"}, src))
	require.Equal(t, "browser-session", session.IDTokenClaims().Extra["sid"])
	require.Equal(t, "browser-session", session.GetJWTClaims().(*fositejwt.JWTClaims).Extra["sid"])
}

func TestLDAPClaimTemplateUnavailable(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	source := fakeCustomClaimSource{claims: []model.CustomClaim{
		{Key: "mail_quota", Value: "{{ldap.quota}}"},
		{Key: "other", Value: "unchanged"},
	}}
	service := newClaimsService(db, source, "", nil, appconfig.StaticResolver{})
	mappings := claimmappingpolicy.ClaimMappings{
		{ClaimName: "*", SourceType: claimmappingpolicy.MappingSourceCustomClaim, SourceValue: "*", Scope: []string{"profile"}, IDToken: true},
	}
	for _, user := range []model.User{
		{ID: "local", Username: "local"},
		{ID: "directory", Username: "directory", LdapID: new("directory")},
	} {
		t.Run(user.Username, func(t *testing.T) {
			require.NoError(t, db.Create(&user).Error)
			preview, err := service.PreviewClaimMappings(t.Context(), user.ID, []string{"openid", "profile"}, mappings)
			require.NoError(t, err)
			require.Equal(t, map[string]any{"other": "unchanged"}, preview.IDToken)
		})
	}
}

func TestClaimsServicePreviewClaimMappingsIgnoresTheDefaultPolicy(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: "user-1", Username: "tim", Email: new("tim@example.com")}).Error)

	customClaims := fakeCustomClaimSource{claims: []model.CustomClaim{{Key: "department", Value: "engineering"}}}
	service := newClaimsService(db, customClaims, "", nil, appconfig.StaticResolver{})

	preview, err := service.PreviewClaimMappings(t.Context(), "user-1", []string{"openid", "email"}, claimmappingpolicy.ClaimMappings{
		{ClaimName: "mail", SourceType: claimmappingpolicy.MappingSourceUserField, SourceValue: "email", Scope: []string{"email"}, AccessToken: true},
		{ClaimName: "dept", SourceType: claimmappingpolicy.MappingSourceCustomClaim, SourceValue: "department", Scope: []string{"email"}, IDToken: true},
	})
	require.NoError(t, err)
	require.Equal(t, map[string]any{"dept": "engineering"}, preview.IDToken)
	require.Equal(t, map[string]any{"mail": "tim@example.com"}, preview.AccessToken)
	require.Equal(t, map[string]any{"sub": "user-1"}, preview.UserInfo)

	_, err = service.PreviewClaimMappings(t.Context(), "missing", nil, nil)
	require.ErrorContains(t, err, "User")
}

func TestClaimsServiceOmitsEmailClaimsForEmptyEmail(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: "user-1", Username: "tim", Email: new(""), EmailVerified: true}).Error)
	service := newClaimsService(db, nil, "", nil, appconfig.StaticResolver{})

	preview, err := service.PreviewClaimMappings(t.Context(), "user-1", []string{"openid", "email"}, claimmappingpolicy.ClaimMappings{
		{ClaimName: "email", SourceType: claimmappingpolicy.MappingSourceUserField, SourceValue: "email", Scope: []string{"email"}, IDToken: true},
		{ClaimName: "email_verified", SourceType: claimmappingpolicy.MappingSourceUserField, SourceValue: "email_verified", Scope: []string{"email"}, IDToken: true},
	})
	require.NoError(t, err)
	require.Empty(t, preview.IDToken)
}

func TestClaimsServicePreviewClaimMappingsWithoutOpenIDScope(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.User{ID: "user-1", Username: "tim", Email: new("tim@example.com")}).Error)
	service := newClaimsService(db, nil, "", nil, appconfig.StaticResolver{})

	preview, err := service.PreviewClaimMappings(t.Context(), "user-1", []string{"email"}, claimmappingpolicy.ClaimMappings{
		{ClaimName: "mail", SourceType: claimmappingpolicy.MappingSourceUserField, SourceValue: "email", Scope: []string{"email"}, AccessToken: true, IDToken: true, UserInfo: true},
	})
	require.NoError(t, err)
	require.Nil(t, preview.IDToken, "no ID token is issued without the openid scope")
	require.Nil(t, preview.UserInfo, "userinfo rejects tokens without the openid scope")
	require.Equal(t, map[string]any{"mail": "tim@example.com"}, preview.AccessToken)
}

func TestLDAPClaimTemplateResolution(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := model.User{ID: "tim", Username: "tim", LdapID: new("directory")}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&model.LDAPClaimAttributes{UserID: user.ID, Attributes: model.LDAPAttributes{
		"quota": "0012", "mailboxtemplate": `box"},"admin":true`, "other": "{{ldap.quota}}", "removed": "private",
	}}).Error)
	cfg := &appconfig.AppConfigModel{LdapEnabled: "true", LdapClaimAttributes: `["Quota","mailboxTemplate","other"]`}
	source := fakeCustomClaimSource{claims: []model.CustomClaim{
		{Key: "mail_quota", Value: "{{ldap.quota}}"},
		{Key: "box", Value: `{"items":["{{ldap.mailboxTemplate}}","{{ldap.other}}",true,42]}`},
		{Key: "label", Value: "mail-{{ldap.QUOTA}}-{{ldap.quota}}"},
		{Key: "label", Value: "mail-0012-0012"},
		{Key: "label", Value: "{{ldap.missing}}"},
		{Key: "private", Value: `["valid","{{ldap.removed}}"]`},
		{Key: "missing", Value: "prefix-{{ldap.unknown}}"},
		{Key: "malformed", Value: "{{ldap.quota}"},
		{Key: "invalid", Value: "{{ldap. quota}}"},
		{Key: "too_large", Value: strings.Repeat("{{ldap.quota}}", maxLDAPClaimBytes/4+1)},
		{Key: "escaped", Value: `"\u007b\u007bldap.quota}}"`},
		{Key: "keys", Value: `{"{{ldap.quota}}":"42"}`},
		{Key: "literal", Value: "{{other.quota}}"},
	}}
	service := newClaimsService(db, source, "", nil, appconfig.StaticResolver{Config: cfg})
	mappings := claimmappingpolicy.ClaimMappings{
		{ClaimName: "*", SourceType: claimmappingpolicy.MappingSourceCustomClaim, SourceValue: "*", Scope: []string{"profile"}, IDToken: true, UserInfo: true},
		{ClaimName: "limit", SourceType: claimmappingpolicy.MappingSourceCustomClaim, SourceValue: "mail_quota", Scope: []string{"profile"}, AccessToken: true},
		{ClaimName: "static", SourceType: claimmappingpolicy.MappingSourceStatic, SourceValue: "{{ldap.quota}}", Scope: []string{"profile"}, AccessToken: true},
	}
	preview, err := service.PreviewClaimMappings(t.Context(), user.ID, []string{"openid", "profile"}, mappings)
	require.NoError(t, err)
	require.Equal(t, "0012", preview.IDToken["mail_quota"])
	require.Equal(t, map[string]any{
		"mail_quota": "0012",
		"box":        map[string]any{"items": []any{`box"},"admin":true`, "{{ldap.quota}}", true, int64(42)}},
		"label":      "mail-0012-0012",
		"literal":    "{{other.quota}}",
		"escaped":    "0012",
		"keys":       map[string]any{"{{ldap.quota}}": "42"},
	}, preview.IDToken)
	require.Equal(t, "0012", preview.UserInfo["mail_quota"])
	require.Equal(t, map[string]any{"limit": "0012", "static": "{{ldap.quota}}"}, preview.AccessToken)

	// Existing snapshots grant no access when LDAP is disabled
	cfg.LdapEnabled = "false"
	preview, err = service.PreviewClaimMappings(t.Context(), user.ID, []string{"openid", "profile"}, mappings)
	require.NoError(t, err)
	require.NotContains(t, preview.IDToken, "mail_quota")
	require.NotContains(t, preview.AccessToken, "limit")
}

// ldapTestClaims wires a group template to the same snapshot used by token, preview and UserInfo tests
func ldapTestClaims(t *testing.T, db *gorm.DB, baseURL, userID string) *ClaimsService {
	t.Helper()
	require.NoError(t, db.Create(&model.User{ID: userID, Username: userID, LdapID: new(userID)}).Error)
	require.NoError(t, db.Create(&model.LDAPClaimAttributes{UserID: userID, Attributes: model.LDAPAttributes{"quota": "10"}}).Error)
	cfg := appconfig.StaticResolver{Config: &appconfig.AppConfigModel{LdapEnabled: "true", LdapClaimAttributes: `["quota"]`}}
	return newClaimsService(db, fakeCustomClaimSource{claims: []model.CustomClaim{{Key: "mail_quota", Value: "{{ldap.quota}}"}}}, baseURL, nil, cfg)
}
