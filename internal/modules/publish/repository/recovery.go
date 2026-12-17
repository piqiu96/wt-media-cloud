package repository

import (
	"encoding/json"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
)

// Disposition refers to this original attempt, independent of the task's next
// attempt. It is never a permit to reopen the old scene or click again.
func safeDisposition(a model.Attempt) model.Status {
	return attemptDisposition(a, true)
}

func attemptMayHaveSubmitted(a model.Attempt) bool {
	return a.SubmitStartedAt != nil || a.ManualReceipt != nil ||
		a.ResultStatus != nil && (a.ResultStatus.AwaitingPublicVerification() || *a.ResultStatus == model.StatusPublished)
}

func taskHasSubmission(v model.Task) bool {
	return v.AcceptedAt != nil || v.PlatformSubmissionID != nil && *v.PlatformSubmissionID != "" ||
		v.PlatformWorkID != nil || v.WorkID != nil || v.PublishedAt != nil
}

// requireSafeAttemptHistory 仅校验任务无已提交稿件、且不存在未结案在途尝试；
// 解除历史已失败尝试的连坐校验，避免单次旧异常导致整条任务永久 409。
func requireSafeAttemptHistory(tx *gorm.DB, task model.Task, before uint32) error {
	if taskHasSubmission(task) {
		return ErrConflict
	}
	var activeCount int64
	activeQuery := tx.Model(&model.Attempt{}).Where("publication_id=? AND status=?", task.ID, model.AttemptStatusRunning)
	if before != 0 {
		activeQuery = activeQuery.Where("attempt_no < ?", before)
	}
	if err := activeQuery.Count(&activeCount).Error; err != nil {
		return err
	}
	if activeCount > 0 {
		return ErrConflict
	}
	if before == 0 && task.CurrentAttemptID != nil {
		var cur model.Attempt
		if err := tx.First(&cur, *task.CurrentAttemptID).Error; err != nil {
			return err
		}
		if !safeFailedAttempt(task, cur) {
			return ErrConflict
		}
	}
	return nil
}

