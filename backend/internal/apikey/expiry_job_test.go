package apikey

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type expiryJobTestConfig struct {
	config *appconfig.AppConfigModel
}

func (c expiryJobTestConfig) GetConfig(context.Context) (*appconfig.AppConfigModel, error) {
	return c.config, nil
}

type expiryJobTestSender struct {
	keyNames      []string
	fullNames     []string
	greetingNames []string
}

func (s *expiryJobTestSender) SendAPIKeyExpiringSoon(_ context.Context, _ *appconfig.AppConfigModel, fullName, _ string, _ *string, greetingName, apiKeyName string, _ time.Time) error {
	s.fullNames = append(s.fullNames, fullName)
	s.greetingNames = append(s.greetingNames, greetingName)
	s.keyNames = append(s.keyNames, apiKeyName)
	return nil
}

func TestModuleRegistersAPIKeyExpiryCronJob(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	config := expiryJobTestConfig{config: &appconfig.AppConfigModel{}}
	sender := &expiryJobTestSender{}

	testutils.NewActorHostForTest(t, func(t *testing.T, host *local.Host) {
		t.Helper()
		_, err := New(Dependencies{
			DB:          db,
			Actors:      host,
			AppConfig:   config,
			EmailSender: sender,
		})
		require.NoError(t, err)
	})
}

func TestAPIKeyExpiryCronJobNotifiesAndMarksExpiringKeys(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	userEmail := "expiry-job@example.com"
	user := model.User{
		Username:    "expiry-job-user",
		Email:       &userEmail,
		FirstName:   "Expiry",
		LastName:    "Job",
		DisplayName: "Expiry Job",
	}
	testutils.CreateUser(t, db, &user)

	now := time.Now()
	expiringKey := ApiKey{
		Name:      "Expiring",
		Key:       "expiring-hash",
		ExpiresAt: datatype.DateTime(now.Add(3 * 24 * time.Hour)),
		UserID:    user.ID,
	}
	laterKey := ApiKey{
		Name:      "Later",
		Key:       "later-hash",
		ExpiresAt: datatype.DateTime(now.Add(30 * 24 * time.Hour)),
		UserID:    user.ID,
	}
	require.NoError(t, db.Create(&expiringKey).Error)
	require.NoError(t, db.Create(&laterKey).Error)

	service := newService(db, "", nopAuditLogger{})
	config := expiryJobTestConfig{config: &appconfig.AppConfigModel{
		SmtpEnabled: "true",
	}}
	sender := &expiryJobTestSender{}

	cronActor, err := newExpiryJob(service, config, sender)
	require.NoError(t, err)
	require.Equal(t, "cronjob.ExpiredApiKeyEmailJob", cronActor.ActorType())

	job := &expiryJob{
		service:   service,
		appConfig: config,
		email:     sender,
	}
	require.NoError(t, job.checkAndNotifyExpiringAPIKeys(t.Context()))
	require.Equal(t, []string{"Expiring"}, sender.keyNames)

	require.NoError(t, db.First(&expiringKey, "id = ?", expiringKey.ID).Error)
	require.True(t, expiringKey.ExpirationEmailSent)
	require.NoError(t, db.First(&laterKey, "id = ?", laterKey.ID).Error)
	require.False(t, laterKey.ExpirationEmailSent)
}

func TestAPIKeyExpiryCronJobNotifiesAgainAfterRenewal(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	userEmail := "renewal@example.com"
	user := model.User{
		Username:    "renewal-user",
		Email:       &userEmail,
		FirstName:   "Renewal",
		LastName:    "User",
		DisplayName: "Renewal User",
	}
	testutils.CreateUser(t, db, &user)

	// The key already expired, and its owner was notified before that
	renewedKey := ApiKey{
		Name:                "Renewed",
		Key:                 "renewed-hash",
		ExpiresAt:           datatype.DateTime(time.Now().Add(-time.Hour)),
		ExpirationEmailSent: true,
		UserID:              user.ID,
	}
	require.NoError(t, db.Create(&renewedKey).Error)

	service := newService(db, "", nopAuditLogger{})

	renewed, _, err := service.RenewApiKey(t.Context(), user.ID, renewedKey.ID, time.Now().Add(3*24*time.Hour), 0, auditlogs.Origin{})
	require.NoError(t, err)
	require.False(t, renewed.ExpirationEmailSent)

	sender := &expiryJobTestSender{}
	job := &expiryJob{
		service: service,
		appConfig: expiryJobTestConfig{config: &appconfig.AppConfigModel{
			SmtpEnabled: "true",
		}},
		email: sender,
	}
	require.NoError(t, job.checkAndNotifyExpiringAPIKeys(t.Context()))
	require.Equal(t, []string{"Renewed"}, sender.keyNames)

	require.NoError(t, db.First(&renewedKey, "id = ?", renewedKey.ID).Error)
	require.True(t, renewedKey.ExpirationEmailSent)
}

