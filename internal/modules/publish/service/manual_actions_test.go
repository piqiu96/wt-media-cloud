package service

import (
	"slices"
	"testing"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func TestManualPublicationActionProjection(t *testing.T) {
	team := identity.TeamID(7)
	owner := identity.PublicUser{ID: 9, TeamID: &team, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	other := owner
	other.ID++
	task := model.Task{OperatorID: 9, Platform: "baidu", Status: model.StatusPending, ManualPublishReady: true, CanCancel: true}
	decorateStandaloneManualActions(owner, &task)
	if task.AllowedActions == nil || !slices.Equal(*task.AllowedActions, []string{"manual_publish", "edit", "start", "cancel"}) {
		t.Fatalf("pending standalone actions: %v", task.AllowedActions)
	}
	batch := model.Batch{OperatorID: 9, TeamID: 7, ExecutionStatus: model.BatchPaused}
	decorateBatchTask(owner, batch, &task)
	if !slices.Contains(*task.AllowedActions, "manual_publish") {
		t.Fatalf("paused batch fallback missing: %v", *task.AllowedActions)
	}
	decorateBatchTask(other, batch, &task)
	if slices.Contains(*task.AllowedActions, "manual_publish") {
		t.Fatalf("foreign batch fallback exposed: %v", *task.AllowedActions)
	}
	task.Status, task.ManualPublishReady, task.AllowedActions = model.StatusAwaitingHuman, false, nil
	decorateStandaloneManualActions(owner, &task)
	if task.AllowedActions != nil && slices.Contains(*task.AllowedActions, "manual_publish") {
		t.Fatalf("awaiting-human standalone fallback exposed: %v", *task.AllowedActions)
	}
	batch.ExecutionStatus = model.BatchRunning
	decorateBatchTask(owner, batch, &task)
	if task.AllowedActions == nil || !slices.Contains(*task.AllowedActions, "resume") || slices.Contains(*task.AllowedActions, "manual_publish") {
		t.Fatalf("awaiting-human task must resume the original window: %v", task.AllowedActions)
	}
	task.Status, task.ManualPublishReady, task.ManualAttempt, task.CanCancel = model.StatusUncertain, false, true, false
	decorateStandaloneManualActions(owner, &task)
	if task.AllowedActions == nil || len(*task.AllowedActions) != 0 {
		t.Fatalf("unclosed manual scene exposed resolve: %v", task.AllowedActions)
	}
	task.ManualResolveReady = true
	decorateStandaloneManualActions(owner, &task)
	if !slices.Equal(*task.AllowedActions, []string{"resolve"}) {
		t.Fatalf("closed manual scene missing resolve: %v", *task.AllowedActions)
	}
	decorateBatchTask(owner, batch, &task)
	if !slices.Equal(*task.AllowedActions, []string{"resolve"}) {
		t.Fatalf("closed manual batch scene missing resolve: %v", *task.AllowedActions)
	}
}

func TestManualAttemptCanResumeOriginalWindow(t *testing.T) {
	team := identity.TeamID(7)
	owner := identity.PublicUser{ID: 9, TeamID: &team, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	task := model.Task{OperatorID: 9, Platform: "baidu", Status: model.StatusAwaitingHuman, ManualAttempt: true}
	decorateStandaloneManualActions(owner, &task)
	if task.AllowedActions == nil || !slices.Equal(*task.AllowedActions, []string{"resume"}) {
		t.Fatal("standalone manual attempt cannot resume its original window")
	}
	batch := model.Batch{OperatorID: 9, TeamID: 7, ExecutionStatus: model.BatchPaused}
	decorateBatchTask(owner, batch, &task)
	if task.AllowedActions == nil || !slices.Equal(*task.AllowedActions, []string{"resume"}) {
		t.Fatal("manual attempt in paused batch cannot resume its original window")
	}
	task.ManualAttempt = false
	decorateBatchTask(owner, batch, &task)
	if slices.Contains(*task.AllowedActions, "resume") {
		t.Fatal("automatic attempt resumed while the batch is paused")
	}
}
