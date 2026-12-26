-- +goose Up
CREATE SEQUENCE lease_tokens;

CREATE TABLE leases (
    key        TEXT PRIMARY KEY,
    token      BIGINT      NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE leases;
DROP SEQUENCE lease_tokens;
