package auditlogs

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type signInLocationResolver struct{}

func (signInLocationResolver) GetLocationByIP(context.Context, string) (string, string, error) {
	return "Switzerland", "Zurich", nil
}

func TestSignInBrowserRecognition(t *testing.T) {
	for _, tt := range []struct {
		name          string
		ip            string
		agent         string
		cookie        string
		otherUser     bool
		previousEvent Event
		wantNotify    bool
	}{
		{name: "cookie recognizes changed IPv6 prefix and browser version", ip: "2001:db8:2::1", agent: "browser/2", cookie: "known"},
		{name: "missing cookie falls back to exact IP and agent", ip: "2001:db8:1::1", agent: "browser/1"},
		{name: "unknown cookie falls back to exact IP and agent", ip: "2001:db8:1::1", agent: "browser/1", cookie: "forged"},
		{name: "same IPv6 subnet is not an exact match", ip: "2001:db8:1::2", agent: "browser/1", wantNotify: true},
		{name: "same IP with changed agent is unknown", ip: "2001:db8:1::1", agent: "browser/2", wantNotify: true},
		{name: "forged cookie does not suppress notification", ip: "192.0.2.1", agent: "browser/1", cookie: "forged", wantNotify: true},
		{name: "cookie and history are scoped to user", ip: "2001:db8:1::1", agent: "browser/1", cookie: "known", otherUser: true, wantNotify: true},
		{name: "unrelated audit event does not establish familiarity", ip: "2001:db8:1::1", agent: "browser/1", previousEvent: EventClientAuthorization, wantNotify: true},
		{name: "login code history establishes familiarity", ip: "2001:db8:1::1", agent: "browser/1", previousEvent: EventOneTimeAccessTokenSignIn},
		{name: "QR login history establishes familiarity", ip: "2001:db8:1::1", agent: "browser/1", previousEvent: EventRemoteSignIn},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
			user := model.User{ID: "user", Username: "user"}
			testutils.CreateUser(t, db, &user)
			historyUserID := user.ID
			if tt.otherUser {
				other := model.User{ID: "other", Username: "other"}
				require.NoError(t, db.Create(&other).Error)
				historyUserID = other.ID
			}
			event := tt.previousEvent
			if event == "" {
				event = EventSignIn
			}
			_, created := s.Create(t.Context(), event, "2001:db8:1::1", "browser/1", historyUserID, Data{}, db)
			require.True(t, created)
			s.browserTokens = browserTokenStub{userID: historyUserID}

			result := s.CreateSignIn(t.Context(), EventSignIn, tt.ip, tt.agent, user.ID, tt.cookie, db)
			require.True(t, result.Created)
			require.Equal(t, tt.wantNotify, result.Notify)

			require.Equal(t, "renewed:"+user.ID, result.KnownBrowserToken)
			require.Equal(t, tt.ip, *result.AuditLog.IpAddress)
			require.Equal(t, tt.agent, result.AuditLog.UserAgent)
		})
	}
}

func TestSignInWithoutAddress(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	user := model.User{ID: "user", Username: "user"}
	testutils.CreateUser(t, db, &user)
	first := s.CreateSignIn(t.Context(), EventSignIn, "", "browser", user.ID, "", db)
	require.True(t, first.Notify)
	require.Nil(t, first.AuditLog.IpAddress)
	second := s.CreateSignIn(t.Context(), EventSignIn, "", "browser", user.ID, "", db)
	require.False(t, second.Notify)
}

// A misconfigured trusted platform header can hold something else than an IP address, which must neither fail the login's transaction nor hide the notification
func TestSignInWithInvalidAddress(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
		user := model.User{Username: "user"}
		testutils.CreateUser(t, db, &user)

		tx := db.Begin()
		require.NoError(t, tx.Error)
		first := s.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1, 192.0.2.2", "browser", user.ID, "", tx)
		second := s.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1, 192.0.2.2", "browser", user.ID, "", tx)
		require.NoError(t, tx.Commit().Error)
		require.True(t, first.Created)
		require.True(t, first.Notify)
		require.False(t, second.Notify)
	})
}

