package repository_test

import (
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"testing"
)

func TestLiveCoverReclaimRequiresSettledPublication(t *testing.T) {
	db := isolated(t)
	s := store(db)
	row, err := s.Create(task("cover-retention", 42, 1))
	if err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		allowed, err := repo.CoverReclaimEligible(db, 1)
		if err != nil || allowed != want {
			t.Fatalf("allowed=%t want=%t err=%v", allowed, want, err)
		}
	}
	check(false)
	for _, status := range []model.Status{model.StatusFailed, model.StatusReviewing, model.StatusCancelled} {
		if err := db.Model(&model.Task{}).Where("id=?", row.ID).UpdateColumn("status", status).Error; err != nil {
			t.Fatal(err)
		}
		check(status == model.StatusCancelled)
	}
	batch := model.Batch{TeamID: 7, OperatorID: 9, Platform: "baidu", Name: "retention fixture", ExecutionStatus: model.BatchNotStarted,
		ConfigurationStatus: model.BatchIncomplete, CreatedBy: 9, RequestKey: "cover-retention-batch", Revision: 1, Targets: []model.BatchTarget{{CategoryID: 1, TargetCount: 1}}, ExecutionSetting: model.BatchExecutionSetting{ConcurrencyLimit: 1, ExceptionTaskLimit: 1, BetweenGroupPolicy: "auto_continue"}}
	if err := db.Create(&batch).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO publication_batch_file(batch_id,file_id) VALUES (?,1)", batch.ID).Error; err != nil {
		t.Fatal(err)
	}
	check(false)
	if err := db.Model(&batch).UpdateColumn("execution_status", model.BatchEnded).Error; err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := db.Model(&model.Task{}).Where("id=?", row.ID).UpdateColumn("check_retry_available", true).Error; err != nil {
		t.Fatal(err)
	}
	check(false)
}
