package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestManifestFreezeGuardsCurrentUncancelledLease(t *testing.T) {
	db, mock := newMockGORM(t)
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT execution_manifest_json = CAST(? AS JSON) FROM compose_tasks WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND cancel_requested = 0 AND lease_expires_at > NOW(3) FOR UPDATE")).WithArgs("{}", int64(1), int64(9), 1).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	if err := freezeComposeManifest(db, 1, 9, 1, json.RawMessage(`{}`)); !errors.Is(err, ErrComposeCommitLost) {
		t.Fatalf("err=%v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestManifestFreezeComparesExistingWithoutReplacingAndPreservesDBErrors(t *testing.T) {
	dbFailure := errors.New("temporary DB failure")
	for _, test := range []struct {
		name     string
		match    bool
		queryErr error
		wantErr  error
	}{
		{name: "same", match: true},
		{name: "changed", wantErr: ErrComposeManifestChanged},
		{name: "DB failure", queryErr: dbFailure, wantErr: dbFailure},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, mock := newMockGORM(t)
			mock.ExpectBegin()
			raw := json.RawMessage(`{"candidate":1}`)
			query := mock.ExpectQuery("SELECT execution_manifest_json").WithArgs(string(raw), int64(1), int64(9), 1)
			if test.queryErr != nil {
				query.WillReturnError(test.queryErr)
			} else {
				query.WillReturnRows(sqlmock.NewRows([]string{"matches"}).AddRow(test.match))
			}
			if test.wantErr == nil {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			if err := freezeComposeManifest(db, 1, 9, 1, raw); !errors.Is(err, test.wantErr) {
				t.Fatalf("error=%v want=%v", err, test.wantErr)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
