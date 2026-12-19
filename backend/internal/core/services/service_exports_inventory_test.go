package services

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"gocloud.dev/blob"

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
	require.NoError(t, tClient.Group.UpdateOneID(src.ID).SetInventoryEnabled(true).Exec(ctx))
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

// The archive itself holds no recorder IDs (not only the import clears them).
func TestExportInventory_NoRecorderIDsInArchive(t *testing.T) {
	ctx := context.Background()
	src, err := tRepos.Groups.GroupCreate(ctx, "export-inv-ids-"+uuid.NewString()[:4], uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(src.ID).SetInventoryEnabled(true).Exec(ctx))
	itemET, err := tRepos.EntityTypes.GetDefault(ctx, src.ID, false)
	require.NoError(t, err)
	item, err := tRepos.Entities.Create(ctx, src.ID, repo.EntityCreate{Name: "Ladder", EntityTypeID: itemET.ID})
	require.NoError(t, err)
	_, err = tRepos.Entities.RecordInventory(ctx, src.ID, tUser.ID, item.ID, repo.InventoryCheck{Status: repo.InventoryStatusFound})
	require.NoError(t, err)

	expRow, err := tRepos.Exports.Create(ctx, src.ID)
	require.NoError(t, err)
	artifactPath, _, err := tSvc.Exports.buildArtifact(ctx, expRow.ID, src.ID)
	require.NoError(t, err)

	att := tSvc.Exports.repos.Attachments
	bk, err := blob.OpenBucket(ctx, att.GetConnString())
	require.NoError(t, err)
	defer func() { _ = bk.Close() }()
	raw, err := bk.ReadAll(ctx, att.GetFullPath(artifactPath))
	require.NoError(t, err)
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	require.NoError(t, err)
	seen := 0
	for _, f := range zr.File {
		if f.Name != "entities.json" && f.Name != "inventory_events.json" {
			continue
		}
		seen++
		rc, err := f.Open()
		require.NoError(t, err)
		var b bytes.Buffer
		_, err = b.ReadFrom(rc)
		require.NoError(t, err)
		_ = rc.Close()
		assert.NotContains(t, b.String(), tUser.ID.String(), "%s contains the recorder's ID", f.Name)
	}
	assert.Equal(t, 2, seen)
}

// A restore derives the latest-check fields from the restored history, so a
// check that the entity dump missed still counts.
func TestRebuildLatestInventory(t *testing.T) {
	ctx := context.Background()
	g, err := tRepos.Groups.GroupCreate(ctx, "inv-rebuild-"+uuid.NewString()[:4], uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(g.ID).SetInventoryEnabled(true).Exec(ctx))
	itemET, err := tRepos.EntityTypes.GetDefault(ctx, g.ID, false)
	require.NoError(t, err)
	item, err := tRepos.Entities.Create(ctx, g.ID, repo.EntityCreate{Name: "Ladder", EntityTypeID: itemET.ID})
	require.NoError(t, err)
	_, err = tRepos.Entities.RecordInventory(ctx, g.ID, tUser.ID, item.ID, repo.InventoryCheck{Status: repo.InventoryStatusMissing})
	require.NoError(t, err)
	// As if the entity row came from before the check.
	require.NoError(t, tClient.Entity.UpdateOneID(item.ID).ClearLastInventoriedAt().ClearInventoryStatus().ClearLastInventoriedBy().Exec(ctx))

	require.NoError(t, rebuildLatestInventory(ctx, tSvc.Exports.db.Sql(), tSvc.Exports.dialect, g.ID))
	got, err := tClient.Entity.Get(ctx, item.ID)
	require.NoError(t, err)
	require.NotNil(t, got.InventoryStatus)
	assert.Equal(t, entity.InventoryStatusMissing, *got.InventoryStatus)
	require.NotNil(t, got.LastInventoriedAt)
	assert.WithinDuration(t, time.Now(), *got.LastInventoriedAt, time.Minute)
}

// Checks on the seeded locations make a collection not empty for a restore.
func TestIsGroupReadyForImport_InventoryChecks(t *testing.T) {
	ctx := context.Background()
	g, err := tRepos.Groups.GroupCreate(ctx, "inv-ready-"+uuid.NewString()[:4], uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(g.ID).SetInventoryEnabled(true).Exec(ctx))
	locET, err := tRepos.EntityTypes.GetDefault(ctx, g.ID, true)
	require.NoError(t, err)
	loc, err := tRepos.Entities.Create(ctx, g.ID, repo.EntityCreate{Name: "Garage", EntityTypeID: locET.ID})
	require.NoError(t, err)
	ready, err := tSvc.Exports.IsGroupReadyForImport(ctx, g.ID)
	require.NoError(t, err)
	require.True(t, ready, "a single location is like the seeded ones")

	_, err = tRepos.Entities.RecordInventory(ctx, g.ID, tUser.ID, loc.ID, repo.InventoryCheck{Status: repo.InventoryStatusFound})
	require.NoError(t, err)
	ready, err = tSvc.Exports.IsGroupReadyForImport(ctx, g.ID)
	require.NoError(t, err)
	assert.False(t, ready, "a restore would delete the recorded checks")
}