func TestSignInWithOverlongUserAgent(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	user := model.User{ID: "user", Username: "user"}
	testutils.CreateUser(t, db, &user)
	agent := "Mozilla/5.0 " + strings.Repeat("a", 10_000)

	// The stored User-Agent is truncated and a repeated sign-in still matches it
	first := s.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1", agent, user.ID, "", db)
	require.True(t, first.Notify)
	require.Equal(t, utils.TruncateUserAgent(agent), first.AuditLog.UserAgent)
	require.Len(t, first.AuditLog.UserAgent, 512)
	second := s.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1", agent, user.ID, "", db)
	require.False(t, second.Notify)
}

func TestSignInAuditRollsBackWithLogin(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	user := model.User{ID: "user", Username: "user"}
	testutils.CreateUser(t, db, &user)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	result := s.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1", "browser", user.ID, "", tx)
	require.True(t, result.Created)
	require.True(t, result.Notify)
	require.NoError(t, tx.Rollback().Error)
	var count int64
	require.NoError(t, db.Model(&AuditLog{}).Count(&count).Error)
	require.Zero(t, count)
}

type notificationConfig struct{ config *appconfig.AppConfigModel }

func (c notificationConfig) GetConfig(context.Context) (*appconfig.AppConfigModel, error) {
	return c.config, nil
}

type loginNotification struct{ name, recipient, ip, device, method string }
type loginNotificationSender struct{ sent chan loginNotification }

func (s loginNotificationSender) SendNewLogin(_ context.Context, _ *appconfig.AppConfigModel, name, email string, _ *string, ip, _, _, device, method string, _ time.Time) error {
	s.sent <- loginNotification{name: name, recipient: email, ip: ip, device: device, method: method}
	return nil
}

func TestSignInNotificationsForEveryMethod(t *testing.T) {
	for _, tt := range []struct {
		event  Event
		method string
	}{
		{EventSignIn, "sign_in_method_passkey"},
		{EventOneTimeAccessTokenSignIn, "sign_in_method_one_time_code"},
		{EventRemoteSignIn, "sign_in_method_another_device"},
	} {
		t.Run(tt.method, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			email := "user@example.test"
			user := model.User{ID: "user", Username: "user", FirstName: "Tim", Email: &email}
			testutils.CreateUser(t, db, &user)
			sender := loginNotificationSender{sent: make(chan loginNotification, 1)}
			config := &appconfig.AppConfigModel{SmtpEnabled: "true"}
			service := newService(db, sender, signInLocationResolver{}, notificationConfig{config}, browserTokenStub{})

			// Each successful sign-in method delivers a notification for an unfamiliar browser
			result := service.CreateSignIn(t.Context(), tt.event, "192.0.2.1", "browser", user.ID, "", db)
			require.True(t, result.Created)
			require.True(t, result.Notify)
			service.SendSignInNotification(t.Context(), result)
			select {
			case sent := <-sender.sent:
				require.Equal(t, loginNotification{name: user.FullName(), recipient: email, ip: "192.0.2.1", device: "browser", method: tt.method}, sent)
			case <-time.After(5 * time.Second):
				t.Fatal("sign-in notification was not delivered")
			}
		})
	}
}

func TestSignInNotificationsToAnUnconfirmedAddressAreLimited(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := model.User{Username: "user", Email: new("stranger@example.test"), EmailUnconfirmed: true}
	testutils.CreateUser(t, db, &user)
	sender := loginNotificationSender{sent: make(chan loginNotification, 2*maxHourlyUnconfirmedNotifications)}
	var module *Module
	testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		var err error
		module, err = New(t.Context(), Dependencies{
			DB: db, Actors: h, EnvConfig: &common.EnvConfigSchema{}, AppURL: testAppURL, InternalTokenKeys: internaltoken.NewKeysFromSecret([]byte(testInternalTokenSecret)), CleanupDisabled: true,
			EmailSender: sender, IPLocator: signInLocationResolver{}, AppConfig: notificationConfig{&appconfig.AppConfigModel{SmtpEnabled: "true"}},
		})
		require.NoError(t, err)
	})

	signIn := func(attempt int) {
		result := module.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1", "browser "+strconv.Itoa(attempt), user.ID, "", db)
		module.SendSignInNotification(t.Context(), result)
		require.NoError(t, background.Wait(t.Context()))
	}

	// Signing in with a known browser sends no email, so it must not use up the limit
	for range maxHourlyUnconfirmedNotifications {
		signIn(0)
	}
	require.Len(t, sender.sent, 1)

	for attempt := range maxHourlyUnconfirmedNotifications + 2 {
		signIn(attempt)
	}
	require.Len(t, sender.sent, maxHourlyUnconfirmedNotifications)

	// An address that is known to be the user's gets every notification
	require.NoError(t, db.Model(&user).Update("email_unconfirmed", false).Error)
	signIn(100)
	require.Len(t, sender.sent, maxHourlyUnconfirmedNotifications+1)
}

