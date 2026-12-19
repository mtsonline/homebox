package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/entity"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/group"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/inventoryevent"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/predicate"
	"github.com/sysadminsmedia/homebox/backend/internal/data/types"
	"github.com/sysadminsmedia/homebox/backend/internal/sys/validate"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Inventory (stocktake) records whether an entity was physically checked:
// found, missing, or retired (taken out of service). There are no sessions; a
// stocktake is just a filtered list ("not checked since X") worked through
// one entity at a time. Every check is kept as an InventoryEvent, and the
// latest one is copied onto the entity so lists can filter and sort on it.
//
// Retiring archives the entity. With the reason "sold" it also fills the
// existing sale fields, so a sale recorded here looks the same as one entered
// on the edit page.
//
// Moving a found entity to where it was found is a separate PATCH: that path
// already handles locations, nested items and overrides (#1688).

const (
	InventoryStatusFound   = "found"
	InventoryStatusMissing = "missing"
	InventoryStatusRetired = "retired"

	InventoryReasonSold = "sold"

	// InventoryNoteMaxLen mirrors the column limit in the ent schema.
	InventoryNoteMaxLen = 1000

	inventoryHistoryLimit = 100
)

type (
	// InventoryUser is the person who recorded a check. Only the name is
	// exposed; e-mail addresses stay out of entity responses.
	InventoryUser struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	}

	InventoryCheck struct {
		// Status is found, missing or retired.
		Status string `json:"status" validate:"required,oneof=found missing retired"`
		// Reason is required for status retired and must be empty otherwise.
		Reason string `json:"reason" validate:"omitempty,oneof=sold disposed lost broken donated other" extensions:"x-nullable,x-omitempty"`
		Note   string `json:"note"   validate:"max=1000"                                                extensions:"x-nullable,x-omitempty"`

		// Sale details, used only for status retired with reason sold.
		// SoldDate defaults to today (server time) when omitted.
		SoldDate  types.Date `json:"soldDate"  extensions:"x-nullable,x-omitempty"`
		SoldTo    string     `json:"soldTo"    validate:"max=255"                  extensions:"x-nullable,x-omitempty"`
		SoldPrice float64    `json:"soldPrice" validate:"min=0"                    extensions:"x-nullable,x-omitempty"`
		// IfLatestCheck makes the check conditional: it is only recorded
		// while the entity's latest check is still the one the client saw,
		// given as its lastInventoriedAt (RFC 3339) or "never". Otherwise the
		// request fails with 409 and nothing is changed. Empty records the
		// check unconditionally.
		IfLatestCheck string `json:"ifLatestCheck" extensions:"x-nullable,x-omitempty"`
		// IfUnchangedSince makes the check conditional on the entity itself:
		// it is only recorded while the entity was not changed (moved,
		// edited, checked) after this time, the updatedAt the client saw.
		// Otherwise the request fails with 409.
		IfUnchangedSince time.Time `json:"ifUnchangedSince" extensions:"x-nullable,x-omitempty"`
	}

	InventoryEventOut struct {
		ID        uuid.UUID      `json:"id"`
		CreatedAt time.Time      `json:"createdAt"`
		Status    string         `json:"status"`
		Reason    *string        `json:"reason,omitempty" extensions:"x-nullable,x-omitempty"`
		Note      string         `json:"note"`
		User      *InventoryUser `json:"user,omitempty"   extensions:"x-nullable,x-omitempty"`
	}
)

// InventoryNeverChecked is the IfLatestCheck value for an entity without checks.
const InventoryNeverChecked = "never"

var (
	ErrInventoryReasonRequired = errors.New("a reason is required to retire an entity")
	ErrInventoryReasonInvalid  = errors.New("a reason can only be given when retiring an entity")
	// ErrInventoryDisabled is returned when the group has not turned the
	// inventory on: the switch controls the feature, not only its UI.
	ErrInventoryDisabled = errors.New("the inventory is turned off for this collection")
	// ErrInventoryCheckedMeanwhile is returned for a conditional check when
	// the entity was checked or changed since the client read it, and for a
	// retire that a newer check overtook.
	ErrInventoryCheckedMeanwhile = errors.New("the entity was checked or changed in the meantime")
)

// latestCheckCondition returns the predicate for IfLatestCheck, or nil for an
// unconditional check.
func latestCheckCondition(v string) (predicate.Entity, error) {
	switch v {
	case "":
		return nil, nil
	case InventoryNeverChecked:
		return entity.LastInventoriedAtIsNil(), nil
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return nil, validate.NewFieldErrors(validate.NewFieldError("ifLatestCheck", `must be an RFC 3339 time or "never"`))
	}
	// Not newer than the check the client saw. A check of the same entity
	// can't be older than its latest check (see RecordInventory), so this
	// only lets the request through while that check is still the latest.
	return entity.Or(entity.LastInventoriedAtIsNil(), entity.LastInventoriedAtLTE(t)), nil
}

