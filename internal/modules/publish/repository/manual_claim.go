package repository

import (
	"errors"
	"reflect"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func sameExecutionInput(current, frozen model.ExecutionInput) bool {
	current.AutoSubmit, frozen.AutoSubmit = nil, nil
	return reflect.DeepEqual(current, frozen)
}

func (s ExecutionStore) manualPrior(id uint64, user int64, in model.ManualClaimRequest) (*model.Claim, error) {
	claim, err := s.prior(user, in.RequestKey)
	if err != nil || claim == nil {
		return claim, err
	}
	rev := claim.Attempt.ManualClaimRevision
	if claim.Task.ID != id || claim.Task.OperatorID != user || claim.Attempt.Input.AutomaticallySubmits() || rev == nil || *rev != in.ExpectedRevision {
		return nil, ErrConflict
	}
	return claim, nil
}

func (s ExecutionStore) ManualClaim(id uint64, user int64, in model.ManualClaimRequest, now time.Time) (*model.Claim, error) {
	if !in.Capacity.Valid() {
		return nil, ErrAgentUpgrade
	}
	candidate, err := taskSnapshot(s.DB, id)
	if err != nil {
		return nil, err
	}
	if user <= 0 || candidate.OperatorID != user {
		return nil, ErrNotFound
	}
	if prior, err := s.manualPrior(id, user, in); err != nil || prior != nil || in.RecoveryOnly {
		return prior, err
	}
	if candidate.Revision != in.ExpectedRevision {
		return nil, &ConflictError{TaskID: id, Revision: candidate.Revision}
	}

	capacity := s.localCapacity(in.Capacity)
	var claim model.Claim
	err = pureTransaction(s.DB, func(tx *gorm.DB) error {
		parent, err := lockTaskBatch(tx, candidate)
		if err != nil {
			return err
		}
		if stoppedParent(parent) || parent != nil && parent.ExecutionStatus != model.BatchRunning && parent.ExecutionStatus != model.BatchPaused {
			return ErrParentBlocked
		}
		if err := admissionOpen(tx); err != nil {
			return err
		}
		if candidate.CurrentAttemptID != nil {
			if err := lockPublishUse(tx, *candidate.CurrentAttemptID); err != nil {
				return err
			}
		}
		slot, err := freeAutomaticSlot(tx, user, capacity.AutomaticSlots)
		if err != nil {
			return err
		}
		available, err := batchAutomaticAvailable(tx, parent)
		if err != nil {
			return err
		}
		if slot == 0 || !available {
			return ErrCapacityWait
		}
		input, err := s.readInput(tx, candidate)
		if err != nil {
			return err
		}
		use, err := tryProfileUse(tx, user, candidate, input, "publish", capacity.WindowSlots, now)
		if err != nil {
			return err
		}
		v, err := taskSnapshot(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if v.OperatorID != user {
			return ErrNotFound
		}
		if !sameCandidate(candidate, v) || v.Revision != in.ExpectedRevision || v.CancelRequestedAt != nil || v.NotBefore != nil && v.NotBefore.After(now) {
			return &ConflictError{TaskID: v.ID, Revision: v.Revision}
		}
		if err := manualClaimEligible(tx, v, use.ID); err != nil {
			return err
		}
		autoSubmit := false
		input.AutoSubmit = &autoSubmit
		a := model.Attempt{AdmissionSlot: use.WindowSlot, AutomaticSlot: &slot, AdmissionV2: true, ExecutionGroupNo: v.ExecutionGroupNo,
			PublicationID: id, AttemptNo: v.AttemptCount + 1, ExecutorUserID: user, ProfileID: input.ProfileID, ClaimRequestKey: in.RequestKey,
			ManualClaimRevision: &in.ExpectedRevision, Input: input, Status: model.AttemptStatusRunning, Stage: model.AttemptStageClaimed,
			StartedAt: now, HeartbeatAt: now, Steps: []byte(`[]`), Evidence: []byte(`{}`)}
		if err := tx.Create(&a).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.ProfileUse{}).Where("id=?", use.ID).Update("attempt_id", a.ID).Error; err != nil {
			return err
		}
		if v.AuthorizedAt == nil {
			v.AuthorizedAt = &now
		}
		if err := updateTask(tx, v, map[string]any{"status": model.StatusRunning, "current_attempt_id": a.ID, "attempt_count": a.AttemptNo,
			"authorized_at": v.AuthorizedAt, "failure_code": nil, "failure_message": nil, "updated_at": now}); err != nil {
			return err
		}
		if err := audit(tx, user, id, "publication.manual_claim", v.Revision+1); err != nil {
			return err
		}
		v.Revision++
		v.Status, v.CurrentAttemptID, v.AttemptCount = model.StatusRunning, &a.ID, a.AttemptNo
		v.UpdatedAt, v.CanCancel, v.FailureCode, v.FailureMessage = now, true, nil, nil
		claim = model.Claim{Task: v, Attempt: a, ExecutionGroupNo: v.ExecutionGroupNo, EffectiveCapacity: &capacity}
		return nil
	})
	if err == nil {
		return &claim, nil
	}
	// 同一个键的请求可能已经在等待期间提交。只返回该键绑定的原始尝试。
	if duplicateIndex(err, "uq_publication_claim") || errors.Is(err, ErrConflict) || errors.Is(err, ErrProfileUse) || errors.Is(err, ErrCapacityWait) {
		if prior, replayErr := s.manualPrior(id, user, in); replayErr != nil || prior != nil {
			return prior, replayErr
		}
	}
	if duplicateIndex(err, "uq_publication_uid") || duplicateIndex(err, "uq_publication_claim") {
		return nil, ErrConflict
	}
	if duplicateIndex(err, "uq_attempt_active_profile") {
		return nil, ErrProfileUse
	}
	return nil, err
}

func manualClaimEligible(tx *gorm.DB, task model.Task, newUse uint64) error {
	if !manualClaimStatus(task) {
		return ErrConflict
	}
	if task.CurrentAttemptID != nil {
		var attempt model.Attempt
		if err := tx.First(&attempt, *task.CurrentAttemptID).Error; err != nil {
			return err
		}
		if attempt.PublicationID != task.ID || attempt.ExecutorUserID != task.OperatorID || safeDisposition(attempt) != model.StatusFailed {
			return ErrConflict
		}
	}
	var count int64
	if err := tx.Model(&model.Attempt{}).Where("publication_id=? AND (status IN ? OR (status=? AND resolved_at IS NULL))",
		task.ID, []model.AttemptStatus{model.AttemptStatusRunning, model.AttemptStatusAwaitingHuman}, model.AttemptStatusInterrupted).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return ErrConflict
	}
	if err := tx.Model(&model.ProfileUse{}).Where("publication_id=? AND id<>? AND kind='publish' AND released_at IS NULL", task.ID, newUse).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return ErrProfileUse
	}
	return nil
}

func manualClaimStatus(task model.Task) bool {
	return task.Status == model.StatusPending || task.Status == model.StatusFailed || task.Status == model.StatusAwaitingHuman ||
		(task.Status == model.StatusQueued && task.Platform == "baidu" && task.ScheduledPublishAt != nil &&
			task.BatchID == nil && task.CurrentAttemptID == nil)
}
