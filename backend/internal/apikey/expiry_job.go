package apikey

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/italypaleale/francis/builtin/cronjob"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

const maxNightlyUnconfirmedMails = 5

type APIKeyExpiryEmailSender interface {
	SendAPIKeyExpiringSoon(ctx context.Context, dbConfig *appconfig.AppConfigModel, userFullName, userEmail string, userLocale *string, firstName, apiKeyName string, expiresAt time.Time) error
}

type expiryJob struct {
	service   *Service
	appConfig appconfig.AppConfigResolver
	email     APIKeyExpiryEmailSender
}

func newExpiryJob(service *Service, appConfig appconfig.AppConfigResolver, email APIKeyExpiryEmailSender) (*cronjob.CronJob, error) {
	job := &expiryJob{
		service:   service,
		appConfig: appConfig,
		email:     email,
	}

	cronActor, err := cronjob.New(
		"ExpiredApiKeyEmailJob",
		cronjob.WithJob(job.checkAndNotifyExpiringAPIKeys),
		// Run at midnight (± 2 minutes)
		// We want a consistent time because we are emailing users
		cronjob.WithCron("0 0 * * *"),
		cronjob.WithLogger(slog.Default()),
		cronjob.WithJitter(2*time.Minute),
	)
	if err != nil {
		return nil, fmt.Errorf("error creating API key expiration cron job: %w", err)
	}

	return cronActor, nil
}

func (j *expiryJob) checkAndNotifyExpiringAPIKeys(ctx context.Context) error {
	dbConfig, err := j.appConfig.GetConfig(ctx)
	if err != nil {
		return fmt.Errorf("error loading app config: %w", err)
	}

	// The warnings are on by default, so an instance with emails turned off must not fail to send them every night
	if !dbConfig.SmtpEnabled.IsTrue() {
		return nil
	}

	// Load API keys that entered the notification window since the last occurrence, of users who want the warning
	// A skipped key isn't marked as notified, so turning the warnings back on still warns about it
	apiKeys, err := j.service.ListExpiringApiKeys(ctx, 7)
	if err != nil {
		return fmt.Errorf("failed to list expiring API keys: %w", err)
	}

	unconfirmedMails := map[string]int{}
	for _, key := range apiKeys {
		if key.User.Email == nil {
			continue
		}

		// An address the user entered without confirming it may be a stranger's, so it gets a few emails a night at most and the keys that expire later wait for the next nights
		// The name and most of the key name are left out too, because the sender can choose them
		fullName, greetingName, keyName := key.User.FullName(), key.User.FirstName, key.Name
		if key.User.EmailUnconfirmed {
			if unconfirmedMails[key.UserID] == maxNightlyUnconfirmedMails {
				continue
			}
			unconfirmedMails[key.UserID]++
			fullName, greetingName, keyName = "", key.User.Username, utils.Truncate(key.Name, 3)+"…"
		}

		// Continue processing other recipients when one delivery fails
		err = j.email.SendAPIKeyExpiringSoon(
			ctx,
			dbConfig,
			fullName,
			*key.User.Email,
			key.User.Locale,
			greetingName,
			keyName,
			key.ExpiresAt.ToTime(),
		)
		if err != nil {
			slog.ErrorContext(ctx,
				"Failed to send expiring API key notification email",
				slog.String("key", key.ID),
				slog.String("user", key.User.ID),
				slog.Any("error", err),
			)
			continue
		}

		// Mark successful deliveries so future cron occurrences do not resend them
		err = j.service.MarkExpirationEmailSent(ctx, key.ID)
		if err != nil {
			slog.ErrorContext(ctx,
				"Failed to record that the expiration email was sent",
				slog.String("key", key.ID),
				slog.Any("error", err),
			)
		}
	}

	return nil
}