func mapInventoryUser(u *ent.User) *InventoryUser {
	if u == nil {
		return nil
	}
	return &InventoryUser{ID: u.ID, Name: u.Name}
}

func inventoryStatusPtr(s *entity.InventoryStatus) *string {
	if s == nil {
		return nil
	}
	v := s.String()
	return &v
}

func mapInventoryEvent(e *ent.InventoryEvent) InventoryEventOut {
	var reason *string
	if e.Reason != nil {
		r := e.Reason.String()
		reason = &r
	}
	return InventoryEventOut{
		ID:        e.ID,
		CreatedAt: e.CreatedAt,
		Status:    e.Status.String(),
		Reason:    reason,
		Note:      e.Note,
		User:      mapInventoryUser(e.Edges.User),
	}
}

// inventoryPredicates turns the inventory filters of q into predicates.
func inventoryPredicates(q EntityQuery) []predicate.Entity {
	var preds []predicate.Entity

	if !q.InventoryDueBefore.IsZero() {
		preds = append(preds, entity.Or(
			entity.LastInventoriedAtIsNil(),
			entity.LastInventoriedAtLT(q.InventoryDueBefore),
		))
	}

	if len(q.InventoryStatus) > 0 {
		statuses := make([]entity.InventoryStatus, 0, len(q.InventoryStatus))
		for _, s := range q.InventoryStatus {
			st := entity.InventoryStatus(strings.TrimSpace(s))
			if entity.InventoryStatusValidator(st) == nil {
				statuses = append(statuses, st)
			}
		}
		if len(statuses) > 0 {
			preds = append(preds, entity.InventoryStatusIn(statuses...))
		}
	}

	return preds
}

// orderByNullable orders by a nullable column with NULLs first when ascending
// and last when descending, the same on SQLite and Postgres.
func orderByNullable(field string, desc bool) func(*sql.Selector) {
	return func(s *sql.Selector) {
		s.OrderExprFunc(func(b *sql.Builder) {
			b.Ident(s.C(field))
			if desc {
				b.WriteString(" DESC NULLS LAST")
			} else {
				b.WriteString(" ASC NULLS FIRST")
			}
		})
		s.OrderExprFunc(func(b *sql.Builder) {
			b.Ident(sql.Lower(s.C(entity.FieldName)))
		})
	}
}

func validateInventoryCheck(data InventoryCheck) error {
	retired := data.Status == InventoryStatusRetired
	switch {
	case retired && data.Reason == "":
		return validate.NewFieldErrors(validate.NewFieldError("reason", ErrInventoryReasonRequired.Error()))
	case !retired && data.Reason != "":
		return validate.NewFieldErrors(validate.NewFieldError("reason", ErrInventoryReasonInvalid.Error()))
	}
	if len(data.Note) > InventoryNoteMaxLen {
		return validate.NewFieldErrors(validate.NewFieldError("note", "must be at most 1000 bytes"))
	}
	// PostgreSQL text can't hold NUL; refuse it as a field error instead of
	// failing the insert.
	if strings.ContainsRune(data.Note, 0) {
		return validate.NewFieldErrors(validate.NewFieldError("note", "must not contain NUL characters"))
	}
	if strings.ContainsRune(data.SoldTo, 0) {
		return validate.NewFieldErrors(validate.NewFieldError("soldTo", "must not contain NUL characters"))
	}
	return nil
}

// requireInventoryEnabled returns ErrInventoryDisabled unless group gid has
// the inventory turned on.
func (r *EntityRepository) requireInventoryEnabled(ctx context.Context, gid uuid.UUID) error {
	enabled, err := r.db.Group.Query().Where(group.ID(gid)).Select(group.FieldInventoryEnabled).Bool(ctx)
	if err != nil {
		return err
	}
	if !enabled {
		return ErrInventoryDisabled
	}
	return nil
}

