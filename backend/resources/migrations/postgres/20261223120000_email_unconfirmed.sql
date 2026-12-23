-- +goose Up
ALTER TABLE users ADD COLUMN email_unconfirmed BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE users DROP COLUMN email_unconfirmed;
