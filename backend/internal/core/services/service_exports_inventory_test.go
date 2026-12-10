package services

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/entity"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/group"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/inventoryevent"
	"github.com/sysadminsmedia/homebox/backend/internal/data/repo"
)

// Inventory checks round-trip through a collection export: the latest result
// and date on the entity and the history rows come across; the member who
// recorded them does not (users are not exported), so it is cleared.
func TestExportRoundTripInventory(t *testing.T) {
	ctx := context.Background()

	src, err := tRepos.Groups.GroupCreate(ctx, "export-inv-src-"+uuid.NewString()[:4], uuid.Nil)
	require.NoError(t, err)
	itemET, err := tRepos.EntityTypes.GetDefault(ctx, src.ID, false)
	require.NoError(t, err)
	item, err := tRepos.Entities.Create(ctx, src.ID, repo.EntityCreate{Name: "Ladder", EntityTypeID: itemET.ID})
	require.NoError(t, err)

	_, err = tRepos.Entities.RecordInventory(ctx, src.ID, tUser.ID, item.ID, repo.InventoryCheck{Status: repo.InventoryStatusFound})
	require.NoError(t, err)
	checked, err := tRepos.Entities.RecordInventory(ctx, src.ID, tUser.ID, item.ID,
		repo.InventoryCheck{Status: repo.InventoryStatusMissing, Note: "not in the shed"})
	require.NoError(t, err)

	expRow, err := tRepos.Exports.Create(ctx, src.ID)
	require.NoError(t, err)
	artifactPath, sizeBytes, err := tSvc.Exports.buildArtifact(ctx, expRow.ID, src.ID)
	require.NoError(t, err)

	dst, err := tRepos.Groups.GroupCreate(ctx, "export-inv-dst-"+uuid.NewString()[:4], uuid.Nil)
	require.NoError(t, err)
	importKey := dst.ID.String() + "/imports/" + uuid.New().String() + ".zip"
	require.NoError(t, copyBlobUnderTest(ctx, tSvc.Exports, artifactPath, importKey))
	impRow, err := tRepos.Exports.CreateImport(ctx, dst.ID, importKey, sizeBytes)
	require.NoError(t, err)
	tSvc.Exports.RunImport(ctx, dst.ID, tUser.ID, impRow.ID)

	got, err := tClient.Entity.Query().
		Where(entity.HasGroupWith(group.ID(dst.ID)), entity.Name("Ladder")).
		Only(ctx)
	require.NoError(t, err)
	require.NotNil(t, got.InventoryStatus)
	assert.Equal(t, entity.InventoryStatusMissing, *got.InventoryStatus)
	require.NotNil(t, got.LastInventoriedAt)
	assert.WithinDuration(t, *checked.LastInventoriedAt, *got.LastInventoriedAt, 1e9)
	assert.Nil(t, got.LastInventoriedByID, "the recording user is not part of the archive")

	events, err := tClient.InventoryEvent.Query().
		Where(inventoryevent.EntityID(got.ID)).
		Order(inventoryevent.ByCreatedAt()).
		All(ctx)
	require.NoError(t, err)
	require.Len(t, events, 2)
	assert.Equal(t, inventoryevent.StatusFound, events[0].Status)
	assert.Equal(t, inventoryevent.StatusMissing, events[1].Status)
	assert.Equal(t, "not in the shed", events[1].Note)
	for _, ev := range events {
		assert.Nil(t, ev.UserID)
	}
}
