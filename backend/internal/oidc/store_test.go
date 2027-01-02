package oidc

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/pocket-id/fosite/v2"
	fositejwt "github.com/pocket-id/fosite/v2/token/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestStoreGetClientRefusesDisabledClient(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	store := NewStore(db, nil)
	require.NoError(t, db.Create(&model.Client{ID: "disabled-client", Name: "Disabled", Disabled: true}).Error)

	_, err := store.GetClient(t.Context(), "disabled-client")
	require.True(t, apperror.IsCode(err, apperror.CodeClientDisabled), "expected a disabled client error, got %v", err)
	require.ErrorIs(t, err, fosite.ErrInvalidClient, "Fosite would otherwise ask the client to try again later")
}

// TestStoreGetPARSessionIsSingleUse verifies that a pushed-authorization request_uri can be
// consumed only once (RFC 9126 §4). The consumption (read + invalidate) must be atomic so
// two concurrent /authorize requests cannot both resolve the same request_uri; the store
// enforces this with a conditional UPDATE, so the second GetPARSession returns ErrNotFound.
func TestStoreGetPARSessionIsSingleUse(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	store := NewStore(db, nil)

	const (
		clientID   = "par-client"
		requestURI = "urn:ietf:params:oauth:request_uri:single-use-test"
	)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "PAR Client"}).Error)

	session := NewEmptySession()
	session.SetExpiresAt(fosite.PushedAuthorizeRequestContext, time.Now().UTC().Add(time.Minute))
	redirectURI, err := url.Parse("https://rp.example.com/callback")
	require.NoError(t, err)

	request := &fosite.AuthorizeRequest{
		ID:             "par-request",
		RequestedAt:    time.Now().UTC(),
		Client:         Client{Client: model.Client{ID: clientID}},
		RequestedScope: fosite.Arguments{"openid"},
		Form:           url.Values{},
		Session:        session,
		RedirectURI:    redirectURI,
		ResponseTypes:  fosite.Arguments{"code"},
		State:          "state-value",
	}
	require.NoError(t, store.CreatePARSession(t.Context(), requestURI, request))

	// First consumption resolves the stored request.
	first, err := store.GetPARSession(t.Context(), requestURI)
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Equal(t, clientID, first.GetClient().GetID())

	// A second consumption is rejected: the request_uri is single-use.
	_, err = store.GetPARSession(t.Context(), requestURI)
	require.ErrorIs(t, err, fosite.ErrNotFound)
}

// TestStoreInvalidateAuthorizeCodeSessionIsAtomic verifies that an authorization code can
// be invalidated only once (RFC 6749 §4.1.2). Invalidation is a conditional UPDATE guarded
// on active = true, so a second concurrent token request that already read the code as
// active fails closed (ErrNotFound) instead of minting a second token set from one code.
func TestStoreInvalidateAuthorizeCodeSessionIsAtomic(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	store := NewStore(db, nil)

	const (
		clientID  = "code-client"
		code      = "auth-code-single-use"
		signature = "auth-code-single-use-signature"
	)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Code Client"}).Error)

	session := NewEmptySession()
	session.SetExpiresAt(fosite.AuthorizeCode, time.Now().UTC().Add(time.Minute))
	request := &fosite.Request{
		ID:             "code-request",
		RequestedAt:    time.Now().UTC(),
		Client:         Client{Client: model.Client{ID: clientID}},
		RequestedScope: fosite.Arguments{"openid"},
		Form:           url.Values{},
		Session:        session,
	}
	require.NoError(t, store.CreateAuthorizeCodeSession(t.Context(), signature, request))

	// First invalidation wins.
	require.NoError(t, store.InvalidateAuthorizeCodeSession(t.Context(), code, signature))

	// A second invalidation of the now-inactive code fails closed: a racing token request
	// cannot proceed to issue a second set of tokens from the same code, and fosite learns that the code was used twice.
	require.ErrorIs(t, store.InvalidateAuthorizeCodeSession(t.Context(), code, signature), fosite.ErrInvalidatedAuthorizeCode)

	// Reads of the consumed code report it as invalidated so fosite triggers reuse handling.
	_, err := store.GetAuthorizeCodeSession(t.Context(), code, signature, nil)
	require.ErrorIs(t, err, fosite.ErrInvalidatedAuthorizeCode)
}