func attemptDisposition(a model.Attempt, requireClosed bool) model.Status {
	if a.ResolvedAt != nil && a.ResolutionNote != nil {
		var v model.ResultResolution
		if json.Unmarshal([]byte(*a.ResolutionNote), &v) == nil && v.ValidManualFor(a.Input.PublicationPlatform()) &&
			v.AttemptID == a.ID && v.Evidence.PlatformUID == a.Input.PlatformUID && v.Conclusion != model.StatusUncertain {
			return v.Conclusion
		}
	}
	if a.Status == model.AttemptStatusInterrupted && a.ResolvedAt != nil && a.SceneClosedAt != nil && a.SubmitStartedAt == nil && a.ResultHash == nil {
		// 迁移清洗后的原 awaiting_human 未提交尝试已安全关窗并结案，按安全失败处置以便编辑/重试/终止。
		return model.StatusFailed
	}
	if a.Status != model.AttemptStatusCompleted || a.ResultHash == nil {
		return ""
	}
	if a.ManualReceipt != nil && !a.Input.AutomaticallySubmits() && a.ManualReceipt.Valid() && (!requireClosed || a.SceneClosedAt != nil) {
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
			[]model.Status{model.StatusPublished, model.StatusFailed, model.StatusCancelled}).Count(&terminal).Error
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
		// 平台审核中 / 已定时待公开 仅支持补录「已公开」或「未发布/审核未通过」，不再允许无意义的「仍在审核」。
		if v.Status.AwaitingPublicVerification() && in.Conclusion == model.StatusReviewing {
			return ErrConflict
		}
		original := a
		original.ResolvedAt = nil
		original.ResolutionNote = nil
		disposition := safeDisposition(a)
		receiptDisposition := attemptDisposition(a, false)
		manual := !a.Input.AutomaticallySubmits()
		manualClosed := manual && a.SceneClosedAt != nil
		originalReviewing := safeDisposition(original) == model.StatusReviewing || manualClosed && disposition == model.StatusReviewing
		manualUnknown := v.LatestManualVerification != nil && v.LatestManualVerification.AttemptID == a.ID && v.LatestManualVerification.Conclusion == model.StatusUncertain
		if a.PublicationID != v.ID || a.ExecutorUserID != v.OperatorID || in.Evidence.PlatformUID != a.Input.PlatformUID || a.Input.PlatformUID != v.PlatformAccountUID || (v.Status == model.StatusUncertain && !originalReviewing && !manualUnknown && (a.ResolvedAt != nil || a.Status != model.AttemptStatusInterrupted)) || (v.Status.AwaitingPublicVerification() && receiptDisposition != v.Status) {
			return ErrConflict
		}
		if manual && in.Conclusion != model.StatusUncertain && in.Conclusion != model.StatusFailed && !manualClosed && a.ManualReceipt == nil {
			return ErrConflict
		}
		hasEvidence := in.HasVerificationEvidence()
		publicSupplement := in.Conclusion == model.StatusPublished && !hasEvidence
		reviewSupplement := in.Conclusion == model.StatusReviewing && !hasEvidence
		firstReviewReceipt := reviewSupplement && v.Status == model.StatusUncertain && !taskHasSubmission(v) &&
			a.Status == model.AttemptStatusInterrupted && a.ResultStatus != nil && *a.ResultStatus == model.StatusUncertain &&
			a.ResultHash != nil && a.ResolvedAt == nil
		if reviewSupplement && !firstReviewReceipt {
			return ErrConflict
		}
		if publicSupplement && !receiptDisposition.AwaitingPublicVerification() && v.Status != model.StatusUncertain {
			return ErrConflict
		}
		if in.Conclusion == model.StatusPublished && a.Input.PublicationPlatform() == "bilibili" && (a.Input.Content.Bilibili == nil || a.Input.Content.Bilibili.Visibility != "public") {
			return ErrConflict
		}
		if v.PlatformSubmissionID != nil && *v.PlatformSubmissionID != "" && (in.Conclusion == model.StatusReviewing || in.Conclusion == model.StatusPublished) && *v.PlatformSubmissionID != in.PlatformSubmissionID {
			return ErrConflict
		}
		auditInfo := map[string]any{"revision": v.Revision + 1, "from_status": v.Status, "conclusion": in.Conclusion}
		if in.Conclusion == model.StatusFailed {
			if actor != v.OperatorID {
				return ErrNotFound
			}
			in.Evidence.SceneClosed = true
			in.Evidence.NoPublishableWork = true
			if in.Evidence.Reason == "" {
				in.Evidence.Reason = "运营核实未发布或审核未通过"
			}
		}
		auditInfo["verification"] = in
		changes := map[string]any{"resolution_note": mustJSON(in)}
		if a.SceneClosedAt == nil && in.Conclusion != model.StatusUncertain {
			changes["scene_closed_at"] = now
		}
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
			updates["failure_code"] = model.CodeSubmitResultUncertain
			updates["failure_message"] = in.Evidence.Reason
			// 人工核实未发布/被拒后清理提交占位，允许后续编辑、重试或终止释放成片。
			updates["platform_submission_id"] = nil
			updates["target_url"] = nil
			updates["accepted_at"] = nil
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
		if firstReviewReceipt || v.Status == model.StatusUncertain && in.Conclusion == model.StatusReviewing {
			updates["next_check_at"] = now
			updates["check_stopped_at"] = nil
		}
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
		keepAttemptResolution := in.Conclusion == model.StatusUncertain && a.ResolvedAt != nil
		if !keepAttemptResolution {
			if e := updateAttempt(tx, a, changes); e != nil {
				return e
			}
			if in.Conclusion != model.StatusUncertain {
				if e := releasePublishUse(tx, a.ID, now); e != nil {
					return e
				}
			}
		}
		if e := auditDetails(tx, actor, v.ID, "publication.resolve", auditInfo); e != nil {
			return e
		}
		logPublishEvent("info", publishLogFields{
			Event: "publication.resolve", TaskID: v.ID, AttemptID: a.ID, Platform: v.Platform, UID: v.PlatformAccountUID, Stage: string(in.Conclusion),
		})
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
		if e := requireSafeAttemptHistory(tx, v, 0); e != nil {
			return e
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