func TestSignInNotificationToAnUnconfirmedAddressCarriesNoChosenText(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := model.User{Username: "user", FirstName: "Open evil.example", Email: new("stranger@example.test"), EmailUnconfirmed: true}
	testutils.CreateUser(t, db, &user)
	sender := loginNotificationSender{sent: make(chan loginNotification, 1)}
	var module *Module
	testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		var err error
		module, err = New(t.Context(), Dependencies{
			DB: db, Actors: h, EnvConfig: &common.EnvConfigSchema{}, AppURL: testAppURL, InternalTokenKeys: internaltoken.NewKeysFromSecret([]byte(testInternalTokenSecret)), CleanupDisabled: true,
			EmailSender: sender, IPLocator: signInLocationResolver{}, AppConfig: notificationConfig{&appconfig.AppConfigModel{SmtpEnabled: "true"}},
		})
		require.NoError(t, err)
	})

	result := module.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1", "Unlock your account at evil.example/1 Mozilla/5.0 (Windows NT 10.0)", user.ID, "", db)
	module.SendSignInNotification(t.Context(), result)
	require.NoError(t, background.Wait(t.Context()))
	require.Equal(t, loginNotification{recipient: "stranger@example.test", ip: "192.0.2.1", device: "Windows", method: "sign_in_method_passkey"}, <-sender.sent)
}

// browserTokenStub exercises sign-in decisions while JWT validation is covered by the token service tests
type browserTokenStub struct {
	userID  string
	signErr error
}

func (s browserTokenStub) generate(userID string, _ time.Duration) (string, error) {
	if s.signErr != nil {
		return "", s.signErr
	}
	return "renewed:" + userID, nil
}

func (s browserTokenStub) verify(token, userID string) error {
	if token == "renewed:"+userID || (token == "known" && userID == s.userID) {
		return nil
	}
	return errors.New("invalid browser token")
}

func TestSignInBrowserSigningFailurePreservesLogin(t *testing.T) {
	for _, token := range []string{"", "invalid-token", "known"} {
		t.Run(token, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{
				userID: "user", signErr: errors.New("signing failed"),
			})
			user := model.User{ID: "user", Username: "user"}
			testutils.CreateUser(t, db, &user)
			tx := db.Begin()
			require.NoError(t, tx.Error)
			result := s.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1", "browser", user.ID, token, tx)
			require.NoError(t, tx.Commit().Error)
			require.True(t, result.Created)
			require.Equal(t, token, result.KnownBrowserToken)
			require.Equal(t, token != "known", result.Notify)
			require.NoError(t, db.First(&AuditLog{}, "id = ?", result.AuditLog.ID).Error)
		})
	}
}

