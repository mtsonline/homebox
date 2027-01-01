-- +goose Up
-- Inventory (stocktake): when each entity was last checked, by whom, and the
-- result, plus a history table with one row per check.
--
-- groups.inventory_enabled is an opt-in switch for the UI; it defaults to off,
-- so upgrading changes nothing on screen. All new entity columns are NULL
-- until the first check.
ALTER TABLE groups ADD COLUMN inventory_enabled bool DEFAULT false NOT NULL;
ALTER TABLE entities ADD COLUMN last_inventoried_at datetime;
ALTER TABLE entities ADD COLUMN inventory_status text;
ALTER TABLE entities ADD COLUMN last_inventoried_by_id uuid
    CONSTRAINT entities_users_last_inventoried_by REFERENCES users ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS entity_last_inventoried_at_group_entities
    ON entities (last_inventoried_at, group_entities);

CREATE TABLE IF NOT EXISTS inventory_events
(
    id         uuid     NOT NULL
        PRIMARY KEY,
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
    status     text     NOT NULL,
    reason     text,
    note       text,
    entity_id  uuid     NOT NULL
        CONSTRAINT inventory_events_entities_inventory_events
            REFERENCES entities
            ON DELETE CASCADE,
    user_id    uuid
        CONSTRAINT inventory_events_users_user
            REFERENCES users
            ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS inventoryevent_entity_id_created_at
    ON inventory_events (entity_id, created_at);

-- +goose Down
DROP INDEX IF EXISTS inventoryevent_entity_id_created_at;
DROP TABLE IF EXISTS inventory_events;
DROP INDEX IF EXISTS entity_last_inventoried_at_group_entities;
ALTER TABLE entities DROP COLUMN last_inventoried_by_id;
ALTER TABLE entities DROP COLUMN inventory_status;
ALTER TABLE entities DROP COLUMN last_inventoried_at;
ALTER TABLE groups DROP COLUMN inventory_enabled;
