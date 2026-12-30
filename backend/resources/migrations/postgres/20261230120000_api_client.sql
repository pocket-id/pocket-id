-- +goose Up
ALTER TABLE apis ADD COLUMN client_id TEXT REFERENCES clients(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE apis DROP COLUMN client_id;
