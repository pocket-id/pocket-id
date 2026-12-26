-- +goose NO TRANSACTION
-- Holding locks on several tables at once could deadlock with an older replica that is still running

-- +goose Up
-- Lookups and cascading deletes that had to read the whole table
CREATE INDEX IF NOT EXISTS idx_oauth2_sessions_subject ON oauth2_sessions ((request_data #>> '{session,subject}'));
CREATE INDEX IF NOT EXISTS idx_user_groups_users_user_group_id ON user_groups_users (user_group_id);
CREATE INDEX IF NOT EXISTS idx_user_authorized_clients_client_id ON user_authorized_clients (client_id);
CREATE INDEX IF NOT EXISTS idx_custom_claims_user_id ON custom_claims (user_id);
CREATE INDEX IF NOT EXISTS idx_custom_claims_user_group_id ON custom_claims (user_group_id);
CREATE INDEX IF NOT EXISTS idx_webauthn_credentials_user_id ON webauthn_credentials (user_id);

-- Nothing filters by the user agent alone, and the unique constraint on the API and key already covers the API
DROP INDEX IF EXISTS idx_audit_logs_user_agent;
DROP INDEX IF EXISTS idx_api_permissions_api_id;

-- +goose Down
CREATE INDEX IF NOT EXISTS idx_api_permissions_api_id ON api_permissions (api_id);
CREATE INDEX IF NOT EXISTS idx_audit_logs_user_agent ON audit_logs (user_agent);
DROP INDEX IF EXISTS idx_webauthn_credentials_user_id;
DROP INDEX IF EXISTS idx_custom_claims_user_group_id;
DROP INDEX IF EXISTS idx_custom_claims_user_id;
DROP INDEX IF EXISTS idx_user_authorized_clients_client_id;
DROP INDEX IF EXISTS idx_user_groups_users_user_group_id;
DROP INDEX IF EXISTS idx_oauth2_sessions_subject;
