package repo

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sysadminsmedia/homebox/backend/internal/sys/validate"
)

// codesGroup returns a new group with external codes turned on.
func codesGroup(t *testing.T, uniqueDefault bool) uuid.UUID {
	t.Helper()
	g, err := tRepos.Groups.GroupCreate(context.Background(), "external-codes-"+uuid.NewString()[:8], uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(g.ID).
		SetExternalCodesEnabled(true).SetExternalCodesUniqueDefault(uniqueDefault).Exec(context.Background()))
	return g.ID
}

func createWithCode(t *testing.T, gid uuid.UUID, name, code string, isLocation bool) (EntityOut, error) {
	t.Helper()
	et, err := tRepos.EntityTypes.GetDefault(context.Background(), gid, isLocation)
	require.NoError(t, err)
	return tRepos.Entities.Create(context.Background(), gid, EntityCreate{Name: name, EntityTypeID: et.ID, ExternalCode: code})
}

func TestExternalCode_SharedByItemsAndLocationsOfOneGroup(t *testing.T) {
	ctx := context.Background()
	gid := codesGroup(t, false)
	other := codesGroup(t, false)

	code := "https://example.com/tag?id=" + strings.Repeat("7", 7089)
	_, err := createWithCode(t, gid, "peas, kitchen", code+"\r\n", false)
	require.NoError(t, err)
	_, err = createWithCode(t, gid, "peas, basement", code, true)
	require.NoError(t, err)
	_, err = createWithCode(t, other, "peas, neighbour", code, false)
	require.NoError(t, err)

	found, err := tRepos.Entities.QueryByExternalCode(ctx, gid, " "+code+"\t")
	require.NoError(t, err)
	assert.Equal(t, []string{"peas, basement", "peas, kitchen"}, lo.Map(found, func(e EntitySummary, _ int) string { return e.Name }))

	for _, unknown := range []string{"", "  ", "nope"} {
		found, err = tRepos.Entities.QueryByExternalCode(ctx, gid, unknown)
		require.NoError(t, err)
		assert.Empty(t, found)
	}
}

func TestExternalCode_UpdateAndPatchKeepItUnlessSent(t *testing.T) {
	ctx := context.Background()
	e, err := createWithCode(t, tGroup.ID, "keeps its code", "keep-me", false)
	require.NoError(t, err)

	e, err = tRepos.Entities.UpdateByGroup(ctx, tGroup.ID, EntityUpdate{ID: e.ID, Name: e.Name, EntityTypeID: e.EntityType.ID})
	require.NoError(t, err)
	assert.Equal(t, "keep-me", e.ExternalCode)

	for _, code := range []string{"patched", ""} {
		require.NoError(t, tRepos.Entities.Patch(ctx, tGroup.ID, e.ID, EntityPatch{ExternalCode: &code}))
		e, err = tRepos.Entities.GetOne(ctx, e.ID)
		require.NoError(t, err)
		assert.Equal(t, code, e.ExternalCode)
	}
}

// The cases are shared with the frontend's isHomeboxLink test.
func TestExternalCode_RejectsHomeboxLinks(t *testing.T) {
	raw, err := os.ReadFile("testdata/homebox_links.json")
	require.NoError(t, err)
	var fixture struct{ Links, NotLinks []string }
	require.NoError(t, json.Unmarshal(raw, &fixture))
	require.NotEmpty(t, fixture.Links)
	require.NotEmpty(t, fixture.NotLinks)
	gid := codesGroup(t, false)
	for _, c := range []struct {
		codes  []string
		isLink bool
	}{{fixture.Links, true}, {fixture.NotLinks, false}} {
		for _, code := range c.codes {
			_, err := createWithCode(t, gid, "link rule", code, false)
			assert.Equal(t, c.isLink, validate.IsFieldError(err), code)
			assert.Equal(t, c.isLink, err != nil, code)
		}
	}
}

func TestExternalCode_ExactMatchComesFirstInSearch(t *testing.T) {
	gid := codesGroup(t, false)
	for name, code := range map[string]string{"a tool with pin-1 in the name": "", "b other": "pin-10", "z exact": "pin-1"} {
		_, err := createWithCode(t, gid, name, code, false)
		require.NoError(t, err)
	}

	for _, direction := range []string{"asc", "desc"} {
		found, err := tRepos.Entities.QueryByGroup(context.Background(), gid, EntityQuery{Search: "pin-1", OrderDirection: direction, Page: 1, PageSize: 2})
		require.NoError(t, err)
		assert.Equal(t, 3, found.Total)
		assert.Equal(t, "z exact", found.Items[0].Name)
	}
}

