package interaction

import (
	"time"

	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func projectInteractionSteps(tx *gorm.DB, item TaskItem, results []StepResult, now time.Time) error {
	if len(results) == 0 {
		return nil
	}
	var owner int64
	if err := tx.Model(&Task{}).Select("operator_id").Where("id=?", item.TaskID).Scan(&owner).Error; err != nil {
		return err
	}
	target, err := work.LockInteractionWorkForOwner(tx, owner, item.WorkID)
	if err != nil {
		return wrapState(err)
	}
	old := map[int]bool{}
	for _, step := range item.StepResults {
		old[step.Step] = step.Status == statusCompleted
	}
	changed := false
	for _, step := range results {
		if old[step.Step] || step.Status != statusCompleted {
			continue
		}
		action := item.Actions[step.Step-1]
		var subject string
		if action.Params != nil {
			subject = action.Params.TargetCommentID
			if action.Params.TargetFromStep > 0 {
				subject = results[action.Params.TargetFromStep-1].PlatformCommentID
			}
		}
		if producesComment(action.Action) {
			at := now
			if step.FinishedAt != nil {
				at = step.FinishedAt.UTC()
			}
			err := tx.Table("work_comment").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(map[string]any{"id": gorm.Expr("work_comment.id")})}).Create(map[string]any{
				"team_id": target.TeamID, "operator_id": owner, "work_id": target.ID, "media_account_id": target.MediaAccountID, "platform": target.Platform,
				"platform_comment_id": step.PlatformCommentID, "author_name": target.AccountName, "content": action.Params.Content, "commented_at": at,
				"reply_status": "ignored", "is_pinned": false, "synced_at": now, "created_at": now, "updated_at": now,
			}).Error
			if err != nil {
				return err
			}
			changed = true
		}
		var fields map[string]any
		switch action.Action {
		case "reply":
			fields = map[string]any{"reply_status": "replied"}
		case "pin":
			if err := tx.Table("work_comment").Where("work_id=? AND is_pinned=1", target.ID).Update("is_pinned", false).Error; err != nil {
				return err
			}
			fields = map[string]any{"is_pinned": true}
		case "unpin":
			fields = map[string]any{"is_pinned": false}
		case "delete":
			fields = map[string]any{"is_deleted": true, "is_pinned": false}
		}
		if fields != nil {
			fields["updated_at"] = now
			if err := tx.Table("work_comment").Where("work_id=? AND platform_comment_id=?", target.ID, subject).Updates(fields).Error; err != nil {
				return err
			}
			changed = true
		}
	}
	if changed {
		return reprojectComments(tx, target.ID, now)
	}
	return nil
}
