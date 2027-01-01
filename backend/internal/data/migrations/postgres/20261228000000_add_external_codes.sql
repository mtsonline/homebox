-- +goose Up
ALTER TABLE groups ADD COLUMN external_codes_enabled boolean DEFAULT false NOT NULL;
ALTER TABLE groups ADD COLUMN external_codes_unique_default boolean DEFAULT false NOT NULL;
ALTER TABLE entities ADD COLUMN external_code character varying;
ALTER TABLE entities ADD COLUMN external_code_unique boolean DEFAULT false NOT NULL;
CREATE INDEX entity_external_code ON entities USING hash (external_code);

-- +goose Down
DROP INDEX entity_external_code;
ALTER TABLE entities DROP COLUMN external_code_unique;
ALTER TABLE entities DROP COLUMN external_code;
ALTER TABLE groups DROP COLUMN external_codes_unique_default;
ALTER TABLE groups DROP COLUMN external_codes_enabled;