// An archive from a Homebox version without inventory (no inventory columns,
// no inventory_events.json) still imports. Upstream bumps ExportSchemaVersion
// only when an older archive can no longer be imported, so adding the
// inventory data keeps version 1.
func TestImportArchiveWithoutInventoryData(t *testing.T) {
	ctx := context.Background()
	src, err := tRepos.Groups.GroupCreate(ctx, "export-inv-old-"+uuid.NewString()[:4], uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(src.ID).SetInventoryEnabled(true).Exec(ctx))
	itemET, err := tRepos.EntityTypes.GetDefault(ctx, src.ID, false)
	require.NoError(t, err)
	item, err := tRepos.Entities.Create(ctx, src.ID, repo.EntityCreate{Name: "Old ladder", EntityTypeID: itemET.ID})
	require.NoError(t, err)
	_, err = tRepos.Entities.RecordInventory(ctx, src.ID, tUser.ID, item.ID, repo.InventoryCheck{Status: repo.InventoryStatusFound})
	require.NoError(t, err)

	expRow, err := tRepos.Exports.Create(ctx, src.ID)
	require.NoError(t, err)
	artifactPath, _, err := tSvc.Exports.buildArtifact(ctx, expRow.ID, src.ID)
	require.NoError(t, err)

	att := tSvc.Exports.repos.Attachments
	bk, err := blob.OpenBucket(ctx, att.GetConnString())
	require.NoError(t, err)
	defer func() { _ = bk.Close() }()
	raw, err := bk.ReadAll(ctx, att.GetFullPath(artifactPath))
	require.NoError(t, err)
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	require.NoError(t, err)

	// Rewrite the archive the way a version without inventory wrote it.
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	stripped := 0
	for _, f := range zr.File {
		if f.Name == "inventory_events.json" {
			continue
		}
		rc, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(rc)
		require.NoError(t, err)
		_ = rc.Close()
		if f.Name == "entities.json" || f.Name == "groups.json" {
			var rows []map[string]any
			require.NoError(t, json.Unmarshal(data, &rows))
			for _, row := range rows {
				for k := range row {
					if strings.HasPrefix(k, "inventory_") || strings.HasPrefix(k, "last_inventoried_") {
						delete(row, k)
						stripped++
					}
				}
			}
			data, err = json.Marshal(rows)
			require.NoError(t, err)
		}
		w, err := zw.Create(f.Name)
		require.NoError(t, err)
		_, err = w.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	require.Positive(t, stripped, "the export had inventory columns to strip")

	dst, err := tRepos.Groups.GroupCreate(ctx, "export-inv-old-dst-"+uuid.NewString()[:4], uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(dst.ID).SetInventoryEnabled(true).Exec(ctx))
	importKey := dst.ID.String() + "/imports/" + uuid.New().String() + ".zip"
	require.NoError(t, bk.WriteAll(ctx, att.GetFullPath(importKey), out.Bytes(), nil))
	impRow, err := tRepos.Exports.CreateImport(ctx, dst.ID, importKey, int64(out.Len()))
	require.NoError(t, err)
	tSvc.Exports.RunImport(ctx, dst.ID, tUser.ID, impRow.ID)

	got, err := tClient.Entity.Query().
		Where(entity.HasGroupWith(group.ID(dst.ID)), entity.Name("Old ladder")).
		Only(ctx)
	require.NoError(t, err)
	assert.Nil(t, got.InventoryStatus)
	assert.Nil(t, got.LastInventoriedAt)
	n, err := tClient.InventoryEvent.Query().Where(inventoryevent.EntityID(got.ID)).Count(ctx)
	require.NoError(t, err)
	assert.Zero(t, n)
}

// Checks with the same time: the status stored on the entity decides, not the
// (newly generated) event IDs.
func TestRebuildLatestInventory_EqualTimes(t *testing.T) {
	ctx := context.Background()
	g, err := tRepos.Groups.GroupCreate(ctx, "inv-ties-"+uuid.NewString()[:4], uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(g.ID).SetInventoryEnabled(true).Exec(ctx))
	itemET, err := tRepos.EntityTypes.GetDefault(ctx, g.ID, false)
	require.NoError(t, err)
	at := time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC)
	for i, stored := range []entity.InventoryStatus{entity.InventoryStatusMissing, entity.InventoryStatusFound} {
		low := uuid.MustParse(fmt.Sprintf("00000000-0000-4000-8000-00000000000%d", i))
		high := uuid.MustParse(fmt.Sprintf("ffffffff-ffff-4fff-bfff-fffffffffff%d", i))
		item, err := tRepos.Entities.Create(ctx, g.ID, repo.EntityCreate{Name: "Tie " + stored.String(), EntityTypeID: itemET.ID})
		require.NoError(t, err)
		// The highest ID holds the other status, so ordering by ID would pick it.
		other := inventoryevent.StatusFound
		if stored == entity.InventoryStatusFound {
			other = inventoryevent.StatusMissing
		}
		_, err = tClient.InventoryEvent.Create().SetID(low).SetEntityID(item.ID).
			SetStatus(inventoryevent.Status(stored)).SetCreatedAt(at).SetUpdatedAt(at).Save(ctx)
		require.NoError(t, err)
		_, err = tClient.InventoryEvent.Create().SetID(high).SetEntityID(item.ID).
			SetStatus(other).SetCreatedAt(at).SetUpdatedAt(at).Save(ctx)
		require.NoError(t, err)
		require.NoError(t, tClient.Entity.UpdateOneID(item.ID).SetInventoryStatus(stored).SetLastInventoriedAt(at).Exec(ctx))

		require.NoError(t, rebuildLatestInventory(ctx, tSvc.Exports.db.Sql(), tSvc.Exports.dialect, g.ID))
		got, err := tClient.Entity.Get(ctx, item.ID)
		require.NoError(t, err)
		require.NotNil(t, got.InventoryStatus)
		assert.Equal(t, stored, *got.InventoryStatus)
	}
}
