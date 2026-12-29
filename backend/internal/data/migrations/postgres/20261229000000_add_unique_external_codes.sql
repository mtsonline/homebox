-- +goose Up
ALTER TABLE entities ADD COLUMN external_code_unique boolean DEFAULT false NOT NULL;
CREATE UNIQUE INDEX entity_external_code_group_entities ON entities (group_entities, md5(external_code)) WHERE external_code_unique AND external_code <> '';

-- +goose Down
DROP INDEX entity_external_code_group_entities;
ALTER TABLE entities DROP COLUMN external_code_unique;