func TestSignInNotificationPreferences(t *testing.T) {
	for _, event := range []Event{EventSignIn, EventOneTimeAccessTokenSignIn, EventRemoteSignIn} {
		for _, tt := range []struct {
			preference   string
			knownHistory bool
			wantNotify   bool
		}{
			{model.SignInNotificationsDisabled, false, false},
			{model.SignInNotificationsDisabled, true, false},
			{model.SignInNotificationsAlways, false, true},
			{model.SignInNotificationsAlways, true, true},
			{model.SignInNotificationsUnrecognizedBrowser, false, false},
			{model.SignInNotificationsUnrecognizedBrowser, true, false},
		} {
			t.Run(string(event)+"/"+tt.preference+"/"+strconv.FormatBool(tt.knownHistory), func(t *testing.T) {
				db := testutils.NewDatabaseForTest(t)
				// A nil token service proves that only notifications for unrecognized browsers verify or issue browser tokens
				s := newService(db, nil, signInLocationResolver{}, nil, nil)
				if tt.preference == model.SignInNotificationsUnrecognizedBrowser {
					s.browserTokens = browserTokenStub{userID: "user"}
				}
				user := model.User{ID: "user", Username: "user"}
				require.NoError(t, db.Create(&user).Error)
				require.NoError(t, db.Create(&model.UserPreference{UserID: user.ID, SignInNotifications: tt.preference}).Error)
				if tt.knownHistory {
					_, created := s.Create(t.Context(), EventSignIn, "192.0.2.1", "browser", user.ID, Data{}, db)
					require.True(t, created)
				}
				result := s.CreateSignIn(t.Context(), event, "192.0.2.1", "browser", user.ID, "known", db)
				require.True(t, result.Created)
				require.Equal(t, tt.wantNotify, result.Notify)
				if tt.preference == model.SignInNotificationsUnrecognizedBrowser {
					require.Equal(t, "renewed:user", result.KnownBrowserToken)
				} else {
					require.Empty(t, result.KnownBrowserToken)
				}
			})
		}
	}
}

func TestSignInFlagsNewBrowser(t *testing.T) {
	const firefoxOld = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14.5; rv:130.0) Gecko/20100101 Firefox/130.0"
	const firefoxNew = "Mozilla/5.0 (Macintosh; Intel Mac OS X 15.1; rv:144.0) Gecko/20100101 Firefox/144.0"
	const chrome = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

	for _, tt := range []struct {
		name     string
		previous []AuditLog
		agent    string
		want     bool
	}{
		{name: "first sign-in of the account", agent: chrome},
		{name: "updated version of a known browser", previous: []AuditLog{{Event: EventSignIn, UserAgent: firefoxOld}}, agent: firefoxNew},
		{name: "another browser", previous: []AuditLog{{Event: EventSignIn, UserAgent: firefoxOld}}, agent: chrome, want: true},
		{name: "login code history counts", previous: []AuditLog{{Event: EventOneTimeAccessTokenSignIn, UserAgent: chrome}}, agent: chrome},
		{name: "events that are not sign-ins don't count", previous: []AuditLog{{Event: EventPasskeyAdded, UserAgent: firefoxOld}}, agent: chrome},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
			user := model.User{ID: "user", Username: "user"}
			testutils.CreateUser(t, db, &user)
			for _, entry := range tt.previous {
				_, created := s.Create(t.Context(), entry.Event, "192.0.2.1", entry.UserAgent, user.ID, Data{}, db)
				require.True(t, created)
			}

			result := s.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1", tt.agent, user.ID, "", db)
			require.True(t, result.Created)
			require.Equal(t, tt.want, result.AuditLog.Data["newBrowser"] == "true")
		})
	}
}

func TestSignInComparesOnlyRecentBrowsers(t *testing.T) {
	const firefox = "Mozilla/5.0 (Macintosh; Intel Mac OS X 15.1; rv:144.0) Gecko/20100101 Firefox/144.0"

	db := testutils.NewDatabaseForTest(t)
	s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	user := model.User{ID: "user", Username: "user"}
	testutils.CreateUser(t, db, &user)

	// Firefox was used before as many other browsers as the comparison covers
	entry, created := s.Create(t.Context(), EventSignIn, "192.0.2.1", firefox, user.ID, Data{}, db)
	require.True(t, created)
	require.NoError(t, db.Model(&AuditLog{}).Where("id = ?", entry.ID).Update("created_at", datatype.DateTime(time.Now().Add(-time.Hour))).Error)
	for i := range maxComparedBrowsers {
		_, created := s.Create(t.Context(), EventSignIn, "192.0.2.1", "browser/"+strconv.Itoa(i), user.ID, Data{}, db)
		require.True(t, created)
	}

	result := s.CreateSignIn(t.Context(), EventSignIn, "192.0.2.1", firefox, user.ID, "", db)
	require.True(t, result.Created)
	require.Equal(t, "true", result.AuditLog.Data["newBrowser"])
}
