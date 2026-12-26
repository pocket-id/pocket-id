-- +goose Up
-- Lookups and cascading deletes that had to read the whole table
CREATE INDEX idx_oauth2_sessions_subject ON oauth2_sessions (json_extract(CAST(request_data AS TEXT), '$.session.subject'));
CREATE INDEX idx_user_groups_users_user_group_id ON user_groups_users (user_group_id, user_id);
CREATE INDEX idx_user_authorized_clients_client_id ON user_authorized_clients (client_id);
CREATE INDEX idx_custom_claims_user_id ON custom_claims (user_id);
CREATE INDEX idx_custom_claims_user_group_id ON custom_claims (user_group_id);
CREATE INDEX idx_webauthn_credentials_user_id ON webauthn_credentials (user_id);

-- The audit log lists the newest entries that match a filter, which without the time in the index sorts every match
DROP INDEX idx_audit_logs_user_id;
CREATE INDEX idx_audit_logs_user_id ON audit_logs (user_id, created_at);
DROP INDEX idx_audit_logs_event;
CREATE INDEX idx_audit_logs_event ON audit_logs (event, created_at);
DROP INDEX idx_audit_logs_country;
CREATE INDEX idx_audit_logs_country ON audit_logs (country, created_at);
DROP INDEX idx_audit_logs_client_name;
CREATE INDEX idx_audit_logs_client_name ON audit_logs (json_extract(data, '$.clientName'), created_at);

-- Nothing filters by the user agent alone, and a unique constraint already indexes the others
DROP INDEX idx_audit_logs_user_agent;
DROP INDEX idx_api_keys_key;
DROP INDEX idx_reauthentication_tokens_token;
DROP INDEX idx_api_permissions_api_id;

-- +goose Down
CREATE INDEX idx_api_permissions_api_id ON api_permissions (api_id);
CREATE INDEX idx_reauthentication_tokens_token ON reauthentication_tokens (token);
CREATE INDEX idx_api_keys_key ON api_keys (key);
CREATE INDEX idx_audit_logs_user_agent ON audit_logs (user_agent);
DROP INDEX idx_audit_logs_client_name;
CREATE INDEX idx_audit_logs_client_name ON audit_logs (json_extract(data, '$.clientName'));
DROP INDEX idx_audit_logs_country;
CREATE INDEX idx_audit_logs_country ON audit_logs (country);
DROP INDEX idx_audit_logs_event;
CREATE INDEX idx_audit_logs_event ON audit_logs (event);
DROP INDEX idx_audit_logs_user_id;
CREATE INDEX idx_audit_logs_user_id ON audit_logs (user_id);
DROP INDEX idx_webauthn_credentials_user_id;
DROP INDEX idx_custom_claims_user_group_id;
DROP INDEX idx_custom_claims_user_id;
DROP INDEX idx_user_authorized_clients_client_id;
DROP INDEX idx_user_groups_users_user_group_id;
DROP INDEX idx_oauth2_sessions_subject;
