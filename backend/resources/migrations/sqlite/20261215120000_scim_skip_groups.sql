-- +goose Up
ALTER TABLE scim_service_providers ADD COLUMN skip_groups BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE scim_service_providers DROP COLUMN skip_groups;
