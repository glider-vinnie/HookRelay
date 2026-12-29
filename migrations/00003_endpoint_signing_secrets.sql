-- +goose Up
-- Existing endpoints must be rotated by their owners before they can be signed.
ALTER TABLE endpoints ADD COLUMN signing_secret_encrypted BYTEA;

-- +goose Down
ALTER TABLE endpoints DROP COLUMN signing_secret_encrypted;