func TestExternalCode_UniqueCodesBelongToOneEntity(t *testing.T) {
	ctx := context.Background()
	gid := codesGroup(t, false)
	yes, no := true, false
	et, err := tRepos.EntityTypes.GetDefault(ctx, gid, false)
	require.NoError(t, err)
	create := func(name, code string, unique *bool) (EntityOut, error) {
		return tRepos.Entities.Create(ctx, gid, EntityCreate{Name: name, EntityTypeID: et.ID, ExternalCode: code, ExternalCodeUnique: unique})
	}

	// Shared codes: any number of entities.
	a, err := create("peas 1", "4006381333931", nil)
	require.NoError(t, err)
	assert.False(t, a.ExternalCodeUnique, "the collection's default is off")
	_, err = create("peas 2", "4006381333931", &no)
	require.NoError(t, err)
	// A unique code can't be taken while others share it.
	_, err = create("peas 3", "4006381333931", &yes)
	require.True(t, validate.IsFieldError(err), "%v", err)

	// A unique code: nobody else, shared or unique.
	tag, err := create("drill", "TAG-1", &yes)
	require.NoError(t, err)
	assert.True(t, tag.ExternalCodeUnique)
	for _, unique := range []*bool{nil, &no, &yes} {
		_, err = create("saw", "TAG-1", unique)
		require.True(t, validate.IsFieldError(err), "%v", err)
	}
	other, err := create("saw", "TAG-2", nil)
	require.NoError(t, err)
	code := "TAG-1"
	err = tRepos.Entities.Patch(ctx, gid, other.ID, EntityPatch{ExternalCode: &code})
	require.True(t, validate.IsFieldError(err), "%v", err)

	// Changing only the code keeps the entity's unique setting.
	code = "TAG-9"
	require.NoError(t, tRepos.Entities.Patch(ctx, gid, tag.ID, EntityPatch{ExternalCode: &code}))
	got, err := tRepos.Entities.GetOne(ctx, tag.ID)
	require.NoError(t, err)
	assert.Equal(t, "TAG-9", got.ExternalCode)
	// TAG-1 is free again.
	_, err = create("saw 2", "TAG-1", &yes)
	require.NoError(t, err)

	// The unique setting alone can be changed; an empty code is never unique.
	require.NoError(t, tRepos.Entities.Patch(ctx, gid, tag.ID, EntityPatch{ExternalCodeUnique: &no}))
	got, err = tRepos.Entities.GetOne(ctx, tag.ID)
	require.NoError(t, err)
	assert.False(t, got.ExternalCodeUnique)
	empty := ""
	require.NoError(t, tRepos.Entities.Patch(ctx, gid, tag.ID, EntityPatch{ExternalCode: &empty, ExternalCodeUnique: &yes}))
	got, err = tRepos.Entities.GetOne(ctx, tag.ID)
	require.NoError(t, err)
	assert.False(t, got.ExternalCodeUnique)
}

func TestExternalCode_CollectionDefaultForNewCodes(t *testing.T) {
	ctx := context.Background()
	gid := codesGroup(t, true)
	a, err := createWithCode(t, gid, "drill", "TAG-1", false)
	require.NoError(t, err)
	assert.True(t, a.ExternalCodeUnique)
	_, err = createWithCode(t, gid, "saw", "TAG-1", false)
	require.True(t, validate.IsFieldError(err), "%v", err)

	// A code set later by patch (the scanner) gets the default too.
	b, err := createWithCode(t, gid, "saw", "", false)
	require.NoError(t, err)
	code := "TAG-2"
	require.NoError(t, tRepos.Entities.Patch(ctx, gid, b.ID, EntityPatch{ExternalCode: &code}))
	got, err := tRepos.Entities.GetOne(ctx, b.ID)
	require.NoError(t, err)
	assert.True(t, got.ExternalCodeUnique)

	// Unticked for one entity, it stays so while the code doesn't change.
	no := false
	got, err = tRepos.Entities.UpdateByGroup(ctx, gid, EntityUpdate{ID: b.ID, Name: b.Name, EntityTypeID: b.EntityType.ID, ExternalCode: &code, ExternalCodeUnique: &no})
	require.NoError(t, err)
	assert.False(t, got.ExternalCodeUnique)
	got, err = tRepos.Entities.UpdateByGroup(ctx, gid, EntityUpdate{ID: b.ID, Name: "saw, renamed", EntityTypeID: b.EntityType.ID, ExternalCode: &code})
	require.NoError(t, err)
	assert.False(t, got.ExternalCodeUnique)
}

