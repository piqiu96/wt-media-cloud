package repository

import (
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func TestPlanScheduleAllowsInterleavingAndRunningShortfallBatches(t *testing.T) {
	p := model.Plan{OwnerID: 1, CreatedBy: 1, TeamID: 1, Name: "排期", DateStart: "2026-12-08", DateEnd: "2026-12-10", Goals: []model.PlanGoal{
		{Platform: "baidu", CategoryID: 1, TargetCount: 2}, {Platform: "bilibili", CategoryID: 1, TargetCount: 1},
	}}
	rows := []model.PlanStructureBatch{
		{RowKey: "one", Name: "一", Platform: "baidu", GroupOrder: 1, BatchOrder: 1, Targets: []model.BatchTarget{{CategoryID: 1, TargetCount: 1}}},
		{RowKey: "two", Name: "二", Platform: "bilibili", GroupOrder: 2, BatchOrder: 1, Targets: []model.BatchTarget{{CategoryID: 1, TargetCount: 1}}},
		{RowKey: "three", Name: "三", Platform: "baidu", GroupOrder: 3, BatchOrder: 1, Targets: []model.BatchTarget{{CategoryID: 1, TargetCount: 1}}},
	}
	if err := ValidatePlanStructure(p, rows); err != nil {
		t.Errorf("interleaved schedule: %v", err)
	}
	rows[2].Targets[0].TargetCount++
	if err := ValidatePlanStructure(p, rows); err == nil {
		t.Error("initial plan accepted excess targets")
	}
	now := time.Now()
	p.StartedAt = &now
	if err := ValidatePlanStructure(p, rows); err != nil {
		t.Errorf("supplementary batch changes schedule without changing plan goals: %v", err)
	}
}
