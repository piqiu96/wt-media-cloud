package repository

import (
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func TestManualClaimStatusNineStateRules(t *testing.T) {
	if !manualClaimStatus(model.Task{Status: model.StatusPending}) {
		t.Fatal("pending task must allow manual claim")
	}
	if !manualClaimStatus(model.Task{Status: model.StatusFailed}) {
		t.Fatal("failed task must allow manual claim")
	}
	if manualClaimStatus(model.Task{Status: model.StatusRunning}) || manualClaimStatus(model.Task{Status: model.StatusUncertain}) {
		t.Fatal("running or uncertain task must not allow manual claim")
	}
}

func TestAttemptDispositionMigratedAwaitingHumanFailedIsSafe(t *testing.T) {
	now := time.Now().UTC()
	migrated := model.Attempt{
		Status:        model.AttemptStatusInterrupted,
		ResolvedAt:    &now,
		SceneClosedAt: &now,
	}
	if got := attemptDisposition(migrated, true); got != model.StatusFailed {
		t.Fatalf("expected migrated pre-submit interrupted attempt disposition=failed, got %q", got)
	}
	if !safeFailedAttempt(model.Task{Status: model.StatusFailed}, migrated) {
		t.Fatal("migrated pre-submit failed attempt must be safe for edit/retry/cancel")
	}
}

func TestAttemptDispositionManualReceiptRequiresClosedSceneForSettlement(t *testing.T) {
	now := time.Now().UTC()
	autoSubmit := false
	hash := "abc123"
	a := model.Attempt{
		Status:        model.AttemptStatusCompleted,
		ResultHash:    &hash,
		Input:         model.ExecutionInput{AutoSubmit: &autoSubmit},
		ManualReceipt: &model.ManualReceipt{ID: "123456"},
	}
	// Before window closes: API public verification (requireClosed=false) can read disposition,
	// but OriginalAttempt settlement (requireClosed=true) must NOT report scene_resolved yet.
	if got := attemptDisposition(a, false); got != model.StatusReviewing {
		t.Fatalf("expected unclosed manual receipt disposition(requireClosed=false)=reviewing, got %q", got)
	}
	if got := attemptDisposition(a, true); got != "" {
		t.Fatalf("expected unclosed manual receipt disposition(requireClosed=true)='', got %q", got)
	}
	a.SceneClosedAt = &now
	if got := attemptDisposition(a, true); got != model.StatusReviewing {
		t.Fatalf("expected closed manual receipt disposition(requireClosed=true)=reviewing, got %q", got)
	}
}
