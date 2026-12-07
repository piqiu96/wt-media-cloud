package service

import (
	"slices"
	"testing"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func TestPlanBatchStartBelongsToAssigneeAfterAnotherBatchStarted(t *testing.T) {
	team := identity.TeamID(7)
	owner := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team}
	lead := identity.PublicUser{ID: 8, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team}
	now := time.Now()
	p := model.Plan{ID: 1, OwnerID: 8, StartedAt: &now, Status: "running"}
	b := model.Batch{ID: 2, TeamID: 7, OperatorID: 9, PlanID: &p.ID, ExecutionStatus: model.BatchNotStarted, ConfigurationStatus: model.BatchReady}
	actions := planBatchView(owner, model.ProjectPlanBatch(p, b)).AllowedActions
	if !slices.Contains(actions, "start") || !slices.Contains(actions, "edit") {
		t.Fatalf("assignee missing batch actions: %v", actions)
	}
	if actions := planBatchView(lead, model.ProjectPlanBatch(p, b)).AllowedActions; slices.Contains(actions, "start") || slices.Contains(actions, "edit") {
		t.Fatalf("team lead can execute another member's batch: %v", actions)
	}
	p.StoppedAt = &now
	if actions := planBatchView(owner, model.ProjectPlanBatch(p, b)).AllowedActions; slices.Contains(actions, "start") || slices.Contains(actions, "edit") {
		t.Fatalf("closed plan still exposes actions: %v", actions)
	}
}
