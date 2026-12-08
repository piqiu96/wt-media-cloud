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

// A cleared current_attempt_id does not erase the original submission risk.
// Before granting an existing attempt permission, exclude that attempt itself.
// A zero boundary checks the entire history before opening or releasing work.
func requireSafeAttemptHistory(tx *gorm.DB, task model.Task, before uint32) error {
	if taskHasSubmission(task) {
		return ErrConflict
	}
	expected := task.AttemptCount
	query := tx.Where("publication_id=?", task.ID)
	if before != 0 {
		expected = before - 1
		query = query.Where("attempt_no < ?", before)
	}
	var attempts []model.Attempt
	if err := query.Order("attempt_no").Find(&attempts).Error; err != nil {
		return err
	}
	if len(attempts) != int(expected) {
		return ErrConflict
	}
	for i, a := range attempts {
		if a.AttemptNo != uint32(i+1) || (a.Status != model.AttemptStatusCompleted && a.Status != model.AttemptStatusInterrupted) ||
			!safeFailedAttempt(task, a) {
			return ErrConflict
		}
	}
	if before == 0 && task.CurrentAttemptID != nil &&
		(len(attempts) == 0 || attempts[len(attempts)-1].ID != *task.CurrentAttemptID) {
		return ErrConflict
	}
	return nil
}

func attemptDisposition(a model.Attempt, requireClosed bool) model.Status {
	if a.ResolvedAt != nil && a.ResolutionNote != nil {
		var v model.ResultResolution
		// 旧核实记录也不能覆盖原尝试已领取的提交许可或已受理结果。
		if json.Unmarshal([]byte(*a.ResolutionNote), &v) == nil && v.ValidManualFor(a.Input.PublicationPlatform()) &&
			v.AttemptID == a.ID && v.Evidence.PlatformUID == a.Input.PlatformUID && v.Conclusion != model.StatusUncertain &&
			(v.HasVerificationEvidence() || a.SceneClosedAt != nil && (v.Conclusion == model.StatusPublished || v.Conclusion == model.StatusReviewing)) &&
			(v.Conclusion != model.StatusFailed || !attemptMayHaveSubmitted(a)) {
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
		scheduledFailure := v.Status == model.StatusScheduled && in.Conclusion == model.StatusFailed
		if v.Status == model.StatusScheduled && in.Conclusion != model.StatusPublished {
			start := v.PublicCheckStart()
			if !scheduledFailure || v.AcceptedAt == nil || start == nil || now.Before(start.Add(model.PublicCheckLifetime)) {
				return ErrConflict
			}
		}
		original := a
		original.ResolvedAt = nil
		original.ResolutionNote = nil
		disposition := safeDisposition(a)
		manual := !a.Input.AutomaticallySubmits()
		manualClosed := manual && a.SceneClosedAt != nil
		originalReviewing := safeDisposition(original) == model.StatusReviewing || manualClosed && disposition == model.StatusReviewing
		manualUnknown := v.LatestManualVerification != nil && v.LatestManualVerification.AttemptID == a.ID && v.LatestManualVerification.Conclusion == model.StatusUncertain
		if a.PublicationID != v.ID || a.ExecutorUserID != v.OperatorID || in.Evidence.PlatformUID != a.Input.PlatformUID || a.Input.PlatformUID != v.PlatformAccountUID || (v.Status == model.StatusUncertain && !originalReviewing && !manualUnknown && (a.ResolvedAt != nil || a.Status != model.AttemptStatusInterrupted)) || (v.Status.AwaitingPublicVerification() && disposition != v.Status) {
			return ErrConflict
		}
		if manual && in.Conclusion != model.StatusUncertain && !manualClosed {
			return ErrConflict
		}
		hasEvidence := in.HasVerificationEvidence()
		publicSupplement := in.Conclusion == model.StatusPublished && !hasEvidence
		reviewSupplement := in.Conclusion == model.StatusReviewing && !hasEvidence
		firstReviewReceipt := reviewSupplement && v.Status == model.StatusUncertain && !taskHasSubmission(v) &&
			a.Status == model.AttemptStatusInterrupted && a.ResultStatus != nil && *a.ResultStatus == model.StatusUncertain &&
			a.ResultHash != nil && a.ResolvedAt == nil && a.SceneClosedAt != nil
		if reviewSupplement {
			if firstReviewReceipt {
				input, err := s.readInput(tx, v)
				if err != nil {
					return err
				}
				if !sameCheckInput(input, a) {
					return ErrInputChanged
				}
			} else if disposition != model.StatusReviewing || v.PlatformSubmissionID == nil || *v.PlatformSubmissionID != in.PlatformSubmissionID {
				return ErrConflict
			}
		}
		if publicSupplement && !disposition.AwaitingPublicVerification() && !manualClosed {
			return ErrConflict
		}
		if in.Conclusion == model.StatusPublished && a.Input.PublicationPlatform() == "bilibili" && (a.Input.Content.Bilibili == nil || a.Input.Content.Bilibili.Visibility != "public") {
			return ErrConflict
		}
		if v.PlatformSubmissionID != nil && *v.PlatformSubmissionID != "" && (in.Conclusion == model.StatusReviewing || in.Conclusion == model.StatusPublished) && *v.PlatformSubmissionID != in.PlatformSubmissionID {
			return ErrConflict
		}
		auditInfo := map[string]any{"revision": v.Revision + 1}
		if scheduledFailure {
			evidence, observationID, err := scheduledRejectionEvidence(tx, v, a)
			if err != nil {
				return err
			}
			auditInfo["observation_id"] = observationID
			if in.Evidence.Basis != "" {
				auditInfo["operator_note"] = in.Evidence.Basis
			}
			evidence.SceneClosed = true // 原尝试已通过上面的安全结案校验。
			in.Evidence = evidence
		} else if in.Conclusion == model.StatusFailed &&
			(!hasEvidence || v.Status.AwaitingPublicVerification() || taskHasSubmission(v) || attemptMayHaveSubmitted(a)) {
			return ErrConflict
		}
		auditInfo["verification"] = in
		changes := map[string]any{"resolution_note": mustJSON(in)}
		// 覆盖人工审核记录前保留已确认的现场结束事实，供原尝试回读。
		if publicSupplement && a.SceneClosedAt == nil {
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
		if firstReviewReceipt || manual && v.Status == model.StatusUncertain && in.Conclusion == model.StatusReviewing {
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
		// 任务和审计可记录新的人工观察，原回执或现场证据仍供原尝试和平台核验回读。
		keepAttemptResolution := reviewSupplement && !firstReviewReceipt || in.Conclusion == model.StatusUncertain && a.ResolvedAt != nil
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
