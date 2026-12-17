package repository

import (
	"database/sql"
	"errors"
	"fmt"
	driver "github.com/go-sql-driver/mysql"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"slices"
	"strings"
	"time"
)

// ErrInputChanged is a business rejection; infrastructure errors remain errors.
var ErrInputChanged = fmt.Errorf("%w: execution input changed", ErrConflict)

// Owner-wide exhaustion ends this claim round; a single batch or Profile
// conflict only skips that candidate and must not hide later independent work.
var errOwnerCapacityFull = fmt.Errorf("%w: owner automatic or window capacity full", ErrCapacityWait)

type ExecutionStore struct {
	Store
	Capacity         model.ExecutionCapacity
	RequireAdmission bool
	PublishPolicy    *config.PublishPolicyConfig
	ReadInput        func(*gorm.DB, model.Task) (model.ExecutionInput, error)
	ReadRunningInput func(*gorm.DB, model.Task) (model.ExecutionInput, error)
	RecordWork       func(*gorm.DB, model.Task, model.Attempt, model.ResultResolution, time.Time) (uint64, error)
}

func (s ExecutionStore) ValidatePreparedTask(task model.Task) error {
	_, err := s.readInput(s.DB, task)
	return err
}

func (s ExecutionStore) readInput(tx *gorm.DB, v model.Task) (model.ExecutionInput, error) {
	if s.ReadInput == nil {
		return model.ExecutionInput{}, errors.New("publication input reader is unavailable")
	}
	in, err := s.ReadInput(tx, v)
	if v.ScheduledPublishAt != nil {
		at := v.ScheduledPublishAt.UTC()
		in.ScheduledPublishAt = &at
	}
	return in, err
}

func (s ExecutionStore) readRunningInput(tx *gorm.DB, v model.Task) (model.ExecutionInput, error) {
	reader := s.ReadRunningInput
	if reader == nil {
		reader = s.ReadInput
	}
	if reader == nil {
		return model.ExecutionInput{}, errors.New("publication input reader is unavailable")
	}
	in, err := reader(tx, v)
	if v.ScheduledPublishAt != nil {
		at := v.ScheduledPublishAt.UTC()
		in.ScheduledPublishAt = &at
	}
	return in, err
}

