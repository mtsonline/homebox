package repo

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent/inventoryevent"
	"github.com/sysadminsmedia/homebox/backend/internal/data/types"
	"github.com/sysadminsmedia/homebox/backend/internal/sys/validate"
)

type inventoryFixture struct {
	gid    uuid.UUID
	itemTy uuid.UUID
}

func newInventoryFixture(t *testing.T) inventoryFixture {
	t.Helper()
	ctx := context.Background()
	g, err := tRepos.Groups.GroupCreate(ctx, "inventory-"+uuid.NewString(), uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(g.ID).SetInventoryEnabled(true).Exec(ctx))
	et, err := tRepos.EntityTypes.GetDefault(ctx, g.ID, false)
	require.NoError(t, err)
	return inventoryFixture{gid: g.ID, itemTy: et.ID}
}

func (f inventoryFixture) item(t *testing.T, name string) EntityOut {
	t.Helper()
	e, err := tRepos.Entities.Create(context.Background(), f.gid, EntityCreate{Name: name, EntityTypeID: f.itemTy})
	require.NoError(t, err)
	return e
}

func requireFieldError(t *testing.T, err error, field string) {
	t.Helper()
	require.Error(t, err)
	require.True(t, validate.IsFieldError(err), "expected field error, got %v", err)
	assert.Contains(t, err.Error(), field)
}

func TestInventory_NeverInventoriedByDefault(t *testing.T) {
	f := newInventoryFixture(t)
	e := f.item(t, "Drill")
	assert.Nil(t, e.LastInventoriedAt)
	assert.Nil(t, e.InventoryStatus)
	assert.Nil(t, e.LastInventoriedBy)

	g, err := tRepos.Groups.GroupCreate(context.Background(), "inventory-default-"+uuid.NewString(), uuid.Nil)
	require.NoError(t, err)
	assert.False(t, g.InventoryEnabled, "the feature is opt-in")
}

func TestInventory_RecordFoundAndMissing(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Drill")

	before := time.Now().Add(-time.Second)
	out, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)
	require.NotNil(t, out.LastInventoriedAt)
	assert.True(t, out.LastInventoriedAt.After(before))
	assert.Equal(t, "found", *out.InventoryStatus)
	require.NotNil(t, out.LastInventoriedBy)
	assert.Equal(t, tUser.ID, out.LastInventoriedBy.ID)
	assert.Equal(t, tUser.Name, out.LastInventoriedBy.Name)
	assert.False(t, out.Archived)

	out, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusMissing, Note: "  not on shelf  "})
	require.NoError(t, err)
	assert.Equal(t, "missing", *out.InventoryStatus)
	assert.False(t, out.Archived, "missing does not archive")

	hist, err := tRepos.Entities.GetInventoryHistory(ctx, f.gid, e.ID)
	require.NoError(t, err)
	require.Len(t, hist, 2)
	assert.Equal(t, "missing", hist[0].Status, "newest first")
	assert.Equal(t, "not on shelf", hist[0].Note)
	assert.Equal(t, "found", hist[1].Status)
	require.NotNil(t, hist[0].User)
	assert.Equal(t, tUser.Name, hist[0].User.Name)
}

func TestInventory_RetireArchives(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Old kettle")

	out, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{
		Status: InventoryStatusRetired, Reason: "broken", Note: "cracked",
		SoldTo: "ignored", SoldPrice: 5,
	})
	require.NoError(t, err)
	assert.True(t, out.Archived)
	assert.Equal(t, "retired", *out.InventoryStatus)
	assert.True(t, out.SoldDate.Time().IsZero(), "only the reason sold fills sale fields")
	assert.Empty(t, out.SoldTo)

	hist, err := tRepos.Entities.GetInventoryHistory(ctx, f.gid, e.ID)
	require.NoError(t, err)
	require.Len(t, hist, 1)
	require.NotNil(t, hist[0].Reason)
	assert.Equal(t, "broken", *hist[0].Reason)
}

