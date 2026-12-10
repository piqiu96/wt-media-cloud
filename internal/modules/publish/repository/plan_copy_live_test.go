package repository_test

import (
	"errors"
	"testing"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
)

func TestLivePlanCopyKeepsOriginalGoalsWithoutInheritingOccupancy(t *testing.T) {
	store, plan, batches, _, _ := preparedPlan(t)
	team := identity.TeamID(plan.TeamID)
	actor := identity.PublicUser{ID: identity.UserID(plan.OwnerID), Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	svc := service.Service{PlanRepo: store.Store, BatchCategory: func(id identity.CategoryID) (identity.Category, bool, error) {
		return identity.Category{ID: id, Enabled: true}, true, nil
	}}

	// 先把补量批次排到最前面，防止复制只按显示顺序裁减数量而选到补量批次。
	startedAt := time.Now().UTC()
	if err := store.DB.Model(&plan).Updates(map[string]any{"status": "running", "started_at": startedAt}).Error; err != nil {
		t.Fatal(err)
	}
	plan.Status, plan.StartedAt = "running", &startedAt
	current, _, err := store.GetPlan(plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	revised := []model.PlanStructureBatch{{
		RowKey: "makeup", Name: "临时补量批次", Platform: "baidu", GroupOrder: 1, BatchOrder: 1,
		Targets: []model.BatchTarget{{CategoryID: 1, TargetCount: 1}},
	}}
	for i, batch := range batches {
		id := batch.ID
		revised = append(revised, model.PlanStructureBatch{
			BatchID: &id, RowKey: *batch.PlanRowKey, Name: batch.Name, Platform: batch.Platform,
			GroupOrder: 1, BatchOrder: uint32(i + 2), Targets: batch.Targets,
		})
	}
	plan, _, err = store.EditPlanStructure(plan, current.Revision, revised)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DB.Model(&plan).Update("status", "ended").Error; err != nil {
		t.Fatal(err)
	}
	output := task("original-plan-output", 44, 1)
	output.BatchID, output.Status = &batches[0].ID, model.StatusFailed
	if err := store.DB.Create(&output).Error; err != nil {
		t.Fatal(err)
	}
	result, err := svc.CopyPlan(actor, plan.ID, plan.Revision)
	if err != nil {
		t.Fatalf("copy should work while original batches still occupy resources: %v", err)
	}
	rows := result.(map[string]any)["batches"].([]model.PlanStructureBatch)
	if len(rows) != 2 || rows[0].RowKey != *batches[0].PlanRowKey || rows[1].RowKey != *batches[1].PlanRowKey {
		t.Fatalf("copied temporary makeup batch or omitted original scope: %+v", rows)
	}
	plan.StartedAt = nil
	if err := repo.ValidatePlanStructure(plan, rows); err != nil {
		t.Fatalf("copied structure should match the original target: %v, %+v", err, rows)
	}
	if _, err := store.Store.Create(task("try-reuse-occupied-output", 44, 1)); !errors.Is(err, repo.ErrOccupied) {
		t.Fatalf("copy silently released original hard occupancy: %v", err)
	}
}
