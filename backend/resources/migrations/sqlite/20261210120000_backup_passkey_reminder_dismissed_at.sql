-- +goose Up
ALTER TABLE user_preferences ADD COLUMN backup_passkey_reminder_dismissed_at DATETIME;

-- +goose Down
ALTER TABLE user_preferences DROP COLUMN backup_passkey_reminder_dismissed_at;