func TestStoreRevokeSessionsByIDTokenHintRevokesMatchingFositeSessions(t *testing.T) {
	testutils.ForEachDatabase(t, testRevokeSessionsByIDTokenHintRevokesMatchingFositeSessions)
}

func testRevokeSessionsByIDTokenHintRevokesMatchingFositeSessions(t *testing.T, db *gorm.DB) {
	store := NewStore(db, nil)

	const (
		userID          = "test-user-123"
		clientID        = "test-client-456"
		otherClientID   = "other-client-789"
		idTokenJTI      = "matching-id-token-jti"
		otherIDTokenJTI = "other-id-token-jti"
	)

	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   otherClientID,
		Name: "Other Client",
	}).Error)

	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "matching-refresh", "matching-access", newTestRequester("matching-request", clientID, userID, idTokenJTI)))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "matching-access", newTestRequester("matching-request", clientID, userID, idTokenJTI)))
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "same-client-different-session", "same-client-different-access", newTestRequester("same-client-request", clientID, userID, otherIDTokenJTI)))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "same-client-different-access", newTestRequester("same-client-request", clientID, userID, otherIDTokenJTI)))
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "other-client-same-jti", "other-client-access", newTestRequester("other-client-request", otherClientID, userID, idTokenJTI)))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "other-client-access", newTestRequester("other-client-request", otherClientID, userID, idTokenJTI)))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "matching-access-only", newTestRequester("matching-access-only-request", clientID, userID, idTokenJTI)))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "other-access-only", newTestRequester("other-access-only-request", clientID, userID, otherIDTokenJTI)))

	queryCount := 0
	const queryCounterCallback = "test:count_session_revocation_queries"
	require.NoError(t, db.Callback().Query().Before("gorm:query").Register(queryCounterCallback, func(*gorm.DB) {
		queryCount++
	}))

	require.NoError(t, store.RevokeSessionsByIDTokenHint(t.Context(), userID, clientID, idTokenJTI))
	assert.Equal(t, 1, queryCount)
	require.NoError(t, db.Callback().Query().Remove(queryCounterCallback))

	var sessions []OAuth2Session
	require.NoError(t, db.Order("key").Find(&sessions).Error)

	activeRefreshByKey := map[string]bool{}
	accessKeys := map[string]bool{}
	for _, session := range sessions {
		switch session.Kind {
		case sessionKindRefreshToken:
			activeRefreshByKey[session.Key] = session.Active
		case sessionKindAccessToken:
			accessKeys[session.Key] = true
		}
	}

	assert.False(t, activeRefreshByKey[sessionKey("matching-refresh")])
	assert.True(t, activeRefreshByKey[sessionKey("same-client-different-session")])
	assert.True(t, activeRefreshByKey[sessionKey("other-client-same-jti")])
	assert.False(t, accessKeys[sessionKey("matching-access")])
	assert.True(t, accessKeys[sessionKey("same-client-different-access")])
	assert.True(t, accessKeys[sessionKey("other-client-access")])
	assert.False(t, accessKeys[sessionKey("matching-access-only")])
	assert.True(t, accessKeys[sessionKey("other-access-only")])
}

func TestStoreRevokeSessionsByIDTokenHintSkipsSessionsWithoutMatchingJTI(t *testing.T) {
	testutils.ForEachDatabase(t, testRevokeSessionsByIDTokenHintSkipsSessionsWithoutMatchingJTI)
}

func testRevokeSessionsByIDTokenHintSkipsSessionsWithoutMatchingJTI(t *testing.T, db *gorm.DB) {
	store := NewStore(db, nil)

	const (
		userID        = "test-user-123"
		clientID      = "test-client-456"
		otherClientID = "other-client-789"
	)

	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   otherClientID,
		Name: "Other Client",
	}).Error)

	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "same-client-refresh", "same-client-access", newTestRequester("same-client-request", clientID, userID, "")))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "same-client-access", newTestRequester("same-client-request", clientID, userID, "")))
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "other-client-refresh", "other-client-access", newTestRequester("other-client-request", otherClientID, userID, "")))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "other-client-access", newTestRequester("other-client-request", otherClientID, userID, "")))

	require.NoError(t, store.RevokeSessionsByIDTokenHint(t.Context(), userID, clientID, "missing-from-stored-session"))
	require.NoError(t, store.RevokeSessionsByIDTokenHint(t.Context(), userID, clientID, ""))

	var sessions []OAuth2Session
	require.NoError(t, db.Order("key").Find(&sessions).Error)

	activeRefreshByKey := map[string]bool{}
	accessKeys := map[string]bool{}
	for _, session := range sessions {
		switch session.Kind {
		case sessionKindRefreshToken:
			activeRefreshByKey[session.Key] = session.Active
		case sessionKindAccessToken:
			accessKeys[session.Key] = true
		}
	}

	assert.True(t, activeRefreshByKey[sessionKey("same-client-refresh")])
	assert.True(t, activeRefreshByKey[sessionKey("other-client-refresh")])
	assert.True(t, accessKeys[sessionKey("same-client-access")])
	assert.True(t, accessKeys[sessionKey("other-client-access")])
}