func TestExternalCode_RefusedUpdateChangesNothing(t *testing.T) {
	ctx := context.Background()
	gid := codesGroup(t, true)
	_, err := createWithCode(t, gid, "drill", "TAG-1", false)
	require.NoError(t, err)
	b, err := createWithCode(t, gid, "saw", "TAG-2", false)
	require.NoError(t, err)

	code := "TAG-1"
	_, err = tRepos.Entities.UpdateByGroup(ctx, gid, EntityUpdate{ID: b.ID, Name: "renamed", EntityTypeID: b.EntityType.ID, ExternalCode: &code})
	require.True(t, validate.IsFieldError(err), "%v", err)
	got, err := tRepos.Entities.GetOne(ctx, b.ID)
	require.NoError(t, err)
	assert.Equal(t, "saw", got.Name)
	assert.Equal(t, "TAG-2", got.ExternalCode)
}

func TestExternalCode_IgnoredWhileTurnedOff(t *testing.T) {
	ctx := context.Background()
	gid := codesGroup(t, false)
	_, err := createWithCode(t, gid, "drill", "ZQX-CODE-7", false)
	require.NoError(t, err)
	require.NoError(t, tClient.Group.UpdateOneID(gid).SetExternalCodesEnabled(false).Exec(ctx))

	found, err := tRepos.Entities.QueryByExternalCode(ctx, gid, "ZQX-CODE-7")
	require.NoError(t, err)
	assert.Empty(t, found)
	res, err := tRepos.Entities.QueryByGroup(ctx, gid, EntityQuery{Search: "ZQX-CODE-7", Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Zero(t, res.Total)
	res, err = tRepos.Entities.QueryByGroup(ctx, gid, EntityQuery{Search: "drill", Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Total)

	require.NoError(t, tClient.Group.UpdateOneID(gid).SetExternalCodesEnabled(true).Exec(ctx))
	res, err = tRepos.Entities.QueryByGroup(ctx, gid, EntityQuery{Search: "ZQX-CODE-7", Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Total)
}

func TestExternalCode_LookupNamesWhereEachOneIs(t *testing.T) {
	ctx := context.Background()
	gid := codesGroup(t, false)
	shelf, err := createWithCode(t, gid, "Shelf", "", true)
	require.NoError(t, err)
	et, err := tRepos.EntityTypes.GetDefault(ctx, gid, false)
	require.NoError(t, err)
	_, err = tRepos.Entities.Create(ctx, gid, EntityCreate{Name: "Peas", EntityTypeID: et.ID, ParentID: shelf.ID, ExternalCode: "4006381333931"})
	require.NoError(t, err)
	found, err := tRepos.Entities.QueryByExternalCode(ctx, gid, "4006381333931")
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.NotNil(t, found[0].Parent)
	assert.Equal(t, "Shelf", found[0].Parent.Name)
}

// Another group's entity is never changed (Patch leaves it untouched, as for
// every other field), and its code doesn't take part in the unique check.
func TestExternalCode_OtherGroupsEntityIsNotTouched(t *testing.T) {
	ctx := context.Background()
	mine := codesGroup(t, false)
	theirs := codesGroup(t, true)
	foreign, err := createWithCode(t, theirs, "their drill", "TAG-1", false)
	require.NoError(t, err)
	_, err = createWithCode(t, mine, "my drill", "TAG-1", false)
	require.NoError(t, err)

	code := "TAG-1"
	for _, patch := range []EntityPatch{{ExternalCode: &code}, {ExternalCodeUnique: lo.ToPtr(false)}} {
		require.NoError(t, tRepos.Entities.Patch(ctx, mine, foreign.ID, patch))
	}
	got, err := tRepos.Entities.GetOne(ctx, foreign.ID)
	require.NoError(t, err)
	assert.True(t, got.ExternalCodeUnique)
}

// Entities from before the migration have a NULL code.
func TestExternalCode_UniqueOnlyChangeWithNullCode(t *testing.T) {
	ctx := context.Background()
	gid := codesGroup(t, false)
	e, err := createWithCode(t, gid, "old drill", "", false)
	require.NoError(t, err)
	require.NoError(t, tClient.Entity.UpdateOneID(e.ID).ClearExternalCode().Exec(ctx))
	require.NoError(t, tRepos.Entities.Patch(ctx, gid, e.ID, EntityPatch{ExternalCodeUnique: lo.ToPtr(true)}))
	got, err := tRepos.Entities.GetOne(ctx, e.ID)
	require.NoError(t, err)
	assert.Empty(t, got.ExternalCode)
	assert.False(t, got.ExternalCodeUnique, "no code, never unique")
}
