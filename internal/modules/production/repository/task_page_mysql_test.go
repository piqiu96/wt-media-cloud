package repository

import (
	"github.com/DATA-DOG/go-sqlmock"
	"testing"
)

func TestBatchActionSkipCountsAreAggregatedWithoutLoadingRows(t *testing.T) {
	db, mock := newMockGORM(t)
	mock.ExpectQuery(`SELECT COALESCE\(SUM`).WithArgs("worker_interrupted", "execution_failed", "storage_error", "task_timeout", "input_preparation_failed", int64(8)).WillReturnRows(sqlmock.NewRows([]string{"hard_failure", "wrong_retry_state", "cancel_requested", "terminal"}).AddRow(2, 3, 1, 4))
	retry, cancel, err := batchActionSkips(db, 8)
	if err != nil || len(retry) != 2 || retry[0].Count != 2 || retry[0].Reason != "不可恢复的失败" || retry[1].Count != 3 || len(cancel) != 2 || cancel[0].Count != 1 || cancel[1].Count != 4 {
		t.Fatalf("retry=%+v cancel=%+v err=%v", retry, cancel, err)
	}
	assertExpectations(t, mock)
}
