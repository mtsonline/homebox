package schema

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/schema/mixins"
	"github.com/sysadminsmedia/homebox/backend/internal/sys/validate"
)

// homeboxPath matches the path of a Homebox page the scanner opens: an item,
// location, tag or template page, or an asset ID link.
var explicitScheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)

var homeboxPath = regexp.MustCompile(`/((item|location|tag|label|template)/[0-9a-fA-F-]{36}|(a|assets)/[\d-]+)(/[a-z-]+)?/?$`)

// IsHomeboxLink reports whether the scanner would open code as a Homebox page
// (see parseScanResult in the frontend): an http(s) URL, or host/path without
// a scheme, whose path is a Homebox page. Such a code can't be found by
// scanning, so it can't be an external code.
func IsHomeboxLink(code string) bool {
	code = strings.TrimSpace(code)
	if !explicitScheme.MatchString(code) {
		if strings.HasPrefix(code, "/") || !strings.Contains(code, "/") {
			return false
		}
		code = "https://" + code
	}
	// Browsers read a backslash as a slash in http(s) URLs.
	if end := strings.IndexAny(code, "?#"); end >= 0 {
		code = strings.ReplaceAll(code[:end], `\`, "/") + code[end:]
	} else {
		code = strings.ReplaceAll(code, `\`, "/")
	}
	u, err := url.Parse(code)
	if err != nil || u.Host == "" || (!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) {
		return false
	}
	return homeboxPath.MatchString(browserPath(u.EscapedPath()))
}

// browserPath resolves "." and ".." segments (also as %2e) the way a
// browser does.
func browserPath(p string) string {
	var out []string
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		last := i == len(segs)-1
		switch strings.ToLower(seg) {
		case ".", "%2e":
		case "..", ".%2e", "%2e.", "%2e%2e":
			if len(out) > 1 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, seg)
			continue
		}
		if last {
			out = append(out, "")
		}
	}
	return strings.Join(out, "/")
}

func rejectHomeboxLink(code string) error {
	if IsHomeboxLink(code) {
		return validate.NewFieldErrors(validate.NewFieldError("externalCode", "Homebox links cannot be used as external codes"))
	}
	return nil
}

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
		// === WHY: Postgres btree rows cap at ~2.7KB and a QR code can hold more, a hash index has no cap
		index.Fields("external_code").
			Annotations(entsql.IndexTypes(map[string]string{dialect.Postgres: "HASH"})),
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
		field.String("external_code").
			Optional().
			Validate(rejectHomeboxLink),
		// A unique code belongs to this entity only; other codes can be shared.
		field.Bool("external_code_unique").
			Default(false),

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
