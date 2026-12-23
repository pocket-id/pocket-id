package authz

import (
	"strings"
	"testing"

	"github.com/pocket-id/fosite/v2"
	"github.com/stretchr/testify/require"
)

func TestCatalogInvariants(t *testing.T) {
	// Scope keys end up in API key records and OAuth tokens, so they must be valid scope tokens that never collide with the identity scopes
	reserved := []string{"openid", "profile", "email", "email_verified", "groups", "offline_access"}

	seen := make(map[Scope]struct{}, len(catalog))
	for _, entry := range catalog {
		t.Run(string(entry.scope), func(t *testing.T) {
			require.True(t, fosite.IsValidScopeToken(string(entry.scope)), "scope must be a valid RFC 6749 scope token")
			require.NotContains(t, reserved, strings.ToLower(string(entry.scope)))

			_, duplicate := seen[entry.scope]
			require.False(t, duplicate, "scope is listed twice")
			seen[entry.scope] = struct{}{}

			require.Contains(t, []Category{CategoryAccount, CategoryAdmin}, entry.category)
			require.NotZero(t, entry.grantableTo, "a scope nobody can hold can never pass a route")

			// Account scopes are named after the account and admin scopes after a resource, so the prefix alone tells callers what they reach
			require.Equal(t, entry.category == CategoryAccount, strings.HasPrefix(string(entry.scope), "account:"))
		})
	}
	require.Len(t, definitions, len(catalog))
}

func TestClientCredentialsHoldOnlyAdminScopes(t *testing.T) {
	// A client acting as itself has no account, so account scopes stay out of its reach
	for _, entry := range catalog {
		require.Equal(t, entry.category == CategoryAdmin, entry.scope.GrantableTo(KindOAuthClient), entry.scope)
	}
}

func TestUserScopes(t *testing.T) {
	t.Run("admins hold every scope their credential kind allows", func(t *testing.T) {
		scopes := UserScopes(true, KindSession)
		require.Len(t, scopes, len(catalog))
	})

	t.Run("regular users hold only account scopes", func(t *testing.T) {
		scopes := UserScopes(false, KindSession)
		for _, entry := range catalog {
			require.Equal(t, entry.category == CategoryAccount, scopes.Has(entry.scope), entry.scope)
		}
	})

	t.Run("API keys never hold session-only scopes, even for admins", func(t *testing.T) {
		scopes := UserScopes(true, KindAPIKey)
		require.True(t, scopes.Has(UsersWrite))
		require.True(t, scopes.Has(AccountAPIKeys))
		require.False(t, scopes.Has(AccountSession))
		require.False(t, scopes.Has(AccountPasskeysEnroll))
		require.False(t, scopes.Has(AccountAPIKeysCreate))
	})
}

func TestPrincipalRestrictUnverified(t *testing.T) {
	t.Run("keeps only the scopes needed to verify the email and withholds the rest", func(t *testing.T) {
		principal := &Principal{Kind: KindSession, Scopes: UserScopes(false, KindSession)}
		principal.RestrictUnverified()

		require.Equal(t, NewScopeSet(AccountRead, AccountWrite, AccountPasskeys, AccountPasskeysEnroll, AccountSession), principal.Scopes)
		require.Equal(t, NewScopeSet(AccountAPIKeys, AccountApps, AccountAuditLogs, AccountAuthorize, AccountAPIKeysCreate), principal.WithheldUntilVerified)
	})

	t.Run("never adds scopes the credential kind cannot hold", func(t *testing.T) {
		principal := &Principal{Kind: KindAPIKey, Scopes: UserScopes(false, KindAPIKey)}
		principal.RestrictUnverified()

		require.Equal(t, NewScopeSet(AccountRead, AccountWrite, AccountPasskeys), principal.Scopes)
		require.False(t, principal.WithheldUntilVerified.Has(AccountAuthorize))
	})

	t.Run("withholds admin scopes", func(t *testing.T) {
		principal := &Principal{Kind: KindSession, Scopes: UserScopes(true, KindSession)}
		principal.RestrictUnverified()

		for _, entry := range catalog {
			if entry.category == CategoryAdmin {
				require.False(t, principal.Scopes.Has(entry.scope), entry.scope)
				require.True(t, principal.WithheldUntilVerified.Has(entry.scope), entry.scope)
			}
		}
	})
}

func TestUnknownScope(t *testing.T) {
	unknown := Scope("unknown:scope")
	require.False(t, unknown.Known())
	require.False(t, unknown.GrantableTo(KindSession))
	require.True(t, UsersRead.Known())
}