func TestInventory_RetireSoldFillsSaleFields(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)

	e := f.item(t, "Bike")
	out, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{
		Status: InventoryStatusRetired, Reason: InventoryReasonSold, Note: "via classifieds",
		SoldTo: " Anna ", SoldPrice: 120.5, SoldDate: types.DateFromString("2026-11-02"),
	})
	require.NoError(t, err)
	assert.True(t, out.Archived)
	assert.Equal(t, "2026-11-02", out.SoldDate.Time().Format(time.DateOnly))
	assert.Equal(t, "Anna", out.SoldTo)
	assert.InDelta(t, 120.5, out.SoldPrice, 0.001)
	assert.Equal(t, "via classifieds", out.SoldNotes)

	// Without a date the sale is dated today.
	// "Today" is the server's local calendar date; the call may cross midnight.
	e2 := f.item(t, "Lamp")
	before := time.Now().Format(time.DateOnly)
	out, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e2.ID, InventoryCheck{
		Status: InventoryStatusRetired, Reason: InventoryReasonSold,
	})
	after := time.Now().Format(time.DateOnly)
	require.NoError(t, err)
	assert.Contains(t, []string{before, after}, out.SoldDate.Time().Format(time.DateOnly))
}

func TestInventory_Validation(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Saw")

	_, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusRetired})
	requireFieldError(t, err, "reason")

	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound, Reason: "sold"})
	requireFieldError(t, err, "reason")

	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusMissing, Note: strings.Repeat("ä", 501)})
	requireFieldError(t, err, "note")

	// Nothing was written by the rejected calls.
	hist, err := tRepos.Entities.GetInventoryHistory(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.Empty(t, hist)
}

func TestInventory_OtherGroupIsNotFound(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	other := newInventoryFixture(t)
	e := f.item(t, "Private")

	_, err := tRepos.Entities.RecordInventory(ctx, other.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.Error(t, err)
	assert.True(t, ent.IsNotFound(err))

	got, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.Nil(t, got.LastInventoriedAt)

	// History of a foreign entity is empty, not leaked.
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)
	hist, err := tRepos.Entities.GetInventoryHistory(ctx, other.gid, e.ID)
	require.NoError(t, err)
	assert.Empty(t, hist)
}

func TestInventory_DueAndStatusFilters(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	never := f.item(t, "A never")
	found := f.item(t, "B found")
	missing := f.item(t, "C missing")

	_, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, found.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, missing.ID, InventoryCheck{Status: InventoryStatusMissing})
	require.NoError(t, err)

	names := func(q EntityQuery) []string {
		t.Helper()
		q.Page, q.PageSize = -1, -1
		res, err := tRepos.Entities.QueryByGroup(ctx, f.gid, q)
		require.NoError(t, err)
		out := make([]string, 0, len(res.Items))
		for _, it := range res.Items {
			out = append(out, it.Name)
		}
		return out
	}

	// Checked just now: only the never-inventoried one is due for "before an hour ago".
	assert.Equal(t, []string{never.Name}, names(EntityQuery{InventoryDueBefore: time.Now().Add(-time.Hour)}))
	// Everything is due for "before tomorrow".
	assert.Len(t, names(EntityQuery{InventoryDueBefore: time.Now().Add(24 * time.Hour)}), 3)

	assert.Equal(t, []string{missing.Name}, names(EntityQuery{InventoryStatus: []string{"missing"}}))
	assert.ElementsMatch(t, []string{found.Name, missing.Name}, names(EntityQuery{InventoryStatus: []string{"found", "missing", "bogus"}}))
	assert.Len(t, names(EntityQuery{InventoryStatus: []string{"bogus"}}), 3, "unknown values are ignored")

	// Ascending puts never-inventoried first; descending puts it last.
	asc := names(EntityQuery{OrderBy: "lastInventoriedAt", OrderDirection: "asc"})
	assert.Equal(t, []string{never.Name, found.Name, missing.Name}, asc)
	desc := names(EntityQuery{OrderBy: "lastInventoriedAt", OrderDirection: "desc"})
	assert.Equal(t, []string{missing.Name, found.Name, never.Name}, desc)

	// The summary carries the latest result.
	res, err := tRepos.Entities.QueryByGroup(ctx, f.gid, EntityQuery{Page: -1, PageSize: -1, InventoryStatus: []string{"missing"}})
	require.NoError(t, err)
	require.Len(t, res.Items, 1)
	require.NotNil(t, res.Items[0].InventoryStatus)
	assert.Equal(t, "missing", *res.Items[0].InventoryStatus)
	assert.NotNil(t, res.Items[0].LastInventoriedAt)
}

func TestInventory_DeletedUserKeepsHistory(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Ladder")

	usr := userFactory()
	usr.DefaultGroupID = f.gid
	u, err := tRepos.Users.Create(ctx, usr)
	require.NoError(t, err)

	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, u.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)
	require.NoError(t, tRepos.Users.Delete(ctx, u.ID))

	got, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.NotNil(t, got.LastInventoriedAt, "the date survives")
	assert.Nil(t, got.LastInventoriedBy)

	hist, err := tRepos.Entities.GetInventoryHistory(ctx, f.gid, e.ID)
	require.NoError(t, err)
	require.Len(t, hist, 1)
	assert.Nil(t, hist[0].User)
}

