package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/schema/mixins"
)

// InventoryEvent is one inventory (stocktake) check of an entity: found,
// missing or retired, by whom, and why. Entities keep the latest result
// denormalized; these rows are the history.
type InventoryEvent struct {
	ent.Schema
}

func (InventoryEvent) Mixin() []ent.Mixin {
	return []ent.Mixin{
		mixins.BaseMixin{},
	}
}

func (InventoryEvent) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("entity_id", uuid.UUID{}),
		field.UUID("user_id", uuid.UUID{}).
			Optional().
			Nillable(),
		field.Enum("status").
			Values("found", "missing", "retired"),
		// Only for status "retired".
		field.Enum("reason").
			Values("sold", "disposed", "lost", "broken", "donated", "other").
			Optional().
			Nillable(),
		field.String("note").
			MaxLen(1000).
			Optional(),
	}
}

func (InventoryEvent) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("entity", Entity.Type).
			Field("entity_id").
			Ref("inventory_events").
			Required().
			Unique(),
		// The user who recorded the check; NULL once that user is deleted.
		edge.To("user", User.Type).
			Field("user_id").
			Unique().
			Annotations(entsql.Annotation{
				OnDelete: entsql.SetNull,
			}),
	}
}

func (InventoryEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("entity_id", "created_at"),
	}
}
