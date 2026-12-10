package repository_test

import (
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func TestPlanPendingPageUsesScheduledAppointmentForVerificationDeadline(t *testing.T) {
	s, p, batches, _, now := settledPlan(t, 1, 0)
	appointment := now.Add(time.Hour).Truncate(time.Microsecond)
	s.PlanClock = func() time.Time { return now }
	if err := s.DB.Model(&model.Task{}).Where("batch_id=?", batches[0].ID).UpdateColumns(map[string]any{
		"status": model.StatusScheduled, "scheduled_publish_at": appointment,
		"accepted_at": now.Add(-48 * time.Hour), "check_stopped_at": nil,
	}).Error; err != nil {
		t.Fatal(err)
	}
	pending := true
	rows, total, err := s.PlanBatchPage(p.ID, 1, 10, "", &pending)
	if err != nil || total != 0 || len(rows) != 0 {
		t.Errorf("future appointment counted as pending: total=%d items=%d %v", total, len(rows), err)
	}
	pending = false
	rows, total, err = s.PlanBatchPage(p.ID, 1, 10, "", &pending)
	if err != nil || total != 2 || len(rows) != 2 || rows[0].ID != batches[0].ID {
		t.Errorf("future appointment missing from complement: total=%d items=%d %v", total, len(rows), err)
	}
	now = appointment.Add(model.PublicCheckLifetime)
	pending = true
	rows, total, err = s.PlanBatchPage(p.ID, 1, 10, "", &pending)
	if err != nil || total != 1 || len(rows) != 1 || rows[0].ID != batches[0].ID {
		t.Fatalf("expired appointment missing from pending: total=%d items=%d %v", total, len(rows), err)
	}
}
