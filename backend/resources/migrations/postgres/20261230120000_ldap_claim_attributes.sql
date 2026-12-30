-- +goose Up
CREATE TABLE ldap_claim_attributes (
    user_id UUID NOT NULL PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    attributes JSONB NOT NULL
);

-- +goose Down
DROP TABLE ldap_claim_attributes;