func TestStoreRevokeRefreshTokenSkipsUnusableTokens(t *testing.T) {
	revocations := map[string]func(*Store) error{
		"RevokeRefreshToken": func(store *Store) error { return store.RevokeRefreshToken(t.Context(), "grant") },
		"revokeRequestIDs":   func(store *Store) error { return store.revokeRequestIDs(t.Context(), []string{"grant"}) },
	}
	for name, revoke := range revocations {
		t.Run(name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			store := NewStore(db, nil)
			require.NoError(t, db.Create(&model.Client{ID: "client", Name: "Client"}).Error)

			// The grant has a token rotated before the grace period, one rotated within it and the active one
			request := newTestRequester("grant", "client", "user", "jti")
			for _, signature := range []string{"spent", "in-grace", "active"} {
				require.NoError(t, store.CreateRefreshTokenSession(t.Context(), signature, "", request))
			}
			spentAt := datatype.DateTime(time.Now().UTC().Add(-refreshTokenGracePeriod - time.Second))
			require.NoError(t, db.Model(&OAuth2Session{}).Where("key = ?", sessionKey("spent")).Updates(map[string]any{"active": false, "rotated_at": spentAt}).Error)
			require.NoError(t, store.RotateRefreshToken(t.Context(), "grant", "in-grace"))

			require.NoError(t, revoke(store))

			// Usable tokens are revoked without a grace period, while the spent one is left untouched
			for _, signature := range []string{"in-grace", "active"} {
				session, err := store.getSession(t.Context(), sessionKindRefreshToken, sessionKey(signature))
				require.NoError(t, err)
				assert.False(t, session.Active)
				assert.Nil(t, session.RotatedAt)
				_, err = store.GetRefreshTokenSession(t.Context(), signature, nil)
				require.ErrorIs(t, err, fosite.ErrInactiveToken)
			}
			spent, err := store.getSession(t.Context(), sessionKindRefreshToken, sessionKey("spent"))
			require.NoError(t, err)
			require.NotNil(t, spent.RotatedAt)
			assert.Equal(t, spentAt.ToTime().Unix(), spent.RotatedAt.ToTime().Unix())
		})
	}
}

func TestStoreSignsIDTokensWithTheAlgorithmOfTheTokenRequest(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	store := NewStore(db, nil)
	require.NoError(t, db.Create(&model.Client{ID: "client", Name: "Client"}).Error)

	// The stored session has no header, so the ID token takes the algorithm from the token request
	approved := newTestRequester("grant", "client", "user", "jti")
	require.NoError(t, store.CreateOpenIDConnectSession(t.Context(), "code", approved))
	redeeming := newTestRequester("grant", "client", "user", "jti")
	redeeming.GetSession().(*Session).IDTokenHeaders().Add("alg", "RS256")

	request, err := store.GetOpenIDConnectSession(t.Context(), "code", redeeming)
	require.NoError(t, err)
	assert.Equal(t, "RS256", request.GetSession().(*Session).IDTokenHeaders().Get("alg"))
}

func newTestRequester(requestID, clientID, subject, idTokenJTI string) fosite.Requester {
	session := NewEmptySession()
	session.Subject = subject
	session.Claims = &fositejwt.IDTokenClaims{
		JTI:         idTokenJTI,
		RequestedAt: time.Now().UTC(),
		Extra:       map[string]any{},
	}

	return &fosite.Request{
		ID:          requestID,
		RequestedAt: time.Now().UTC(),
		Client: Client{
			Client: model.Client{
				ID: clientID,
			},
		},
		GrantedScope: fosite.Arguments{"openid"},
		Form:         map[string][]string{},
		Session:      session,
	}
}

