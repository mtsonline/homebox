package repo

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/entity"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/group"
	"github.com/sysadminsmedia/homebox/backend/internal/sys/validate"
)

// claimExternalCode decides whether entity id (uuid.Nil while creating) holds
// code as a unique code, and refuses the code if that conflicts with another
// entity of the group: a unique code belongs to one entity only, a shared code
// may not be taken by a unique one. unique nil keeps the entity's setting for
// an unchanged code and uses the collection's default for a new one.
//
// It must run in the save's transaction before anything else: its first
// statement writes the group row, so saves of codes in a group wait for each
// other (row lock on Postgres, the single writer on SQLite) and two of them
// can't both pass the check.
func claimExternalCode(ctx context.Context, tx *ent.Tx, gid, id uuid.UUID, code string, unique *bool) (bool, error) {
	if code == "" {
		return false, nil
	}
	if err := tx.Group.UpdateOneID(gid).Exec(ctx); err != nil {
		return false, err
	}

	var resolved bool
	switch {
	case unique != nil:
		resolved = *unique
	default:
		current, err := tx.Entity.Query().
			Where(entity.ID(id), entity.HasGroupWith(group.ID(gid)), entity.ExternalCode(code)).
			Select(entity.FieldExternalCodeUnique).
			Bool(ctx)
		if err == nil {
			resolved = current
			break
		}
		if !ent.IsNotFound(err) {
			return false, err
		}
		resolved, err = tx.Group.Query().Where(group.ID(gid)).Select(group.FieldExternalCodesUniqueDefault).Bool(ctx)
		if err != nil {
			return false, err
		}
	}

	others := tx.Entity.Query().Where(entity.HasGroupWith(group.ID(gid)), entity.ExternalCode(code), entity.IDNEQ(id))
	if !resolved {
		others = others.Where(entity.ExternalCodeUnique(true))
	}
	owner, err := others.Select(entity.FieldName).First(ctx)
	switch {
	case ent.IsNotFound(err):
		return resolved, nil
	case err != nil:
		return false, err
	}
	return false, validate.NewFieldErrors(validate.NewFieldError("externalCode",
		fmt.Sprintf("%q already has this external code", owner.Name)))
}

// updateExternalCode applies a change of an entity's code or its unique
// setting (either may be nil: unchanged) to the update q. See claimExternalCode.
func updateExternalCode(ctx context.Context, tx *ent.Tx, gid, id uuid.UUID, code *string, unique *bool,
	set func(code string, unique bool),
) error {
	if code == nil && unique == nil {
		return nil
	}
	var c string
	if code != nil {
		c = strings.TrimSpace(*code)
	} else {
		// Lock first (see claimExternalCode), so a concurrent change of the
		// code can't be overwritten with the value read here.
		if err := tx.Group.UpdateOneID(gid).Exec(ctx); err != nil {
			return err
		}
		// Through the entity, so a NULL code (saved before the migration)
		// reads as no code.
		current, err := tx.Entity.Query().
			Where(entity.ID(id), entity.HasGroupWith(group.ID(gid))).
			Select(entity.FieldExternalCode).
			Only(ctx)
		if ent.IsNotFound(err) {
			return nil // the update that follows reports it
		}
		if err != nil {
			return err
		}
		c = current.ExternalCode
	}
	u, err := claimExternalCode(ctx, tx, gid, id, c, unique)
	if err != nil {
		return err
	}
	set(c, u)
	return nil
}