func currentTransaction(db *gorm.DB, work func(*gorm.DB) error) error {
	return db.Transaction(work, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
}

func sameCandidate(v, old model.Task) bool {
	return v.ID == old.ID && v.Platform == old.Platform && v.Revision == old.Revision && v.OperatorID == old.OperatorID && v.PlatformAccountUID == old.PlatformAccountUID && v.MediaAccountID == old.MediaAccountID && v.CompositeOutputID == old.CompositeOutputID && v.CoverFileID == old.CoverFileID
}
func (s ExecutionStore) Start(candidate model.Task, revision uint64, actor int64, now time.Time) (model.Task, error) {
	e := currentTransaction(s.DB, func(tx *gorm.DB) error {
		if candidate.BatchID != nil {
			if _, e := lockTaskBatch(tx, candidate); e != nil {
				return e
			}
			return ErrParentBlocked
		}
		if s.RequireAdmission {
			if e := admissionOpen(tx); e != nil {
				return e
			}
		}
		if _, e := s.readInput(tx, candidate); e != nil {
			return e
		}
		old, e := taskSnapshot(tx, candidate.ID)
		if e != nil {
			return e
		}
		if !sameCandidate(candidate, old) || old.Revision != revision || old.Status != model.StatusPending || old.AuthorizedAt != nil || old.CurrentAttemptID != nil || old.CancelRequestedAt != nil {
			return &ConflictError{TaskID: old.ID, Revision: old.Revision}
		}
		status := model.StatusQueued
		if old.NotBefore != nil && old.NotBefore.After(now) {
			status = model.StatusPending
		}
		if e := updateTask(tx, old, map[string]any{"authorized_at": now, "status": status, "updated_at": now}); e != nil {
			return e
		}
		return audit(tx, actor, old.ID, "publication.start", old.Revision+1)
	})
	if e != nil {
		return model.Task{}, e
	}
	return s.Get(candidate.ID)
}
func (s ExecutionStore) QueueDue(now time.Time) error {
	var candidates []model.Task
	if e := s.DB.Where("batch_id IS NULL AND status=? AND authorized_at IS NOT NULL AND cancel_requested_at IS NULL AND (not_before IS NULL OR not_before<=?)", model.StatusPending, now).Order("id").Limit(100).Find(&candidates).Error; e != nil {
		return e
	}
	for _, candidate := range candidates {
		e := currentTransaction(s.DB, func(tx *gorm.DB) error {
			if _, e := s.readInput(tx, candidate); e != nil {
				return e
			}
			old, e := taskSnapshot(tx, candidate.ID)
			if e != nil {
				return e
			}
			if !sameCandidate(candidate, old) || old.Status != model.StatusPending || old.AuthorizedAt == nil || old.CancelRequestedAt != nil || old.NotBefore != nil && old.NotBefore.After(now) {
				return ErrConflict
			}
			if e := updateTask(tx, old, map[string]any{"status": model.StatusQueued, "updated_at": now}); e != nil {
				return e
			}
			return audit(tx, 0, old.ID, "publication.enqueue", old.Revision+1)
		})
		if e != nil && !errors.Is(e, ErrConflict) && !errors.Is(e, ErrNotFound) {
			return e
		}
	}
	return nil
}
func (s ExecutionStore) prior(user int64, key string) (*model.Claim, error) {
	var a model.Attempt
	e := s.DB.Where("executor_user_id=? AND claim_request_key=?", user, key).First(&a).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	v, e := s.Get(a.PublicationID)
	if e != nil {
		return nil, e
	}
	return &model.Claim{Task: v, Attempt: a, Replayed: true, ExecutionGroupNo: a.ExecutionGroupNo}, nil
}

func (s ExecutionStore) automaticPrior(user int64, key string, scheduledPlatforms []string) (*model.Claim, error) {
	claim, err := s.prior(user, key)
	if err != nil || claim == nil {
		return claim, err
	}
	if !claim.Attempt.Input.AutomaticallySubmits() {
		return nil, ErrConflict
	}
	if claim.Attempt.Input.ScheduledPublishAt != nil && !slices.Contains(scheduledPlatforms, claim.Attempt.Input.PublicationPlatform()) {
		return nil, ErrAgentUpgrade
	}
	return claim, nil
}

func (s ExecutionStore) Claim(user int64, key string, now time.Time) (*model.Claim, error) {
	if s.RequireAdmission {
		return s.ClaimWithCapacity(user, key, model.ExecutionCapacity{}, now)
	}
	return s.ClaimWithCapacity(user, key, model.ExecutionCapacity{AutomaticSlots: 3, WindowSlots: 3}, now)
}

func (s ExecutionStore) ClaimWithCapacity(user int64, key string, agent model.ExecutionCapacity, now time.Time) (*model.Claim, error) {
	return s.ClaimWithPlatforms(user, key, agent, nil, now)
}

func (s ExecutionStore) ClaimWithPlatforms(user int64, key string, agent model.ExecutionCapacity, platforms []string, now time.Time) (*model.Claim, error) {
	return s.ClaimWithCapabilities(user, key, agent, platforms, nil, now)
}

func (s ExecutionStore) ClaimWithCapabilities(user int64, key string, agent model.ExecutionCapacity, platforms []string, scheduledPlatforms []string, now time.Time) (*model.Claim, error) {
	supported, valid := model.SupportedPublicationPlatforms(platforms)
	if !valid {
		return nil, ErrConflict
	}
	if prior, e := s.automaticPrior(user, key, scheduledPlatforms); e != nil || prior != nil {
		return prior, e
	}
	if !agent.Valid() {
		return nil, ErrAgentUpgrade
	}
	if e := admissionOpen(s.DB); e != nil {
		return nil, e
	}
	cap := s.localCapacity(agent)
	if e := s.prepareBatchGroups(user, cap, supported, scheduledPlatforms, now); e != nil {
		return nil, e
	}
	var after uint64
	for {
		var candidates []model.Task
		query := s.DB.Where(`operator_id=? AND status=? AND authorized_at IS NOT NULL AND cancel_requested_at IS NULL AND (not_before IS NULL OR not_before<=?)
  AND (batch_id IS NULL OR EXISTS (SELECT 1 FROM publication_batch b WHERE b.id=publication_task.batch_id AND b.execution_status='running'
   AND b.stopped_at IS NULL AND b.group_ended_at IS NULL AND b.execution_group_no=publication_task.execution_group_no))`,
			user, model.StatusQueued, now).Where("platform IN ?", supported).Where("id>?", after)
		query = query.Where("(scheduled_publish_at IS NULL OR platform IN ?)", scheduledPlatforms)
		if e := query.Order("id").Limit(100).Find(&candidates).Error; e != nil {
			return nil, e
		}
		for _, candidate := range candidates {
			var claimed model.Claim
			e := pureTransaction(s.DB, func(tx *gorm.DB) error {
				parent, e := lockTaskBatch(tx, candidate)
				if e != nil {
					return e
				}
				if !canDispatch(parent, candidate) {
					return ErrParentBlocked
				}
				if e = admissionOpen(tx); e != nil {
					return e
				}
				slot, e := freeAutomaticSlot(tx, user, cap.AutomaticSlots)
				if e != nil {
					return e
				}
				if slot == 0 {
					return errOwnerCapacityFull
				}
				window, e := freeWindowSlot(tx, user, cap.WindowSlots)
				if e != nil {
					return e
				}
				if window == 0 {
					return errOwnerCapacityFull
				}
				available, e := batchAutomaticAvailable(tx, parent)
				if e != nil {
					return e
				}
				if !available {
					return ErrCapacityWait
				}
				if s.PublishPolicy != nil {
					blocked, bErr := accountPublishBlocked(tx, candidate, *s.PublishPolicy, now)
					if bErr != nil {
						return bErr
					}
					if blocked {
						return ErrCapacityWait
					}
				}
				input, e := s.readInput(tx, candidate)
				if e != nil {
					return e
				}
				use, e := tryProfileUse(tx, user, candidate, input, "publish", cap.WindowSlots, now)
				if errors.Is(e, ErrCapacityWait) {
					return errOwnerCapacityFull
				}
				if e != nil {
					return e
				}
				v, e := taskSnapshot(tx.Clauses(clause.Locking{Strength: "UPDATE"}), candidate.ID)
				if e != nil {
					return e
				}
				if !sameCandidate(candidate, v) || v.OperatorID != user || v.Status != model.StatusQueued || v.AuthorizedAt == nil ||
					v.CurrentAttemptID != nil || v.CancelRequestedAt != nil || v.NotBefore != nil && v.NotBefore.After(now) ||
					v.ScheduledPublishAt != nil && !slices.Contains(scheduledPlatforms, v.Platform) || !equalSchedule(v.ScheduledPublishAt, input.ScheduledPublishAt) || !canDispatch(parent, v) {
					return ErrConflict
				}
				if e = requireSafeAttemptHistory(tx, v, 0); e != nil {
					return e
				}
				a := model.Attempt{AdmissionSlot: use.WindowSlot, AutomaticSlot: &slot, AdmissionV2: true, ExecutionGroupNo: v.ExecutionGroupNo,
					PublicationID: v.ID, AttemptNo: v.AttemptCount + 1, ExecutorUserID: user, ProfileID: input.ProfileID, ClaimRequestKey: key, Input: input,
					Status: model.AttemptStatusRunning, Stage: model.AttemptStageClaimed, StartedAt: now, HeartbeatAt: now, Steps: []byte(`[]`), Evidence: []byte(`{}`)}
				if e = tx.Create(&a).Error; e != nil {
					return e
				}
				if e = tx.Model(&model.ProfileUse{}).Where("id=?", use.ID).Update("attempt_id", a.ID).Error; e != nil {
					return e
				}
				if e = updateTask(tx, v, map[string]any{"status": model.StatusRunning, "current_attempt_id": a.ID, "attempt_count": a.AttemptNo, "updated_at": now}); e != nil {
					return e
				}
				if e = audit(tx, user, v.ID, "publication.claim", v.Revision+1); e != nil {
					return e
				}
				v.Revision++
				v.Status, v.CurrentAttemptID, v.AttemptCount = model.StatusRunning, &a.ID, a.AttemptNo
				v.CanCancel = true
				claimed = model.Claim{Task: v, Attempt: a, ExecutionGroupNo: v.ExecutionGroupNo, EffectiveCapacity: &cap}
				if s.PublishPolicy != nil {
					claimed.PublishMethod = s.PublishPolicy.DefaultMethod(v.Platform)
				}
				logPublishEvent("info", publishLogFields{
					Event: "publication.claim", TaskID: v.ID, AttemptID: a.ID, Platform: v.Platform, UID: v.PlatformAccountUID, ProfileID: a.ProfileID, Stage: string(a.Stage),
				})
				return nil
			})
			if e == nil {
				return &claimed, nil
			}
			var duplicate *driver.MySQLError
			if errors.As(e, &duplicate) && duplicate.Number == 1062 {
				if prior, err := s.automaticPrior(user, key, scheduledPlatforms); err != nil || prior != nil {
					return prior, err
				}
				continue
			}
			if errors.Is(e, errOwnerCapacityFull) {
				logPublishEvent("info", publishLogFields{
					Event: "claim.skipped", TaskID: candidate.ID, Platform: candidate.Platform, UID: candidate.PlatformAccountUID, Code: model.CodeQueueCapacityFull,
				})
				return s.automaticPrior(user, key, scheduledPlatforms)
			}
			if errors.Is(e, ErrConflict) || errors.Is(e, ErrNotFound) || errors.Is(e, ErrProfileUse) || errors.Is(e, ErrCapacityWait) || errors.Is(e, ErrParentBlocked) {
				skipCode := model.CodeConflictState
				switch {
				case errors.Is(e, ErrProfileUse):
					skipCode = model.CodeBrowserProfileBusy
				case errors.Is(e, ErrCapacityWait):
					skipCode = model.CodeQueueAccountCooldown
				case errors.Is(e, ErrParentBlocked):
					skipCode = model.CodeConflictParentBlocked
				case errors.Is(e, ErrInputChanged):
					skipCode = model.CodeContentInputChanged
				}
				logPublishEvent("info", publishLogFields{
					Event: "claim.skipped", TaskID: candidate.ID, Platform: candidate.Platform, UID: candidate.PlatformAccountUID, Code: skipCode,
				})
				continue
			}
			return nil, e
		}
		if len(candidates) < 100 {
			return s.automaticPrior(user, key, scheduledPlatforms)
		}
		// A Profile/input conflict does not change the queued row. Continue past
		// this page so old blocked tasks cannot hide later independent work.
		after = candidates[len(candidates)-1].ID
	}
}

// Retry only pure database races, before any external action or grant signing.
// A user-slot collision must re-read availability in a fresh transaction.
func pureTransaction(db *gorm.DB, work func(*gorm.DB) error) error {
	for attempt := 0; ; attempt++ {
		e := currentTransaction(db, work)
		var deadlock *driver.MySQLError
		retry := errors.As(e, &deadlock) && (deadlock.Number == 1213 || deadlock.Number == 1062 && (strings.Contains(deadlock.Message, "uq_attempt_user_slot") || strings.Contains(deadlock.Message, "uq_publication_window_slot") || strings.Contains(deadlock.Message, "uq_publication_automatic_slot")))
		if !retry || attempt >= 2 {
			return e
		}
	}
}
func (s ExecutionStore) Attempt(task uint64) ([]model.Attempt, error) {
	v := []model.Attempt{}
	e := s.DB.Where("publication_id=?", task).Order("attempt_no").Find(&v).Error
	return v, e
}
const staleAttemptHeartbeatTimeout = 90 * time.Second

func (s ExecutionStore) InterruptStale(now time.Time) error {
	var candidates []model.Attempt
	if e := s.DB.Where("status=? AND heartbeat_at<?", model.AttemptStatusRunning, now.Add(-staleAttemptHeartbeatTimeout)).Order("id").Limit(100).Find(&candidates).Error; e != nil {
		return e
	}
	for _, candidate := range candidates {
		e := currentTransaction(s.DB, func(tx *gorm.DB) error {
			v, e := taskSnapshot(tx, candidate.PublicationID)
			if e != nil {
				return e
			}
			parent, e := lockTaskBatch(tx, v)
			if e != nil {
				return e
			}
			if e = lockPublishUse(tx, candidate.ID); e != nil {
				return e
			}
			v, e = taskSnapshot(tx, candidate.PublicationID)
			if e != nil {
				return e
			}
			var a model.Attempt
			if e := tx.First(&a, candidate.ID).Error; e != nil {
				return e
			}
			if v.CurrentAttemptID == nil || *v.CurrentAttemptID != a.ID || a.ResolvedAt != nil || a.Status != model.AttemptStatusRunning || !a.HeartbeatAt.Before(now.Add(-staleAttemptHeartbeatTimeout)) {
				return nil
			}
			if e := updateTask(tx, v, map[string]any{"status": model.StatusUncertain, "failure_code": model.CodeAgentHeartbeatLost, "failure_message": "客户端心跳超时，请核实发布结果", "updated_at": now}); e != nil {
				return e
			}
			if e := updateAttempt(tx, a, map[string]any{"status": model.AttemptStatusInterrupted, "stage": model.AttemptStageConnectionLost, "error_code": model.CodeAgentHeartbeatLost, "finished_at": now}); e != nil {
				return e
			}
			if e = audit(tx, 0, v.ID, "publication.connection_lost", v.Revision+1); e != nil {
				return e
			}
			logPublishEvent("warn", publishLogFields{
				Event: "publication.heartbeat_timeout", TaskID: v.ID, AttemptID: a.ID, Platform: v.Platform, UID: v.PlatformAccountUID, ProfileID: a.ProfileID, Code: model.CodeAgentHeartbeatLost,
			})
			return advanceBatch(tx, parent, now)
		})
		if e != nil && !errors.Is(e, ErrConflict) {
			return e
		}
	}
	return nil
}

// ProfileReferenced includes pending tasks and completed historical attempts.
func ProfileReferenced(db *gorm.DB, profile string) (bool, error) {
	var n int64
	if e := db.Model(&model.Attempt{}).Where("browser_profile_id=?", profile).Count(&n).Error; e != nil {
		return false, e
	}
	if n > 0 {
		return true, nil
	}
	e := db.Model(&model.Task{}).Where("browser_profile_id=?", profile).Count(&n).Error
	return n > 0, e
}

// ProfileExecutionBusy observes occupancy; unique constraints enforce admission.
func ProfileExecutionBusy(tx *gorm.DB, profile string) error {
	var n int64
	if e := tx.Model(&model.Attempt{}).Where("active_profile_id=?", profile).Count(&n).Error; e != nil {
		return e
	}
	if n > 0 {
		return ErrConflict
	}
	return nil
}