// RecordInventory stores an inventory check of entity id by user uid and
// returns the updated entity.
func (r *EntityRepository) RecordInventory(ctx context.Context, gid, uid, id uuid.UUID, data InventoryCheck) (EntityOut, error) {
	ctx, span := entityTracer().Start(ctx, "repo.EntityRepository.RecordInventory",
		trace.WithAttributes(
			attribute.String("group.id", gid.String()),
			attribute.String("entity.id", id.String()),
			attribute.String("inventory.status", data.Status),
			attribute.String("inventory.reason", data.Reason),
		))
	defer span.End()

	data.Note = strings.TrimSpace(data.Note)
	data.SoldTo = strings.TrimSpace(data.SoldTo)
	if err := validateInventoryCheck(data); err != nil {
		recordSpanError(span, err)
		return EntityOut{}, err
	}
	condition, err := latestCheckCondition(data.IfLatestCheck)
	if err != nil {
		recordSpanError(span, err)
		return EntityOut{}, err
	}
	// Outside the transaction, which must start with its write (see below).
	if err := r.requireInventoryEnabled(ctx, gid); err != nil {
		recordSpanError(span, err)
		return EntityOut{}, err
	}

	tx, err := r.db.Tx(ctx)
	if err != nil {
		recordSpanError(span, err)
		return EntityOut{}, err
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now()
	status := entity.InventoryStatus(data.Status)

	// The transaction writes first. On SQLite a transaction that reads
	// before its first write can't wait for another writer and fails with
	// SQLITE_BUSY; on Postgres the UPDATE locks the row, so an overlapping
	// check is evaluated after this one commits and sees its result.
	//
	// The latest-check fields follow the newest check: a check that started
	// earlier but commits later must not replace a newer one. A conditional
	// check (IfLatestCheck) is only recorded while its condition holds.
	where := []predicate.Entity{
		entity.ID(id),
		entity.HasGroupWith(group.ID(gid)),
		entity.Or(entity.LastInventoriedAtIsNil(), entity.LastInventoriedAtLTE(now)),
	}
	if condition != nil {
		where = append(where, condition)
	}
	if !data.IfUnchangedSince.IsZero() {
		where = append(where, entity.UpdatedAtLTE(data.IfUnchangedSince))
	}
	conditional := condition != nil || !data.IfUnchangedSince.IsZero()
	n, err := tx.Entity.Update().
		Where(where...).
		SetLastInventoriedAt(now).
		SetLastInventoriedByID(uid).
		SetInventoryStatus(status).
		Save(ctx)
	if err != nil {
		recordSpanError(span, err)
		return EntityOut{}, err
	}
	if n == 0 {
		// Not found (also for another group's entity) maps to 404.
		if _, err := tx.Entity.Query().
			Where(entity.ID(id), entity.HasGroupWith(group.ID(gid))).
			OnlyID(ctx); err != nil {
			recordSpanError(span, err)
			return EntityOut{}, err
		}
		// A conditional check is refused; also when this server's clock is
		// behind the latest check, so the latest check never goes back in
		// time.
		if conditional {
			recordSpanError(span, ErrInventoryCheckedMeanwhile)
			return EntityOut{}, ErrInventoryCheckedMeanwhile
		}
		// Retiring archives the entity (and fills the sale details); an
		// older retire must not do that behind a newer check's back.
		if data.Status == InventoryStatusRetired {
			recordSpanError(span, ErrInventoryCheckedMeanwhile)
			return EntityOut{}, ErrInventoryCheckedMeanwhile
		}
		// Unconditional and a newer check exists: keep it as the latest,
		// still record this one in the history.
	}

	ev := tx.InventoryEvent.Create().
		SetEntityID(id).
		SetUserID(uid).
		SetStatus(inventoryevent.Status(data.Status)).
		SetNote(data.Note).
		SetCreatedAt(now).
		SetUpdatedAt(now)
	if data.Reason != "" {
		ev.SetReason(inventoryevent.Reason(data.Reason))
	}
	if _, err := ev.Save(ctx); err != nil {
		recordSpanError(span, err)
		return EntityOut{}, err
	}

	if data.Status == InventoryStatusRetired {
		upd := tx.Entity.UpdateOneID(id).SetArchived(true)
		if data.Reason == InventoryReasonSold {
			soldDate := data.SoldDate.Time()
			if soldDate.IsZero() {
				soldDate = types.DateFromTime(now).Time()
			}
			upd.SetSoldDate(soldDate).
				SetSoldTo(data.SoldTo).
				SetSoldPrice(data.SoldPrice).
				SetSoldNotes(data.Note)
		}
		if err := upd.Exec(ctx); err != nil {
			recordSpanError(span, err)
			return EntityOut{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		recordSpanError(span, err)
		return EntityOut{}, err
	}

	r.publishMutationEvent(gid)

	out, err := r.GetOneByGroup(ctx, gid, id)
	recordSpanError(span, err)
	return out, err
}

// GetInventoryHistory returns the latest inventory checks of entity id, newest
// first.
func (r *EntityRepository) GetInventoryHistory(ctx context.Context, gid, id uuid.UUID) ([]InventoryEventOut, error) {
	ctx, span := entityTracer().Start(ctx, "repo.EntityRepository.GetInventoryHistory",
		trace.WithAttributes(
			attribute.String("group.id", gid.String()),
			attribute.String("entity.id", id.String()),
		))
	defer span.End()

	if err := r.requireInventoryEnabled(ctx, gid); err != nil {
		recordSpanError(span, err)
		return nil, err
	}

	events, err := r.db.InventoryEvent.Query().
		Where(
			inventoryevent.EntityID(id),
			inventoryevent.HasEntityWith(entity.HasGroupWith(group.ID(gid))),
		).
		WithUser().
		Order(ent.Desc(inventoryevent.FieldCreatedAt)).
		Limit(inventoryHistoryLimit).
		All(ctx)
	if err != nil {
		recordSpanError(span, err)
		return nil, err
	}

	return mapEach(events, mapInventoryEvent), nil
}
