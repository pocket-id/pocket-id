-- +goose Up
-- The domain of existing passkeys isn't known here, so Pocket ID fills it in when it starts
ALTER TABLE webauthn_credentials ADD COLUMN rp_id TEXT NOT NULL DEFAULT '';
ALTER TABLE webauthn_credentials ADD COLUMN replaced BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE webauthn_credentials DROP COLUMN replaced;
ALTER TABLE webauthn_credentials DROP COLUMN rp_id;