func TestGroup_InventoryEnabled(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	g, err := tRepos.Groups.GroupByID(ctx, f.gid)
	require.NoError(t, err)

	on := true
	g, err = tRepos.Groups.GroupUpdate(ctx, g.ID, GroupUpdate{Name: g.Name, Currency: "eur", InventoryEnabled: &on})
	require.NoError(t, err)
	assert.True(t, g.InventoryEnabled)

	// Omitted keeps the setting (and leaves external codes alone).
	g, err = tRepos.Groups.GroupUpdate(ctx, g.ID, GroupUpdate{Name: g.Name, Currency: "eur"})
	require.NoError(t, err)
	assert.True(t, g.InventoryEnabled)
	assert.False(t, g.ExternalCodesEnabled)
}

func TestInventory_NoteWithNULIsAFieldError(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Drill")
	_, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound, Note: "a\x00b"})
	require.Error(t, err)
	assert.True(t, validate.IsFieldError(err))
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{
		Status: InventoryStatusRetired, Reason: InventoryReasonSold, SoldTo: "x\x00y",
	})
	require.Error(t, err)
	assert.True(t, validate.IsFieldError(err))
}

// A check that is older than the stored latest check (it started earlier but
// was written later) is kept in the history but doesn't replace the latest
// state.
func TestInventory_OlderCheckDoesNotReplaceLatest(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Ladder")
	_, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)

	// Simulate the newer check having been written by another request.
	future := time.Now().Add(time.Hour)
	require.NoError(t, tClient.Entity.UpdateOneID(e.ID).SetLastInventoriedAt(future).Exec(ctx))

	out, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusMissing})
	require.NoError(t, err)
	require.NotNil(t, out.InventoryStatus)
	assert.Equal(t, InventoryStatusFound, *out.InventoryStatus, "the older check doesn't replace the newer result")
	require.NotNil(t, out.LastInventoriedAt)
	assert.WithinDuration(t, future, *out.LastInventoriedAt, time.Second)

	hist, err := tRepos.Entities.GetInventoryHistory(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.Len(t, hist, 2, "both checks are in the history")
}

// latestAsClient returns the entity's lastInventoriedAt the way a client
// sends it back: from the JSON response.
func latestAsClient(t *testing.T, e EntityOut) string {
	t.Helper()
	if e.LastInventoriedAt == nil {
		return InventoryNeverChecked
	}
	raw, err := json.Marshal(e.LastInventoriedAt)
	require.NoError(t, err)
	var s string
	require.NoError(t, json.Unmarshal(raw, &s))
	return s
}

func inventoryEventCount(t *testing.T, id uuid.UUID) int {
	t.Helper()
	n, err := tClient.InventoryEvent.Query().Where(inventoryevent.EntityID(id)).Count(context.Background())
	require.NoError(t, err)
	return n
}

// A conditional check is only recorded while the latest check is still the
// one the client saw; otherwise nothing changes.
func TestInventory_ConditionalCheck(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Drill")

	// Never checked: "never" matches once.
	seen := latestAsClient(t, e)
	first, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusMissing, IfLatestCheck: seen})
	require.NoError(t, err)
	require.NotNil(t, first.InventoryStatus)
	assert.Equal(t, InventoryStatusMissing, *first.InventoryStatus)
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusMissing, IfLatestCheck: seen})
	require.ErrorIs(t, err, ErrInventoryCheckedMeanwhile)
	assert.Equal(t, 1, inventoryEventCount(t, e.ID))

	// The time from the response matches the stored check.
	seen = latestAsClient(t, first)
	time.Sleep(5 * time.Millisecond)
	second, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusFound, IfLatestCheck: seen})
	require.NoError(t, err)

	// Someone checks it again; the earlier time no longer matches.
	time.Sleep(5 * time.Millisecond)
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusMissing, IfLatestCheck: latestAsClient(t, second)})
	require.ErrorIs(t, err, ErrInventoryCheckedMeanwhile)
	got, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.Equal(t, InventoryStatusFound, *got.InventoryStatus, "the refused check changed nothing")
	assert.Equal(t, 3, inventoryEventCount(t, e.ID))

	// A refused retire does not archive the entity either.
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusRetired, Reason: "lost", IfLatestCheck: InventoryNeverChecked})
	require.ErrorIs(t, err, ErrInventoryCheckedMeanwhile)
	got, err = tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.False(t, got.Archived)
}

