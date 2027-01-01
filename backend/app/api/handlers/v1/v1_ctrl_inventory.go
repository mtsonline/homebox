package v1

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/hay-kot/httpkit/errchain"
	"github.com/sysadminsmedia/homebox/backend/internal/core/services"
	"github.com/sysadminsmedia/homebox/backend/internal/data/repo"
	"github.com/sysadminsmedia/homebox/backend/internal/sys/validate"
	"github.com/sysadminsmedia/homebox/backend/internal/web/adapters"
	"go.opentelemetry.io/otel/attribute"
)

// HandleInventoryRecord godoc
//
//	@Summary		Record an inventory check
//	@Description	Records that the entity was found, is missing, or is retired (archived, with a reason) by the current user. Retiring with the reason "sold" also fills the sale fields.
//	@Tags			Inventory
//	@Produce		json
//	@Param			id		path		string				true	"Entity ID"
//	@Param			payload	body		repo.InventoryCheck	true	"Inventory check"
//	@Success		200		{object}	repo.EntityOut
//	@Failure		403		{object}	validate.ErrorResponse	"the inventory is turned off for this collection"
//	@Failure		409		{object}	validate.ErrorResponse	"the entity was checked or changed in the meantime (ifLatestCheck, ifUnchangedSince, or a retire overtaken by a newer check)"
//	@Router			/v1/entities/{id}/inventory [POST]
//	@Security		Bearer
func (ctrl *V1Controller) HandleInventoryRecord() errchain.HandlerFunc {
	fn := func(r *http.Request, id uuid.UUID, body repo.InventoryCheck) (repo.EntityOut, error) {
		spanCtx, span := startEntityCtrlSpan(r.Context(), "controller.V1.HandleInventoryRecord",
			attribute.String("entity.id", id.String()),
			attribute.String("inventory.status", body.Status))
		defer span.End()

		auth := services.NewContext(spanCtx)
		out, err := ctrl.repo.Entities.RecordInventory(auth, auth.GID, auth.UID, id, body)
		if err != nil {
			recordCtrlSpanError(span, err)
			if errors.Is(err, repo.ErrInventoryCheckedMeanwhile) {
				return out, validate.NewRequestError(err, http.StatusConflict)
			}
			if errors.Is(err, repo.ErrInventoryDisabled) {
				return out, validate.NewRequestError(err, http.StatusForbidden)
			}
		}
		return out, err
	}

	return adapters.ActionID("id", fn, http.StatusOK)
}

// HandleInventoryHistory godoc
//
//	@Summary	Get inventory history
//	@Tags		Inventory
//	@Produce	json
//	@Param		id	path		string	true	"Entity ID"
//	@Success	200	{array}		repo.InventoryEventOut
//	@Failure	403	{object}	validate.ErrorResponse	"the inventory is turned off for this collection"
//	@Router		/v1/entities/{id}/inventory [GET]
//	@Security	Bearer
func (ctrl *V1Controller) HandleInventoryHistory() errchain.HandlerFunc {
	fn := func(r *http.Request, id uuid.UUID) ([]repo.InventoryEventOut, error) {
		spanCtx, span := startEntityCtrlSpan(r.Context(), "controller.V1.HandleInventoryHistory",
			attribute.String("entity.id", id.String()))
		defer span.End()

		auth := services.NewContext(spanCtx)
		out, err := ctrl.repo.Entities.GetInventoryHistory(auth, auth.GID, id)
		if err != nil {
			recordCtrlSpanError(span, err)
			if errors.Is(err, repo.ErrInventoryDisabled) {
				return out, validate.NewRequestError(err, http.StatusForbidden)
			}
		}
		return out, err
	}

	return adapters.CommandID("id", fn, http.StatusOK)
}