func newBrowserSessionRequester(requestID, clientID, subject, sessionID string, scopes ...string) fosite.Requester {
	request := newTestRequester(requestID, clientID, subject, "").(*fosite.Request)
	request.Session.(*Session).SessionID = sessionID
	request.GrantedScope = append(request.GrantedScope, scopes...)
	return request
}

// On Postgres a revocation waits for a refresh that is committing, and must then also revoke the token that refresh stored
func TestRevokeRefreshTokenCatchesConcurrentRefresh(t *testing.T) {
	db := testutils.NewPostgresDatabaseForTest(t)
	store := NewStore(db, nil)

	// Column types such as DateTime pick their encoding from the configured provider
	previousProvider := common.EnvConfig.DbProvider
	common.EnvConfig.DbProvider = common.DbProviderPostgres
	t.Cleanup(func() {
		common.EnvConfig.DbProvider = previousProvider
	})

	const clientID = "test-client"
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: clientID}).Error)
	grant := newBrowserSessionRequester("grant", clientID, "test-user", "")
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "rotated", "", grant))

	// A refresh rotates the token and stores its successor without committing yet
	stored, commit, refreshed := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		refreshed <- store.Transaction(t.Context(), func(ctx context.Context) error {
			err := store.RotateRefreshToken(ctx, grant.GetID(), "rotated")
			if err != nil {
				return err
			}
			err = store.CreateRefreshTokenSession(ctx, "successor", "", grant)
			close(stored)
			<-commit
			return err
		})
	}()
	<-stored

	// The revocation starts meanwhile and has to wait for the row the refresh holds
	revoked := make(chan error, 1)
	go func() {
		revoked <- store.RevokeRefreshToken(t.Context(), grant.GetID())
	}()
	require.Eventually(t, func() bool {
		var waiting int64
		err := db.Raw(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting).Error
		return err == nil && waiting > 0
	}, 5*time.Second, 10*time.Millisecond)

	close(commit)
	require.NoError(t, <-refreshed)
	require.NoError(t, <-revoked)

	var active int64
	require.NoError(t, db.Model(&OAuth2Session{}).Where("kind = ? AND active = ?", sessionKindRefreshToken, true).Count(&active).Error)
	require.Zero(t, active)
}

// On Postgres a refresh locks its refresh token before its access token, so a sign-out that takes them the other way around ends in a deadlock
func TestEndBrowserSessionDuringRefresh(t *testing.T) {
	// Column types such as DateTime pick their encoding from the configured provider
	previousProvider := common.EnvConfig.DbProvider
	common.EnvConfig.DbProvider = common.DbProviderPostgres
	t.Cleanup(func() {
		common.EnvConfig.DbProvider = previousProvider
	})

	for name, scopes := range map[string][]string{"revoked grant": nil, "kept grant": {"offline_access"}} {
		t.Run(name, func(t *testing.T) {
			db := testutils.NewPostgresDatabaseForTest(t)
			store := NewStore(db, nil)
			require.NoError(t, db.Create(&model.Client{ID: "client", Name: "client"}).Error)
			grant := newBrowserSessionRequester("grant", "client", "user", "session", scopes...)
			require.NoError(t, store.CreateAccessTokenSession(t.Context(), "access", grant))
			require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "refresh", "access", grant))

			// A refresh has locked its refresh token when the session ends
			refresh := db.Begin()
			defer refresh.Rollback()
			require.NoError(t, refresh.Model(&OAuth2Session{}).Where("kind = ?", sessionKindRefreshToken).Update("access_token_key", sessionKey("access")).Error)
			ended := make(chan error, 1)
			go func() {
				_, err := EndBrowserSession(t.Context(), db, "user", "session", false)
				ended <- err
			}()
			require.Eventually(t, func() bool {
				var waiting int64
				err := db.Raw(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting).Error
				return err == nil && waiting > 0
			}, 5*time.Second, 10*time.Millisecond)

			// It then goes on to delete its access token
			require.NoError(t, refresh.Where("kind = ?", sessionKindAccessToken).Delete(&OAuth2Session{}).Error)
			require.NoError(t, refresh.Commit().Error)
			require.NoError(t, <-ended)
		})
	}
}

func TestEndBrowserSession(t *testing.T) {
	testutils.ForEachDatabase(t, testEndBrowserSession)
}

