package repository_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
)

func reservationDraft(name string, now time.Time) model.Batch {
	return model.Batch{TeamID: 7, OperatorID: 9, CreatedBy: 9, Platform: "baidu", Name: name,
		Targets:             []model.BatchTarget{{CategoryID: 1, TargetCount: 1}},
		Config:              model.BatchConfig{Candidates: []model.BatchCandidate{{RowKey: "row-42", BatchPair: model.BatchPair{CategoryID: 1, MediaAccountID: 12, CompositeOutputID: 42}}}},
		ExecutionSetting:    model.BatchExecutionSetting{ConcurrencyLimit: 1, ExceptionTaskLimit: 1, BetweenGroupPolicy: "pause_on_exception"},
		ConfigurationStatus: model.BatchIncomplete, ExecutionStatus: model.BatchNotStarted,
		Revision: 1, RequestKey: name, RequestHash: strings.Repeat("a", 64), CreatedAt: now, UpdatedAt: now}
}

func TestBatchReservationBlocksQuickCreationAndReleasesOnEdit(t *testing.T) {
	db := isolated(t)
	s := store(db)
	batch := reservationDraft("隔离测试", time.Now().UTC())
	created, err := s.CreateBatch(batch)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("DELETE FROM composite_outputs WHERE id=42").Error; err == nil {
		t.Fatal("reserved output was deleted")
	}
	batch.RequestKey = "competing-draft"
	if _, err = s.CreateBatch(batch); !errors.Is(err, repo.ErrOccupied) {
		t.Fatalf("competing draft = %v", err)
	}
	if _, err = s.Create(task("quick", 42, 1)); !errors.Is(err, repo.ErrOccupied) {
		t.Fatalf("quick create against draft = %v", err)
	}
	created.Config.Candidates = []model.BatchCandidate{}
	if _, err = s.EditBatch(created, created.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Create(task("quick", 42, 1)); err != nil {
		t.Fatalf("quick create after release = %v", err)
	}
	if _, err = s.CreateBatch(batch); !errors.Is(err, repo.ErrOccupied) {
		t.Fatalf("draft against hard occupancy = %v", err)
	}
}

func TestBatchReservationMigrationBackfillsEarliestDraft(t *testing.T) {
	db := isolatedBeforeBatchExecution(t)
	applyFileMigration(t, db, "20261125_117_publication_batch_execution.sql")
	applyFileMigration(t, db, "20261125_118_publication_plan.sql")
	applyFileMigration(t, db, "20261130_127_publication_window_free_checks.sql")
	now := time.Now().UTC()
	newest := reservationDraft("较晚的存量批次", now.Add(time.Minute))
	earliest := reservationDraft("最早的存量批次", now)
	if err := db.Create(&newest).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&earliest).Error; err != nil {
		t.Fatal(err)
	}
	applyFileMigration(t, db, "20261208_128_publication_batch_reservation.sql")
	occupancy, err := store(db).OutputOccupancies("baidu", []int64{42})
	if err != nil || len(occupancy) != 1 || occupancy[0].BatchID != earliest.ID || occupancy[0].Hard {
		t.Fatalf("historical reservation = %+v %v", occupancy, err)
	}
}

func TestBatchReservationAndQuickCreateHaveOneWinner(t *testing.T) {
	s := store(isolated(t))
	batch := reservationDraft("并发批次", time.Now().UTC())
	ready := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-ready
		_, err := s.CreateBatch(batch)
		results <- err
	}()
	go func() {
		<-ready
		_, err := s.Create(task("quick", 42, 1))
		results <- err
	}()
	close(ready)
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, repo.ErrOccupied) || b == nil && errors.Is(a, repo.ErrOccupied)) {
		t.Fatalf("concurrent soft/hard attempts = %v, %v", a, b)
	}
	occupancy, err := s.OutputOccupancies("baidu", []int64{42})
	if err != nil || len(occupancy) != 1 || occupancy[0].Hard == (occupancy[0].BatchID != 0) {
		t.Fatalf("expected exactly one committed occupancy = %+v %v", occupancy, err)
	}
}

func TestDeletingUnpublishedBatchReleasesOnlyItsReservations(t *testing.T) {
	s, _ := executionStore(t)
	now := time.Now().UTC()
	batch, err := s.CreateBatch(reservationDraft("待删除批次", now))
	if err != nil {
		t.Fatal(err)
	}
	command := repo.BatchCommand{Action: "delete", ExpectedRevision: batch.Revision, Reason: "删除未发布批次"}
	if _, err = s.ControlBatch(batch.ID, 10, command, now); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("another operator changed the draft: %v", err)
	}
	if _, err = s.Create(task("quick", 42, 1)); !errors.Is(err, repo.ErrOccupied) {
		t.Fatalf("rejected deletion lost reservation: %v", err)
	}
	if _, err = s.ControlBatch(batch.ID, 9, command, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Create(task("quick", 42, 1)); err != nil {
		t.Fatalf("deletion did not release reservation: %v", err)
	}
}
