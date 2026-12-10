package schema

import (
	"github.com/google/uuid"
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/schema/mixins"
)

// Entity holds the schema definition for the Entity entity.
type Entity struct {
	ent.Schema
}

func (Entity) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixins.BaseMixin{},
		mixins.DetailsMixin{},
		GroupMixin{ref: "entities"},
	}
}

func (Entity) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("name"),
		index.Fields("manufacturer"),
		index.Fields("model_number"),
		index.Fields("serial_number"),
		index.Fields("archived"),
		index.Fields("asset_id"),
		index.Fields("last_inventoried_at").
			Edges("group"),
		// An external code identifies exactly one entity within a group.
		// Entities without a code store NULL, which unique indexes treat as
		// distinct on both SQLite and PostgreSQL.
		index.Fields("external_code").
			Edges("group").
			Unique(),
	}
}

// Fields of the Entity.
func (Entity) Fields() []ent.Field {
	return []ent.Field{
		field.String("import_ref").
			Optional().
			MaxLen(100),
		field.String("notes").
			MaxLen(1000).
			Optional(),
		field.Float("quantity").
			Default(1),
		field.Bool("insured").
			Default(false),
		field.Bool("archived").
			Default(false),
		field.Int64("asset_id").
			Default(0),
		field.Bool("sync_child_entity_locations").
			Default(false),

		// ------------------------------------
		// item identification
		field.String("serial_number").
			MaxLen(255).
			Optional(),
		field.String("model_number").
			MaxLen(255).
			Optional(),
		field.String("manufacturer").
			MaxLen(255).
			Optional(),
		// external_code is a pre-existing third-party code (QR code, barcode,
		// asset tag) attached to the entity. Opt-in per group, see
		// Group.external_codes_enabled. NULL when unset.
		field.String("external_code").
			MaxLen(255).
			Optional().
			Nillable(),

		// ------------------------------------
		// Item Warranty
		field.Bool("lifetime_warranty").
			Default(false),
		field.Time("warranty_expires").
			Optional(),
		field.Text("warranty_details").
			MaxLen(1000).
			Optional(),
		field.Bool("notify_warranty_expiration").
			Default(false),

		// ------------------------------------
		// item purchase
		field.Time("purchase_date").
			Optional(),
		field.String("purchase_from").
			Optional(),
		field.Float("purchase_price").
			Default(0),

		// ------------------------------------
		// Sold Details
		field.Time("sold_date").
			Optional(),
		field.String("sold_to").
			Optional(),
		field.Float("sold_price").
			Default(0),
		field.String("sold_notes").
			MaxLen(1000).
			Optional(),

		// ------------------------------------
		// Inventory (stocktake). The latest check, denormalized from
		// InventoryEvent so lists can filter on "due since" cheaply.
		field.Time("last_inventoried_at").
			Optional().
			Nillable(),
		field.UUID("last_inventoried_by_id", uuid.UUID{}).
			Optional().
			Nillable(),
		field.Enum("inventory_status").
			Values("found", "missing", "retired").
			Optional().
			Nillable(),
	}
}

// Edges of the Entity.
func (Entity) Edges() []ent.Edge {
	owned := func(s string, t any) ent.Edge {
		return edge.To(s, t).
			Annotations(entsql.Annotation{
				OnDelete: entsql.Cascade,
			})
	}

	return []ent.Edge{
		edge.To("children", Entity.Type).
			From("parent").
			Unique(),
		// Location override, only set when "parent" is a non-location entity.
		// Otherwise NULL and the location comes from walking the parent chain.
		// See repo.resolveLocationOverride (#1688).
		edge.To("location_entities", Entity.Type).
			From("location").
			Unique(),
		edge.From("tag", Tag.Type).
			Ref("entities"),
		edge.From("entity_type", EntityType.Type).
			Ref("entities").
			Unique().
			Required(),
		owned("fields", EntityField.Type),
		owned("maintenance_entries", MaintenanceEntry.Type),
		owned("attachments", Attachment.Type),
		owned("inventory_events", InventoryEvent.Type),
		// Who did the latest inventory check; kept (as NULL) when that user is deleted.
		edge.To("last_inventoried_by", User.Type).
			Field("last_inventoried_by_id").
			Unique().
			Annotations(entsql.Annotation{
				OnDelete: entsql.SetNull,
			}),
	}
}
