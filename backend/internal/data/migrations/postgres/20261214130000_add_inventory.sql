-- +goose Up
-- Inventory (stocktake): when each entity was last checked, by whom, and the
-- result, plus a history table with one row per check.
--
-- groups.inventory_enabled is an opt-in switch for the UI; it defaults to off,
-- so upgrading changes nothing on screen. All new entity columns are NULL
-- until the first check.
ALTER TABLE "groups" ADD COLUMN IF NOT EXISTS "inventory_enabled" boolean NOT NULL DEFAULT false;
ALTER TABLE "entities" ADD COLUMN IF NOT EXISTS "last_inventoried_at" timestamptz NULL;
ALTER TABLE "entities" ADD COLUMN IF NOT EXISTS "inventory_status" character varying NULL;
ALTER TABLE "entities" ADD COLUMN IF NOT EXISTS "last_inventoried_by_id" uuid NULL;
ALTER TABLE "entities" ADD CONSTRAINT "entities_users_last_inventoried_by"
    FOREIGN KEY ("last_inventoried_by_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS "entity_last_inventoried_at_group_entities"
    ON "entities" ("last_inventoried_at", "group_entities");

CREATE TABLE IF NOT EXISTS "inventory_events" (
    "id" uuid NOT NULL,
    "created_at" timestamptz NOT NULL,
    "updated_at" timestamptz NOT NULL,
    "status" character varying NOT NULL,
    "reason" character varying NULL,
    "note" character varying NULL,
    "entity_id" uuid NOT NULL,
    "user_id" uuid NULL,
    PRIMARY KEY ("id"),
    CONSTRAINT "inventory_events_entities_inventory_events" FOREIGN KEY ("entity_id") REFERENCES "entities" ("id") ON UPDATE NO ACTION ON DELETE CASCADE,
    CONSTRAINT "inventory_events_users_user" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON UPDATE NO ACTION ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS "inventoryevent_entity_id_created_at"
    ON "inventory_events" ("entity_id", "created_at");

-- +goose Down
DROP INDEX IF EXISTS "inventoryevent_entity_id_created_at";
DROP TABLE IF EXISTS "inventory_events";
DROP INDEX IF EXISTS "entity_last_inventoried_at_group_entities";
ALTER TABLE "entities" DROP CONSTRAINT IF EXISTS "entities_users_last_inventoried_by";
ALTER TABLE "entities" DROP COLUMN IF EXISTS "last_inventoried_by_id";
ALTER TABLE "entities" DROP COLUMN IF EXISTS "inventory_status";
ALTER TABLE "entities" DROP COLUMN IF EXISTS "last_inventoried_at";
ALTER TABLE "groups" DROP COLUMN IF EXISTS "inventory_enabled";
