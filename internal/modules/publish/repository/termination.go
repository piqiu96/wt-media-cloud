package repository

import (
	"fmt"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
	"time"
)

// Cancel 统一终止未领取（pending/queued）、提交前执行中（running）或已确认失败（failed）任务。
// 落入 cancelled 终态后由数据库生成列 occupied_output_id 自动释放成片硬占用。
func (s ExecutionStore) Cancel(candidate model.Task, in model.Cancellation, actor int64, now time.Time) (model.Task, error) {
	var out model.Task
	err := currentTransaction(s.DB, func(tx *gorm.DB) error {
		parent, err := lockTaskBatch(tx, candidate)
		if err != nil {
			return err
		}
		if stoppedParent(parent) && candidate.Status != model.StatusFailed {
			return ErrParentBlocked
		}
		v, err := taskSnapshot(tx, candidate.ID)
		if err != nil {
			return err
		}
		if !in.Valid() || !sameCandidate(v, candidate) || v.Revision != in.ExpectedRevision || v.CancelRequestedAt != nil {
			return &ConflictError{TaskID: v.ID, Revision: v.Revision}
		}
		status := model.StatusCancelled
		basis := map[string]any{"status": v.Status, "unclaimed": v.CurrentAttemptID == nil}
		switch v.Status {
		case model.StatusPending, model.StatusQueued:
			if v.CurrentAttemptID != nil {
				return ErrConflict
			}
		case model.StatusFailed:
			if taskHasSubmission(v) {
				return ErrConflict
			}
			if v.CurrentAttemptID != nil {
				if err := requireSafeAttemptHistory(tx, v, 0); err != nil {
					return err
				}
				basis["attempt_id"] = fmt.Sprint(*v.CurrentAttemptID)
			}
		case model.StatusRunning:
			if v.CurrentAttemptID == nil {
				return ErrConflict
			}
			var a model.Attempt
			if err := tx.First(&a, *v.CurrentAttemptID).Error; err != nil {
				return err
			}
			if a.PublicationID != v.ID || a.ExecutorUserID != v.OperatorID || a.Status != model.AttemptStatusRunning || a.SubmitStartedAt != nil || a.ResultHash != nil || a.ResolvedAt != nil {
				return ErrConflict
			}
			status = model.StatusRunning
			basis["attempt_id"] = fmt.Sprint(a.ID)
			basis["submission_permission_issued"] = false
		default:
			return ErrConflict
		}
		if err := updateTask(tx, v, map[string]any{"status": status, "cancel_requested_at": now, "updated_at": now}); err != nil {
			return err
		}
		if err := auditDetails(tx, actor, v.ID, "publication.cancel", map[string]any{"revision": v.Revision + 1, "reason": in.Reason, "basis": basis}); err != nil {
			return err
		}
		if err = advanceBatch(tx, parent, now); err != nil {
			return err
		}
		logPublishEvent("info", publishLogFields{
			Event: "publication.cancel", TaskID: v.ID, Platform: v.Platform, UID: v.PlatformAccountUID, Stage: string(status),
		})
		return tx.First(&out, v.ID).Error
	})
	return out, err
}