func testEndBrowserSession(t *testing.T, db *gorm.DB) {
	store := NewStore(db, nil)

	const (
		userID    = "test-user"
		sessionID = "ended-session"
	)
	for _, clientID := range []string{"client-a", "client-b", "client-c", "client-d"} {
		require.NoError(t, db.Create(&model.Client{ID: clientID, Name: clientID}).Error)
	}

	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "a-refresh", "a-access", newBrowserSessionRequester("a", "client-a", userID, sessionID)))
	require.NoError(t, store.CreateAccessTokenSession(t.Context(), "a-access", newBrowserSessionRequester("a", "client-a", userID, sessionID)))
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "b-refresh", "b-access", newBrowserSessionRequester("b", "client-b", userID, sessionID, "offline_access")))
	require.NoError(t, store.CreateAuthorizeCodeSession(t.Context(), "c-code", newBrowserSessionRequester("c", "client-c", userID, sessionID)))
	offlineCode := newBrowserSessionRequester("f", "client-b", userID, sessionID, "offline_access")
	require.NoError(t, store.CreateAuthorizeCodeSession(t.Context(), "f-code", offlineCode))
	require.NoError(t, store.CreateOpenIDConnectSession(t.Context(), "f-code", offlineCode))
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "other-session-refresh", "", newBrowserSessionRequester("d", "client-d", userID, "other-session")))
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "other-user-refresh", "", newBrowserSessionRequester("e", "client-d", "other-user", sessionID)))

	clientIDs, err := EndBrowserSession(t.Context(), db, userID, sessionID, false)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"client-a", "client-b", "client-c"}, clientIDs)

	var sessions []OAuth2Session
	require.NoError(t, db.Find(&sessions).Error)
	activeByKey := map[string]bool{}
	for _, session := range sessions {
		activeByKey[session.Key] = session.Active
	}
	assert.Equal(t, map[string]bool{
		sessionKey("a-refresh"):             false,
		sessionKey("b-refresh"):             true,
		sessionKey("c-code"):                false,
		sessionKey("f-code"):                true,
		sessionKey("other-session-refresh"): true,
		sessionKey("other-user-refresh"):    true,
	}, activeByKey, "the access token of the revoked grant is deleted and the offline_access grant is kept")

	kept, err := store.GetRefreshTokenSession(t.Context(), "b-refresh", nil)
	require.NoError(t, err)
	assert.Empty(t, kept.GetSession().(*Session).SessionID, "the kept grant no longer names the ended session")

	keptCode, err := store.GetAuthorizeCodeSession(t.Context(), "", "f-code", nil)
	require.NoError(t, err)
	keptOpenID, err := store.GetOpenIDConnectSession(t.Context(), "f-code", keptCode)
	require.NoError(t, err)
	assert.Empty(t, keptOpenID.GetSession().(*Session).SessionID, "the ID token the code still mints doesn't name the ended session")
}

// A grant keeps a row for each of its refresh tokens, so loading them all would let a client that refreshes a lot exhaust the memory
func TestEndingAGrantDoesNotLoadItsRows(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		const rows = 20
		store := NewStore(db, nil)
		require.NoError(t, db.Create(&model.Client{ID: "client", Name: "client"}).Error)
		for i := range rows {
			require.NoError(t, store.CreateRefreshTokenSession(t.Context(), strconv.Itoa(i), "", newBrowserSessionRequester("request", "client", "user", "session", "offline_access")))
		}

		var loaded int64
		require.NoError(t, db.Callback().Query().After("gorm:query").Register("test:count_loaded_rows", func(query *gorm.DB) {
			loaded += query.RowsAffected
		}))

		_, err := EndBrowserSession(t.Context(), db, "user", "session", false)
		require.NoError(t, err)
		require.NoError(t, RevokeUserGrants(t.Context(), db, "user"))
		assert.Less(t, loaded, int64(rows))
	})
}

