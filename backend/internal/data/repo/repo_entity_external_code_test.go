package repo

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/sysadminsmedia/homebox/backend/internal/data/ent"
	"github.com/sysadminsmedia/homebox/backend/internal/sys/validate"
)

func createWithCode(t *testing.T, gid uuid.UUID, name, code string, isLocation bool) (EntityOut, error) {
	t.Helper()
	et, err := tRepos.EntityTypes.GetDefault(context.Background(), gid, isLocation)
	require.NoError(t, err)
	return tRepos.Entities.Create(context.Background(), gid, EntityCreate{Name: name, EntityTypeID: et.ID, ExternalCode: code})
}

func TestExternalCode_SharedByItemsAndLocationsOfOneGroup(t *testing.T) {
	ctx := context.Background()
	other, err := tRepos.Groups.GroupCreate(ctx, "external-code-other", uuid.Nil)
	require.NoError(t, err)

	code := "https://example.com/tag?id=" + strings.Repeat("7", 7089)
	_, err = createWithCode(t, tGroup.ID, "peas, kitchen", code+"\r\n", false)
	require.NoError(t, err)
	_, err = createWithCode(t, tGroup.ID, "peas, basement", code, true)
	require.NoError(t, err)
	_, err = createWithCode(t, other.ID, "peas, neighbour", code, false)
	require.NoError(t, err)

	found, err := tRepos.Entities.QueryByExternalCode(ctx, tGroup.ID, " "+code+"\t")
	require.NoError(t, err)
	assert.Equal(t, []string{"peas, basement", "peas, kitchen"}, lo.Map(found, func(e EntitySummary, _ int) string { return e.Name }))

	for _, unknown := range []string{"", "  ", "nope"} {
		found, err = tRepos.Entities.QueryByExternalCode(ctx, tGroup.ID, unknown)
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

func TestExternalCode_RejectsHomeboxLinks(t *testing.T) {
	id := uuid.NewString()
	for code, isLink := range map[string]bool{
		"https://homebox.local/item/" + id:             true,
		"https://homebox.local/sub/location/" + id:     true,
		"homebox.local:3100/a/000-001":                 true,
		"https://homebox.local/item/" + id + "/edit?x": true,
		"https://shop.example/item/12345":              false,
		"https://shop.example/?next=/a/1":              false,
		"4006381333931":                                false,
		"aruco:5x5_1000:17":                            false,
	} {
		_, err := createWithCode(t, tGroup.ID, "link rule", code, false)
		assert.Equal(t, isLink, validate.IsFieldError(err), code)
		assert.Equal(t, isLink, err != nil, code)
	}
}

func TestExternalCode_UniqueIsChosenPerCode(t *testing.T) {
	ctx := context.Background()
	create := func(name, code string, unique bool) (EntityOut, error) {
		et, err := tRepos.EntityTypes.GetDefault(ctx, tGroup.ID, false)
		require.NoError(t, err)
		return tRepos.Entities.Create(ctx, tGroup.ID, EntityCreate{Name: name, EntityTypeID: et.ID, ExternalCode: code, ExternalCodeUnique: unique})
	}
	assertTaken := func(err error) {
		t.Helper()
		var taken *validate.RequestError
		require.ErrorAs(t, err, &taken)
		assert.Equal(t, http.StatusConflict, taken.Status)
	}

	box, err := create("box", "unique-1", true)
	require.NoError(t, err)
	for _, unique := range []bool{true, false} {
		_, err = create("other box", "unique-1\n", unique)
		assertTaken(err)
	}

	peas, err := create("peas", "shared-1", false)
	require.NoError(t, err)
	_, err = create("more peas", "shared-1", false)
	require.NoError(t, err)
	_, err = create("last peas", "shared-1", true)
	assertTaken(err)

	code := "unique-1"
	assertTaken(tRepos.Entities.Patch(ctx, tGroup.ID, peas.ID, EntityPatch{ExternalCode: &code}))
	_, err = tRepos.Entities.UpdateByGroup(ctx, tGroup.ID, EntityUpdate{ID: peas.ID, Name: "peas", EntityTypeID: peas.EntityType.ID, ExternalCode: &code})
	assertTaken(err)

	_, err = tRepos.Entities.CreateFromTemplate(ctx, tGroup.ID, EntityCreateFromTemplate{Name: "from template", EntityTypeID: box.EntityType.ID, Quantity: 1, ExternalCode: code})
	assertTaken(err)
	require.ErrorContains(t, err, `"box" already has this external code`)
	copied, err := tRepos.Entities.Duplicate(ctx, tGroup.ID, box.ID, DuplicateOptions{})
	require.NoError(t, err)
	assert.Empty(t, copied.ExternalCode)

	require.NoError(t, tRepos.Entities.Patch(ctx, tGroup.ID, box.ID, EntityPatch{ExternalCode: &code, ExternalCodeUnique: true}))
	require.NoError(t, tRepos.Entities.Patch(ctx, tGroup.ID, box.ID, EntityPatch{}))
	box, err = tRepos.Entities.GetOne(ctx, box.ID)
	require.NoError(t, err)
	assert.True(t, box.ExternalCodeUnique)

	err = tClient.Entity.Create().SetName("race").SetGroupID(tGroup.ID).SetEntityTypeID(box.EntityType.ID).
		SetExternalCode(code).SetExternalCodeUnique(true).Exec(ctx)
	assert.True(t, ent.IsConstraintError(err))
	for range 2 {
		_, err = create("no code", "", true)
		require.NoError(t, err)
	}
}

func TestExternalCode_ExactMatchComesFirstInSearch(t *testing.T) {
	for name, code := range map[string]string{"a tool with pin-1 in the name": "", "b other": "pin-10", "z exact": "pin-1"} {
		_, err := createWithCode(t, tGroup.ID, name, code, false)
		require.NoError(t, err)
	}

	for _, direction := range []string{"asc", "desc"} {
		found, err := tRepos.Entities.QueryByGroup(context.Background(), tGroup.ID, EntityQuery{Search: "pin-1", OrderDirection: direction, Page: 1, PageSize: 2})
		require.NoError(t, err)
		assert.Equal(t, 3, found.Total)
		assert.Equal(t, "z exact", found.Items[0].Name)
	}
}
