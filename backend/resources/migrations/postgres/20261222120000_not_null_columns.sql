-- +goose NO TRANSACTION
-- Holding locks on both tables at once could deadlock with an older replica that updates a client and then writes its audit log entry

-- +goose Up
-- The app always writes these columns, so only rows from before a column was added can hold NULL
UPDATE audit_logs SET country = '' WHERE country IS NULL;
UPDATE audit_logs SET city = '' WHERE city IS NULL;
UPDATE clients SET name = '' WHERE name IS NULL;
UPDATE clients SET callback_urls = '[]' WHERE callback_urls IS NULL;
UPDATE clients SET logout_callback_urls = '[]' WHERE logout_callback_urls IS NULL;
UPDATE clients SET credentials = '{}' WHERE credentials IS NULL;
UPDATE clients SET metadata_grant_types = '[]' WHERE metadata_grant_types IS NULL;
UPDATE clients SET is_public = FALSE WHERE is_public IS NULL;
UPDATE clients SET pkce_enabled = FALSE WHERE pkce_enabled IS NULL;

ALTER TABLE audit_logs
    ALTER COLUMN country SET NOT NULL,
    ALTER COLUMN city SET NOT NULL;
ALTER TABLE clients
    ALTER COLUMN name SET NOT NULL,
    ALTER COLUMN callback_urls SET NOT NULL,
    ALTER COLUMN logout_callback_urls SET NOT NULL,
    ALTER COLUMN credentials SET NOT NULL,
    ALTER COLUMN metadata_grant_types SET NOT NULL,
    ALTER COLUMN is_public SET NOT NULL,
    ALTER COLUMN pkce_enabled SET NOT NULL;

-- +goose Down
ALTER TABLE clients
    ALTER COLUMN pkce_enabled DROP NOT NULL,
    ALTER COLUMN is_public DROP NOT NULL,
    ALTER COLUMN metadata_grant_types DROP NOT NULL,
    ALTER COLUMN credentials DROP NOT NULL,
    ALTER COLUMN logout_callback_urls DROP NOT NULL,
    ALTER COLUMN callback_urls DROP NOT NULL,
    ALTER COLUMN name DROP NOT NULL;
ALTER TABLE audit_logs
    ALTER COLUMN city DROP NOT NULL,
    ALTER COLUMN country DROP NOT NULL;
