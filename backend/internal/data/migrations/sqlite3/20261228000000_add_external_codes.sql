-- +goose Up
ALTER TABLE groups ADD COLUMN external_codes_enabled bool DEFAULT false NOT NULL;
ALTER TABLE entities ADD COLUMN external_code text;
CREATE INDEX entity_external_code ON entities (external_code);

-- +goose Down
DROP INDEX entity_external_code;
ALTER TABLE entities DROP COLUMN external_code;
ALTER TABLE groups DROP COLUMN external_codes_enabled;
