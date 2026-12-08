package repository

import (
	"encoding/json"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
	"time"
)

// Disposition refers to this original attempt, independent of the task's next
// attempt. It is never a permit to reopen the old scene or click again.
func safeDisposition(a model.Attempt) model.Status {
	return attemptDisposition(a, true)
}

func attemptDisposition(a model.Attempt, requireClosed bool) model.Status {
	if a.ResolvedAt != nil && a.ResolutionNote != nil {
		var v model.ResultResolution
		if json.Unmarshal([]byte(*a.ResolutionNote), &v) == nil && v.ValidManualFor(a.Input.PublicationPlatform()) && v.AttemptID == a.ID && (v.Conclusion == model.StatusFailed || v.Conclusion == model.StatusReviewing || v.Conclusion == model.StatusPublished) && v.Evidence.PlatformUID == a.Input.PlatformUID {
			return v.Conclusion
		}
	}
	if a.Status != model.AttemptStatusCompleted || a.ResultHash == nil {
		return ""
	}
	if a.ManualReceipt != nil && !a.Input.AutomaticallySubmits() && a.SceneClosedAt != nil && a.ManualReceipt.Valid() {
		return a.ManualReceipt.Status()
	}
	r, e := model.ParseResult(a.Evidence)
	if e != nil {
		return ""
	}
	ev := r.Evidence
	if (requireClosed && !ev.SceneClosed && a.SceneClosedAt == nil) || ev.PlatformUID != a.Input.PlatformUID || ev.BitProfileID != a.Input.BitProfileID || ev.VideoSHA256 != a.Input.VideoSHA256 || ev.CoverSHA256 != a.Input.CoverSHA256 || ev.PortraitCoverSHA256 != a.Input.PortraitCoverSHA256 || ev.SpaceCoverSHA256 != a.Input.SpaceCoverSHA256 {
		return ""
	}
	if r.Status == model.StatusFailed && ev.SceneClosed && ev.NotSubmitted && a.SubmitStartedAt == nil {
		return model.StatusFailed
	}
	if r.Status.AwaitingPublicVerification() && a.SubmitStartedAt != nil && r.PlatformWorkID != "" && ev.ReceiptID == r.PlatformWorkID {
		return r.Status
	}
	return ""
}
func (s ExecutionStore) OriginalAttempt(task, attempt uint64, user int64) (model.OriginalAttemptState, error) {
	var a model.Attempt
	e := s.DB.Where("id=? AND publication_id=? AND executor_user_id=?", attempt, task, user).First(&a).Error
	if e != nil {
		return model.OriginalAttemptState{}, missing(e)
	}
	status := safeDisposition(a)
	state := model.OriginalAttemptState{AttemptID: a.ID, ResultHash: a.ResultHash, SceneResolved: status != "", ResolvedStatus: status}
	if status != "" {
		var terminal int64
		err := s.DB.Model(&model.Task{}).Where("id=? AND operator_id=? AND current_attempt_id=? AND status IN ?", task, user, attempt,
			[]model.Status{model.StatusPublished, model.StatusFailed, model.StatusCancelled, model.StatusAbandoned}).Count(&terminal).Error
		state.TaskLogCleanupAllowed = err == nil && terminal == 1
	}
	return state, nil
}
func (s ExecutionStore) ResolveResult(candidate model.Task, actor int64, in model.ResultResolution, now time.Time) (model.Task, error) {
	if !in.ValidManualFor(candidate.Platform) {
		return model.Task{}, ErrConflict
	}
	var out model.Task
	e := currentTransaction(s.DB, func(tx *gorm.DB) error {
		parent, e := lockTaskBatch(tx, candidate)
		if e != nil {
			return e
		}
		if e = lockPublishUse(tx, in.AttemptID); e != nil {
			return e
		}
		now = s.planNow(now)
		v, e := taskSnapshot(tx, candidate.ID)
		if e != nil {
			return e
		}
		if !sameCandidate(v, candidate) || v.Revision != in.ExpectedRevision || (v.Status != model.StatusUncertain && !v.Status.AwaitingPublicVerification()) || v.CurrentAttemptID == nil || *v.CurrentAttemptID != in.AttemptID {
			return &ConflictError{TaskID: v.ID, Revision: v.Revision}
		}
		var a model.Attempt
		if e := tx.First(&a, in.AttemptID).Error; e != nil {
			return e
		}
		if actor != v.OperatorID && (!v.Status.AwaitingPublicVerification() || in.Conclusion != model.StatusPublished) {
			return ErrNotFound
		}
		if v.Status == model.StatusScheduled && in.Conclusion != model.StatusPublished {
			return ErrConflict
		}
		original := a
		original.ResolvedAt = nil
		original.ResolutionNote = nil
		originalReviewing := safeDisposition(original) == model.StatusReviewing ||
			!a.Input.AutomaticallySubmits() && a.SceneClosedAt != nil && safeDisposition(a) == model.StatusReviewing
		manualUnknown := v.LatestManualVerification != nil && v.LatestManualVerification.AttemptID == a.ID && v.LatestManualVerification.Conclusion == model.StatusUncertain
		if a.PublicationID != v.ID || a.ExecutorUserID != v.OperatorID || in.Evidence.PlatformUID != a.Input.PlatformUID || a.Input.PlatformUID != v.PlatformAccountUID || (v.Status == model.StatusUncertain && !originalReviewing && !manualUnknown && (a.ResolvedAt != nil || a.Status != model.AttemptStatusInterrupted)) || (v.Status.AwaitingPublicVerification() && safeDisposition(a) != v.Status) {
			return ErrConflict
		}
		if !a.Input.AutomaticallySubmits() && in.Conclusion != model.StatusUncertain && a.SceneClosedAt == nil {
			return ErrConflict
		}
		if !in.ValidManualFor(v.Platform) || in.Conclusion == model.StatusPublished && a.Input.PublicationPlatform() == "bilibili" && (a.Input.Content.Bilibili == nil || a.Input.Content.Bilibili.Visibility != "public") {
			return ErrConflict
		}
		if v.PlatformSubmissionID != nil && *v.PlatformSubmissionID != "" && (in.Conclusion == model.StatusReviewing || in.Conclusion == model.StatusPublished) && *v.PlatformSubmissionID != in.PlatformSubmissionID {
			return ErrConflict
		}
		// 结论保存后，旧客户端仍从核实记录读取结论对应的字段。
		if in.Conclusion != model.StatusUncertain {
			in.Evidence.SceneClosed = true
			in.Evidence.NoPublishableWork = in.Conclusion == model.StatusFailed
			in.Evidence.WorkMatched = in.Conclusion == model.StatusReviewing || in.Conclusion == model.StatusPublished
			in.Evidence.PubliclyAccessible = in.Conclusion == model.StatusPublished
		}
		changes := map[string]any{"resolution_note": mustJSON(in)}
		latest := model.LatestManualVerification{VerifiedAt: now, Conclusion: in.Conclusion, AttemptID: a.ID, TaskRevision: v.Revision + 1}
		updates := map[string]any{"updated_at": now, "latest_manual_verification_json": mustJSON(latest), "status": in.Conclusion, "manual_check_requested_at": nil, "check_retry_available": false}
		if in.Conclusion == model.StatusUncertain || in.Conclusion == model.StatusFailed {
			updates["check_stopped_at"] = now
			updates["next_check_at"] = nil
			updates["last_check_message"] = in.Evidence.Reason
		}
		if in.Conclusion != model.StatusUncertain {
			changes["resolved_at"] = now
			changes["resolved_by"] = actor
			updates["status"] = in.Conclusion
			updates["failure_code"] = nil
			updates["failure_message"] = nil
		}
		if in.Conclusion == model.StatusFailed {
			updates["failure_code"] = "VERIFIED_NOT_PUBLISHED"
			updates["failure_message"] = in.Evidence.Reason
		}
		if in.Conclusion == model.StatusReviewing || in.Conclusion == model.StatusPublished {
			if in.PlatformSubmissionID != "" {
				updates["platform_submission_id"] = in.PlatformSubmissionID
			}
			if in.TargetURL != "" {
				updates["target_url"] = in.TargetURL
			}
			if v.AcceptedAt == nil {
				updates["accepted_at"] = now
			}
		}
		if !a.Input.AutomaticallySubmits() && v.Status == model.StatusUncertain && in.Conclusion == model.StatusReviewing {
			updates["next_check_at"] = now
			updates["check_stopped_at"] = nil
		}
		// Once the original automatic-check lifetime has expired, an explicit
		// manual reviewing result owns that cutoff. Stop automatic checking in
		// this same transaction so a later mechanical sweep cannot fabricate a
		// newer unresolved observation and invalidate the manual evidence.
		if in.Conclusion == model.StatusReviewing && v.AcceptedAt != nil && !now.Before(v.AcceptedAt.Add(model.PublicCheckLifetime)) {
			updates["check_stopped_at"] = now
			updates["next_check_at"] = nil
			updates["last_check_message"] = in.Evidence.Reason
		}
		if in.Conclusion == model.StatusPublished {
			updates["next_check_at"] = nil
			updates["check_stopped_at"] = now
			updates["last_checked_at"] = now
			updates["last_check_message"] = in.Evidence.Reason
			updates["platform_work_id"] = in.PlatformWorkID
			updates["work_url"] = in.WorkURL
			updates["published_at"] = in.PublishedAt
		}
		if e := updateTask(tx, v, updates); e != nil {
			return e
		}
		if in.Conclusion == model.StatusPublished {
			if e := s.recordVerifiedWork(tx, v, a, in, now); e != nil {
				return e
			}
		}
		if e := updateAttempt(tx, a, changes); e != nil {
			return e
		}
		if in.Conclusion != model.StatusUncertain {
			if e := releasePublishUse(tx, a.ID, now); e != nil {
				return e
			}
		}
		if e := auditDetails(tx, actor, v.ID, "publication.resolve", map[string]any{"revision": v.Revision + 1, "verification": in}); e != nil {
			return e
		}
		if e = advanceBatch(tx, parent, now); e != nil {
			return e
		}
		return tx.First(&out, v.ID).Error
	})
	return out, e
}
func (s ExecutionStore) Retry(candidate model.Task, revision uint64, actor int64, now time.Time) (model.Task, error) {
	var out model.Task
	e := currentTransaction(s.DB, func(tx *gorm.DB) error {
		parent, e := lockTaskBatch(tx, candidate)
		if e != nil {
			return e
		}
		if parent != nil && (parent.ExecutionStatus != model.BatchRunning || stoppedParent(parent) ||
			parent.ExecutionGroupNo != nil && candidate.ExecutionGroupNo != nil && *parent.ExecutionGroupNo == *candidate.ExecutionGroupNo && parent.GroupEndedAt == nil) {
			return ErrParentBlocked
		}
		if s.RequireAdmission {
			if e = admissionOpen(tx); e != nil {
				return e
			}
		}
		if _, e := s.readInput(tx, candidate); e != nil {
			return e
		}
		v, e := taskSnapshot(tx, candidate.ID)
		if e != nil {
			return e
		}
		if !sameCandidate(v, candidate) || v.Revision != revision || v.Status != model.StatusFailed || v.CancelRequestedAt != nil || v.CurrentAttemptID == nil || v.AuthorizedAt == nil {
			return &ConflictError{TaskID: v.ID, Revision: v.Revision}
		}
		var a model.Attempt
		if e := tx.First(&a, *v.CurrentAttemptID).Error; e != nil {
			return e
		}
		if a.PublicationID != v.ID || a.ExecutorUserID != v.OperatorID || safeDisposition(a) != model.StatusFailed {
			return ErrConflict
		}
		// Keep the original immutable result and occupancy. Only the next claim
		// creates a new attempt; the old attempt stays available for exact read-back.
		status := model.StatusQueued
		if parent != nil || v.NotBefore != nil && v.NotBefore.After(now) {
			status = model.StatusPending
		}
		if e := updateTask(tx, v, map[string]any{"status": status, "current_attempt_id": nil, "authorized_at": now, "updated_at": now, "failure_code": nil, "failure_message": nil, "execution_group_no": nil}); e != nil {
			return e
		}
		if e := audit(tx, actor, v.ID, "publication.retry", v.Revision+1); e != nil {
			return e
		}
		return tx.First(&out, v.ID).Error
	})
	return out, e
}
