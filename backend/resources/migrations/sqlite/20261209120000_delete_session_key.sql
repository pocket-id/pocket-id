-- +goose Up
-- The known-browser cookie is now signed with a key derived from INTERNAL_TOKEN_SECRET, so the stored key it was signed with before is no longer used
DELETE FROM kv WHERE key = 'session_key.json';

-- +goose Down
-- The deleted key cannot be restored, and an earlier version generates a new one when it starts without it