func TestGrantSessions(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		store := NewStore(db, nil)
		for _, clientID := range []string{"client-a", "client-b"} {
			require.NoError(t, db.Create(&model.Client{ID: clientID, Name: clientID}).Error)
		}

		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "a-1", "", newBrowserSessionRequester("a-1", "client-a", "user-1", "session-1")))
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "a-1-rotated", "", newBrowserSessionRequester("a-1", "client-a", "user-1", "session-1")))
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "a-2", "", newBrowserSessionRequester("a-2", "client-a", "user-1", "session-2")))
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "b-device", "", newBrowserSessionRequester("b-device", "client-b", "user-1", "")))
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "b-other-user", "", newBrowserSessionRequester("b-other-user", "client-b", "user-2", "session-3")))

		// A change can concern more authorizations than one statement may bind parameters
		var userIDs, clientIDs []string
		for i := range 40_000 {
			userIDs = append(userIDs, "without-grant-"+strconv.Itoa(i))
			clientIDs = append(clientIDs, "client-a")
		}
		userIDs = append(userIDs, "user-1")
		clientIDs = append(clientIDs, "client-b")

		grantSessions, err := GrantSessions(t.Context(), db, userIDs, clientIDs)
		require.NoError(t, err)
		assert.ElementsMatch(t, []GrantSession{
			{UserID: "user-1", ClientID: "client-a", SessionID: "session-1"},
			{UserID: "user-1", ClientID: "client-a", SessionID: "session-2"},
		}, grantSessions)
	})
}

func TestRevokeUserGrants(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	store := NewStore(db, nil)
	for _, clientID := range []string{"client-a", "client-b"} {
		require.NoError(t, db.Create(&model.Client{ID: clientID, Name: clientID}).Error)
	}
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "a-refresh", "", newBrowserSessionRequester("a", "client-a", "user-1", "session-1")))
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "b-offline", "", newBrowserSessionRequester("b", "client-b", "user-1", "", "offline_access")))
	require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "other-user", "", newBrowserSessionRequester("c", "client-a", "user-2", "session-2")))
	require.NoError(t, store.CreateAuthorizeCodeSession(t.Context(), "unexchanged-code", newBrowserSessionRequester("d", "client-b", "user-1", "", "offline_access")))

	require.NoError(t, RevokeUserGrants(t.Context(), db, "user-1"))

	var sessions []OAuth2Session
	require.NoError(t, db.Find(&sessions).Error)
	activeByKey := map[string]bool{}
	for _, session := range sessions {
		activeByKey[session.Key] = session.Active
	}
	assert.Equal(t, map[string]bool{sessionKey("a-refresh"): false, sessionKey("b-offline"): false, sessionKey("other-user"): true, sessionKey("unexchanged-code"): false}, activeByKey)
}

func TestRevokeUserGrantsWithMoreGrantsThanBindParameters(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		store := NewStore(db, nil)
		require.NoError(t, db.Create(&model.Client{ID: "client-a", Name: "client-a"}).Error)
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "refresh", "", newBrowserSessionRequester("grant", "client-a", "user-1", "")))

		// Postgres binds at most 65535 parameters and SQLite 32766
		var session OAuth2Session
		require.NoError(t, db.First(&session).Error)
		sessions := make([]OAuth2Session, 66_000)
		for i := range sessions {
			sessions[i] = session
			sessions[i].ID = uuid.NewV4().String()
			sessions[i].Key = fmt.Sprintf("key-%d", i)
			sessions[i].RequestID = fmt.Sprintf("grant-%d", i)
		}
		require.NoError(t, db.CreateInBatches(sessions, 1000).Error)

		require.NoError(t, RevokeUserGrants(t.Context(), db, "user-1"))

		var active int64
		require.NoError(t, db.Model(&OAuth2Session{}).Where("active = ?", true).Count(&active).Error)
		assert.Zero(t, active)
	})
}