func TestInventory_ConditionalCheckInvalidValue(t *testing.T) {
	f := newInventoryFixture(t)
	e := f.item(t, "Saw")
	_, err := tRepos.Entities.RecordInventory(context.Background(), f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusFound, IfLatestCheck: "yesterday"})
	requireFieldError(t, err, "ifLatestCheck")
	assert.Equal(t, 0, inventoryEventCount(t, e.ID))
}

// IfUnchangedSince: refused once the entity was moved or edited.
func TestInventory_ConditionalOnUnchanged(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	shelf := f.item(t, "Shelf")
	other := f.item(t, "Other shelf")
	e, err := tRepos.Entities.Create(ctx, f.gid, EntityCreate{Name: "Hammer", EntityTypeID: f.itemTy, ParentID: shelf.ID})
	require.NoError(t, err)

	seen, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	out, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusFound, IfUnchangedSince: seen.UpdatedAt})
	require.NoError(t, err)

	time.Sleep(5 * time.Millisecond)
	require.NoError(t, tClient.Entity.UpdateOneID(e.ID).SetParentID(other.ID).Exec(ctx))
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusMissing, IfUnchangedSince: out.UpdatedAt})
	require.ErrorIs(t, err, ErrInventoryCheckedMeanwhile)
	got, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.Equal(t, InventoryStatusFound, *got.InventoryStatus)
	assert.Equal(t, 1, inventoryEventCount(t, e.ID))
}

// A retire that a newer check overtook archives nothing.
func TestInventory_OvertakenRetireIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Old radio")
	out, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)
	// A newer check than this server's clock, as if the retire started earlier.
	require.NoError(t, tClient.Entity.UpdateOneID(e.ID).SetLastInventoriedAt(out.LastInventoriedAt.Add(time.Hour)).Exec(ctx))
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusRetired, Reason: InventoryReasonSold, SoldTo: "Someone"})
	require.ErrorIs(t, err, ErrInventoryCheckedMeanwhile)
	got, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.False(t, got.Archived)
	assert.Empty(t, got.SoldTo)
	assert.Equal(t, 1, inventoryEventCount(t, e.ID))
}

// A conditional check never moves the latest check back in time, even when
// it echoes the latest time and this server's clock is behind it.
func TestInventory_ConditionalCheckClockBehind(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Level")
	out, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)
	future := out.LastInventoriedAt.Add(time.Hour)
	require.NoError(t, tClient.Entity.UpdateOneID(e.ID).SetLastInventoriedAt(future).Exec(ctx))
	seen, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)

	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusMissing, IfLatestCheck: latestAsClient(t, seen)})
	require.ErrorIs(t, err, ErrInventoryCheckedMeanwhile)
	got, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.Equal(t, InventoryStatusFound, *got.InventoryStatus)
	assert.WithinDuration(t, future, *got.LastInventoriedAt, time.Millisecond)
}

// The switch turns the feature off on the server too, not only in the UI.
func TestInventory_DisabledCollectionIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newInventoryFixture(t)
	e := f.item(t, "Lamp")
	_, err := tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusFound})
	require.NoError(t, err)

	require.NoError(t, tClient.Group.UpdateOneID(f.gid).SetInventoryEnabled(false).Exec(ctx))
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID, InventoryCheck{Status: InventoryStatusMissing})
	require.ErrorIs(t, err, ErrInventoryDisabled)
	_, err = tRepos.Entities.RecordInventory(ctx, f.gid, tUser.ID, e.ID,
		InventoryCheck{Status: InventoryStatusRetired, Reason: "lost"})
	require.ErrorIs(t, err, ErrInventoryDisabled)
	_, err = tRepos.Entities.GetInventoryHistory(ctx, f.gid, e.ID)
	require.ErrorIs(t, err, ErrInventoryDisabled)
	got, err := tRepos.Entities.GetOneByGroup(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.False(t, got.Archived)
	assert.Equal(t, InventoryStatusFound, *got.InventoryStatus, "recorded data is kept")

	// Turned on again, the history is still there.
	require.NoError(t, tClient.Group.UpdateOneID(f.gid).SetInventoryEnabled(true).Exec(ctx))
	h, err := tRepos.Entities.GetInventoryHistory(ctx, f.gid, e.ID)
	require.NoError(t, err)
	assert.Len(t, h, 1)
}
