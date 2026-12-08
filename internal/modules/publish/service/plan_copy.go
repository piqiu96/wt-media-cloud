package service

import (
	"github.com/google/uuid"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func copyPlanStructure(plan model.Plan, batches []model.Batch) []model.PlanStructureBatch {
	remaining := make(map[string]map[int64]int64)
	for _, goal := range plan.Goals {
		if remaining[goal.Platform] == nil {
			remaining[goal.Platform] = make(map[int64]int64)
		}
		remaining[goal.Platform][goal.CategoryID] = goal.TargetCount
	}

	rows := make([]model.PlanStructureBatch, 0, len(batches))
	lastRow := make(map[string]int)
	for _, batch := range batches {
		if batch.PlanRowKey == nil || plan.StartedAt != nil && batch.CreatedAt.After(*plan.StartedAt) {
			continue
		}
		row := model.PlanStructureBatch{RowKey: *batch.PlanRowKey, Name: batch.Name, Platform: batch.Platform}
		if batch.Config.PlanSchedule != nil {
			row.Note = batch.Config.PlanSchedule.Note
		}
		for _, target := range batch.Targets {
			target.TargetCount = min(target.TargetCount, remaining[batch.Platform][target.CategoryID])
			if target.TargetCount > 0 {
				row.Targets = append(row.Targets, target)
				remaining[batch.Platform][target.CategoryID] -= target.TargetCount
			}
		}
		if len(row.Targets) > 0 {
			lastRow[batch.Platform] = len(rows)
			rows = append(rows, row)
		}
	}

	for _, goal := range plan.Goals {
		count := remaining[goal.Platform][goal.CategoryID]
		if count == 0 {
			continue
		}
		i, ok := lastRow[goal.Platform]
		if !ok {
			i = len(rows)
			lastRow[goal.Platform] = i
			rows = append(rows, model.PlanStructureBatch{
				RowKey: uuid.NewString(), Name: "补充目标批次", Platform: goal.Platform,
			})
		}
		increaseCopiedTarget(&rows[i], goal.CategoryID, count)
	}

	var platform string
	var group, order uint32
	for i := range rows {
		row := &rows[i]
		if row.Platform != platform {
			platform, group, order = row.Platform, group+1, 0
		}
		order++
		row.GroupOrder, row.BatchOrder = group, order
	}
	return rows
}

func increaseCopiedTarget(row *model.PlanStructureBatch, categoryID, count int64) {
	for i := range row.Targets {
		if row.Targets[i].CategoryID == categoryID {
			row.Targets[i].TargetCount += count
			return
		}
	}
	row.Targets = append(row.Targets, model.BatchTarget{CategoryID: categoryID, TargetCount: count})
}