func TestRetireAudience(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		const (
			userID  = "00000000-0000-0000-0000-000000000001"
			retired = "https://old.example.com"
			kept    = "https://other.example.com"
		)
		store := NewStore(db, nil)
		require.NoError(t, db.Create(&model.User{ID: userID, Username: "user"}).Error)
		require.NoError(t, db.Create(&model.Client{ID: "client-a", Name: "client-a"}).Error)
		require.NoError(t, db.Create(&model.Client{ID: "client-b", Name: "client-b"}).Error)

		// One grant for the retired audience with a refresh and an access token, one for another audience
		retiredGrant := newBrowserSessionRequester("retired", "client-a", userID, "")
		retiredGrant.GrantAudience(retired)
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "retired-refresh", "retired-access", retiredGrant))
		require.NoError(t, store.CreateAccessTokenSession(t.Context(), "retired-access", retiredGrant))
		keptGrant := newBrowserSessionRequester("kept", "client-a", userID, "")
		keptGrant.GrantAudience(kept)
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "kept-refresh", "", keptGrant))

		consent := datatype.StringList{"openid", consentScopeKey(retired, "read"), consentAudienceKey(retired), consentScopeKey(kept, "read")}
		require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: "client-a", Scope: consent}).Error)
		require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: "client-b", Scope: datatype.StringList{consentAudienceKey(retired)}}).Error)

		// Moving the audience ends its grants and carries its consents over
		require.NoError(t, RetireAudience(t.Context(), db, retired, "https://new.example.com"))

		var sessions []OAuth2Session
		require.NoError(t, db.Find(&sessions).Error)
		activeByKey := map[string]bool{}
		for _, session := range sessions {
			activeByKey[session.Key] = session.Active
		}
		assert.Equal(t, map[string]bool{sessionKey("retired-refresh"): false, sessionKey("kept-refresh"): true}, activeByKey)

		var stored model.UserAuthorizedClient
		require.NoError(t, db.First(&stored, "user_id = ? AND client_id = ?", userID, "client-a").Error)
		assert.Equal(t, datatype.StringList{"openid", consentScopeKey("https://new.example.com", "read"), consentAudienceKey("https://new.example.com"), consentScopeKey(kept, "read")}, stored.Scope)

		// Retiring without a replacement drops the consents, and a consent given only for the audience goes entirely
		require.NoError(t, RetireAudience(t.Context(), db, "https://new.example.com", ""))
		require.NoError(t, db.First(&stored, "user_id = ? AND client_id = ?", userID, "client-a").Error)
		assert.Equal(t, datatype.StringList{"openid", consentScopeKey(kept, "read")}, stored.Scope)
		require.ErrorIs(t, db.First(&stored, "user_id = ? AND client_id = ?", userID, "client-b").Error, gorm.ErrRecordNotFound)
	})
}

// An ML-DSA signature is longer than a Postgres index entry may be, so the store must still keep and find its access token
func TestStoreKeepsAccessTokensWithLongSignatures(t *testing.T) {
	forEachTestDatabase(t, func(t *testing.T, db *gorm.DB) {
		store := NewStore(db, nil)
		require.NoError(t, db.Create(&model.Client{ID: "client-1", Name: "Client"}).Error)

		// The signature is random like a real one, because Postgres compresses a repetitive value below the limit
		raw := make([]byte, 4627)
		_, err := rand.Read(raw)
		require.NoError(t, err)
		signature := base64.RawURLEncoding.EncodeToString(raw)
		require.NoError(t, store.CreateAccessTokenSession(t.Context(), signature, newTestRequester("request-1", "client-1", "user-1", "")))
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "refresh-1", signature, newTestRequester("request-1", "client-1", "user-1", "")))
		_, err = store.GetAccessTokenSession(t.Context(), signature, nil)
		require.NoError(t, err)

		// Rotating the refresh token revokes the access token issued with it
		require.NoError(t, store.RotateRefreshToken(t.Context(), "request-1", "refresh-1"))
		_, err = store.GetAccessTokenSession(t.Context(), signature, nil)
		require.ErrorIs(t, err, fosite.ErrNotFound)
	})
}

func TestGetClientLoadsRegisteredClientOncePerRequest(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	store := NewStore(db, nil)
	require.NoError(t, db.Create(&model.Client{ID: "registered", Name: "old"}).Error)
	require.NoError(t, db.Create(&model.Client{ID: "https://example.com/client", Name: "old", ClientType: model.ClientTypeCIMD}).Error)

	ctx := withLoadedClients(t.Context())
	name := func(ctx context.Context, id string) string {
		client, err := store.GetClient(ctx, id)
		require.NoError(t, err)
		return client.(Client).Name
	}
	require.Equal(t, "old", name(ctx, "registered"))
	require.Equal(t, "old", name(ctx, "https://example.com/client"))
	require.NoError(t, db.Model(&model.Client{}).Where("1 = 1").Update("name", "new").Error)

	require.Equal(t, "old", name(ctx, "registered"))
	require.Equal(t, "new", name(ctx, "https://example.com/client"), "the document may have been refreshed during the request")
	require.Equal(t, "new", name(withLoadedClients(t.Context()), "registered"), "the next request")
}