func TestAPIKeyExpiryCronJobSkipsUserWhoTurnedWarningsOff(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := model.User{Username: "quiet-user", Email: new("quiet@example.com")}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&model.UserPreference{UserID: user.ID, SignInNotifications: model.SignInNotificationsUnrecognizedBrowser}).Error)
	key := ApiKey{Name: "Expiring", Key: "quiet-hash", ExpiresAt: datatype.DateTime(time.Now().Add(3 * 24 * time.Hour)), UserID: user.ID}
	require.NoError(t, db.Create(&key).Error)

	sender := &expiryJobTestSender{}
	job := &expiryJob{
		service:   newService(db, "", nopAuditLogger{}),
		appConfig: expiryJobTestConfig{config: &appconfig.AppConfigModel{SmtpEnabled: "true"}},
		email:     sender,
	}
	require.NoError(t, job.checkAndNotifyExpiringAPIKeys(t.Context()))
	require.Empty(t, sender.keyNames)

	// The key isn't marked as notified, so turning the warnings back on still warns about it
	require.NoError(t, db.First(&key, "id = ?", key.ID).Error)
	require.False(t, key.ExpirationEmailSent)
}

func TestAPIKeyExpiryCronJobLimitsMailsToAnUnconfirmedAddress(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := model.User{Username: "unconfirmed-user", Email: new("stranger@example.com"), EmailUnconfirmed: true}
	testutils.CreateUser(t, db, &user)
	expiresAt := time.Now().Add(3 * 24 * time.Hour)
	for i := range maxNightlyUnconfirmedMails + 1 {
		key := ApiKey{Name: strconv.Itoa(i), Key: strconv.Itoa(i), ExpiresAt: datatype.DateTime(expiresAt.Add(-time.Duration(i) * time.Hour)), UserID: user.ID}
		require.NoError(t, db.Create(&key).Error)
	}

	sender := &expiryJobTestSender{}
	job := &expiryJob{
		service:   newService(db, "", nopAuditLogger{}),
		appConfig: expiryJobTestConfig{config: &appconfig.AppConfigModel{SmtpEnabled: "true"}},
		email:     sender,
	}
	require.NoError(t, job.checkAndNotifyExpiringAPIKeys(t.Context()))
	require.Len(t, sender.keyNames, maxNightlyUnconfirmedMails)
	require.NotContains(t, sender.keyNames, "0…")

	// The key that expires last is not lost, it only waits for the next night
	require.NoError(t, job.checkAndNotifyExpiringAPIKeys(t.Context()))
	require.Equal(t, "0…", sender.keyNames[maxNightlyUnconfirmedMails])
}

func TestAPIKeyExpiryCronJobSendsNoChosenTextToAnUnconfirmedAddress(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	user := model.User{Username: "unconfirmed-user", FirstName: "Open evil.example", Email: new("stranger@example.com"), EmailUnconfirmed: true}
	testutils.CreateUser(t, db, &user)
	require.NoError(t, db.Create(&ApiKey{Name: "Unlock at evil.example", Key: "hash", ExpiresAt: datatype.DateTime(time.Now().Add(3 * 24 * time.Hour)), UserID: user.ID}).Error)

	sender := &expiryJobTestSender{}
	job := &expiryJob{
		service:   newService(db, "", nopAuditLogger{}),
		appConfig: expiryJobTestConfig{config: &appconfig.AppConfigModel{SmtpEnabled: "true"}},
		email:     sender,
	}
	require.NoError(t, job.checkAndNotifyExpiringAPIKeys(t.Context()))
	require.Equal(t, []string{"Unl…"}, sender.keyNames)
	require.Equal(t, []string{""}, sender.fullNames)
	require.Equal(t, []string{"unconfirmed-user"}, sender.greetingNames)
}
