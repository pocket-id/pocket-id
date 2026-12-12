-- +goose Up
ALTER TABLE user_preferences ADD COLUMN backup_passkey_reminder_dismissed_at timestamp with time zone;

-- +goose Down
ALTER TABLE user_preferences DROP COLUMN backup_passkey_reminder_dismissed_at;
