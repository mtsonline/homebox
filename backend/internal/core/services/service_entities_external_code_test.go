package services

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/sysadminsmedia/homebox/backend/internal/data/repo"
)

func TestCsvImport_ExternalCodeBlankKeepsTheStoredOne(t *testing.T) {
	ctx := context.Background()
	group, err := tRepos.Groups.GroupCreate(ctx, "external-code-csv", uuid.Nil)
	require.NoError(t, err)

	for _, step := range []struct{ cell, want string }{{"ABC-1", "ABC-1"}, {"", "ABC-1"}, {"ABC-2", "ABC-2"}} {
		csv := "HB.import_ref,HB.location,HB.name,HB.external_code\nref-1,Shelf,Drill," + step.cell + "\n"
		_, err := tSvc.Entities.CsvImport(ctx, group.ID, strings.NewReader(csv))
		require.NoError(t, err)
		e, err := tRepos.Entities.GetByRef(ctx, group.ID, "ref-1")
		require.NoError(t, err)
		require.Equal(t, step.want, e.ExternalCode)
	}
}

func TestCsvImport_FailureNamesTheLineAndLeavesNoItem(t *testing.T) {
	ctx := context.Background()
	group, err := tRepos.Groups.GroupCreate(ctx, "external-code-csv-error", uuid.Nil)
	require.NoError(t, err)

	csv := "HB.location,HB.name,HB.external_code\nShelf,Drill,ABC-1\nShelf,Saw,https://homebox.local/a/000-001\nShelf,Lamp,ABC-3\n"
	_, err = tSvc.Entities.CsvImport(ctx, group.ID, strings.NewReader(csv))
	require.EqualError(t, err, "stopped at data row 2 (rows before it may already be imported, without their parent links): Homebox links cannot be used as external codes")

	items, err := tRepos.Entities.QueryByGroup(ctx, group.ID, repo.EntityQuery{Page: -1, PageSize: -1})
	require.NoError(t, err)
	require.Len(t, items.Items, 1)
	require.Equal(t, "Drill", items.Items[0].Name)
}

func TestCsvImport_UniqueDefaultRefusesADuplicateLine(t *testing.T) {
	ctx := context.Background()
	group, err := tRepos.Groups.GroupCreate(ctx, "external-code-csv-unique", uuid.Nil)
	require.NoError(t, err)
	enabled, unique := true, true
	_, err = tRepos.Groups.GroupUpdate(ctx, group.ID, repo.GroupUpdate{Name: group.Name, Currency: "USD", ExternalCodesEnabled: &enabled, ExternalCodesUniqueDefault: &unique})
	require.NoError(t, err)

	csv := "HB.location,HB.name,HB.external_code\nShelf,Drill,TAG-1\nShelf,Saw,TAG-1\n"
	_, err = tSvc.Entities.CsvImport(ctx, group.ID, strings.NewReader(csv))
	require.EqualError(t, err, `stopped at data row 2 (rows before it may already be imported, without their parent links): "Drill" already has this external code`)

	items, err := tRepos.Entities.QueryByGroup(ctx, group.ID, repo.EntityQuery{Page: -1, PageSize: -1})
	require.NoError(t, err)
	require.Len(t, items.Items, 1)
	require.True(t, items.Items[0].ExternalCodeUnique)
}
