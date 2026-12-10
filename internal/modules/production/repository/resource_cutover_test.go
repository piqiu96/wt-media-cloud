package repository

import (
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRetiredOutputReferencesIdentifyDeletionBlocker(t *testing.T) {
	sources := []struct{ table, name string }{
		{"publication_batch_reservation", "发布批次预占"},
		{"publication_task", "发布任务"},
		{"work", "已公开作品"},
	}
	for index, source := range sources {
		t.Run(source.table, func(t *testing.T) {
			db, mock := newMockGORM(t)
			for position, current := range sources[:index+1] {
				rows := sqlmock.NewRows([]string{"composite_output_id"})
				if position == index {
					rows.AddRow(42)
				}
				mock.ExpectQuery("SELECT composite_output_id FROM `" + current.table + "`").WillReturnRows(rows)
			}
			if err := checkRetiredOutputReferences(db, []any{42}); err == nil || !strings.Contains(err.Error(), source.name) {
				t.Fatalf("missing reference source in error: %v", err)
			}
			assertExpectations(t, mock)
		})
	}
}
