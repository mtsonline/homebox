package services

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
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
