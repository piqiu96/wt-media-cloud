package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"github.com/wt-media/wt-media-cloud/internal/infra/media"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"gorm.io/gorm"
)

// ErrComposeCommitLost means the success transaction found the task row no
// longer running under the caller — cancelled, reaped or finished elsewhere.
// The output insert rolls back with it, so no asset row survives without a
// success task behind it.
var ErrComposeCommitLost = errors.New("compose output commit lost the task row")

// errNoClaimableTask rolls the claim transaction back (nothing was written)
// and is translated to found=false at the boundary.
var errNoClaimableTask = errors.New("no claimable compose task")

// CheckComposeCapacity keeps every worker on one deployment-wide limit. The
// row is changed by a controlled database migration when capacity changes.
func CheckComposeCapacity(expected int) error {
	var actual int
	if err := database.DB().Raw(`SELECT max_running FROM compose_worker_capacity WHERE id = 1`).Row().Scan(&actual); err != nil {
		return fmt.Errorf("read compose worker capacity: %w", err)
	}
	if actual != expected {
		return fmt.Errorf("compose worker global concurrency %d differs from database capacity %d", expected, actual)
	}
	return nil
}

// Worker lifecycle writes for compose tasks (engineering spec §5). Every
// mutation is a conditional UPDATE keyed by the current status and the
// claiming node, so a worker whose lease has been taken over — or a cancel
// racing the commit — can never move a row it no longer owns. Rows-affected 0
// means "not yours anymore"; the caller reloads and reacts, never retries
// blindly.

// ClaimNextComposeTask atomically claims the oldest claimable pending task:
// one row SELECT ... FOR UPDATE SKIP LOCKED inside a transaction, then a
// conditional UPDATE that flips it to running with the caller's node id and
// fresh lease. attempt_count is incremented here, on every claim, so retries
// are counted by how often work actually started, not by how often failures
// were recorded.
func (ComposeTaskStore) ClaimNextComposeTask(nodeID int64, lease time.Duration) (model.ComposeTask, bool, error) {
	return claimNextComposeTask(database.DB(), nodeID, lease, time.Now())
}

func claimNextComposeTask(db *gorm.DB, nodeID int64, lease time.Duration, now time.Time) (model.ComposeTask, bool, error) {
	var claimed model.ComposeTask
	found := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var limit, running int64
		if err := tx.Raw(`SELECT max_running FROM compose_worker_capacity WHERE id = 1 FOR UPDATE`).Row().Scan(&limit); err != nil {
			return err
		}
		// An uncertain process may still be executing. Only an explicit review of
		// its current attempt releases that slot; missing evidence stays occupied.
		if err := tx.Raw(`SELECT COUNT(*) FROM compose_tasks WHERE status = 'running' OR (status = 'failed' AND error_code = 'execution_uncertain' AND NOT EXISTS (SELECT 1 FROM compose_task_attempts a WHERE a.task_id = compose_tasks.id AND a.attempt = compose_tasks.attempt_count AND a.uncertain_reviewed_at IS NOT NULL))`).Row().Scan(&running); err != nil {
			return err
		}
		if running >= limit {
			return errNoClaimableTask
		}
		var taskID int64
		var aspect string
		err := tx.Raw(`SELECT id,(SELECT aspect FROM compose_strategies WHERE id=compose_tasks.compose_strategy_id) FROM compose_tasks WHERE status = 'pending' AND attempt_count < max_attempts AND (next_attempt_at IS NULL OR next_attempt_at <= ?) ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED`, now).Row().Scan(&taskID, &aspect)
		if errors.Is(err, sql.ErrNoRows) {
			return errNoClaimableTask
		}
		if err != nil {
			return err
		}
		result := tx.Exec(`UPDATE compose_tasks SET status = 'running', claimed_node_id = ?, lease_expires_at = ?, heartbeat_at = ?, next_attempt_at = NULL, started_at = COALESCE(started_at, ?), attempt_count = attempt_count + 1, updated_at = ? WHERE id = ? AND status = 'pending' AND (next_attempt_at IS NULL OR next_attempt_at <= ?)`, nodeID, now.Add(lease), now, now, now, taskID, now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errNoClaimableTask
		}
		item, foundOne, err := findComposeTask(tx, taskID)
		if err != nil || !foundOne {
			return err
		}
		// One attempt row per claim (M4-G). A manual retry already opened
		// the row as source=manual/pending — the duplicate-key branch only
		// stamps started_at and the running outcome, never the source.
		if err := tx.Exec(`INSERT INTO compose_task_attempts (task_id, attempt, source, outcome, started_at, created_at, updated_at) VALUES (?, ?, 'auto', 'running', ?, ?, ?) ON DUPLICATE KEY UPDATE started_at = VALUES(started_at), outcome = 'running', updated_at = VALUES(updated_at)`, item.ID, item.AttemptCount, now, now, now).Error; err != nil {
			return err
		}
		item.Aspect = media.Aspect(aspect)
		claimed, found = item, true
		return nil
	})
	if err != nil {
		if errors.Is(err, errNoClaimableTask) {
			return model.ComposeTask{}, false, nil
		}
		return model.ComposeTask{}, false, err
	}
	return claimed, found, nil
}

// RenewComposeLease extends the caller's own running lease; a worker that
// lost the row (reaped, cancelled, finished) gets false and must stop working
// on it.
func (ComposeTaskStore) RenewComposeLease(taskID, nodeID int64, attempt int, lease time.Duration) (bool, error) {
	return renewComposeLease(database.DB(), taskID, nodeID, attempt, lease, time.Now())
}

func renewComposeLease(db *gorm.DB, taskID, nodeID int64, attempt int, lease time.Duration, now time.Time) (bool, error) {
	result := db.Exec(`UPDATE compose_tasks SET lease_expires_at = ?, heartbeat_at = ?, updated_at = ? WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND lease_expires_at > ?`, now.Add(lease), now, now, taskID, nodeID, attempt, now)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// ReportComposeProgress writes the stage projection for a task the caller
// still owns. Progress values are stage boundaries decided by the service —
// the repository does not compute them.
func (ComposeTaskStore) ReportComposeProgress(taskID, nodeID int64, attempt int, stage string, progress int) (bool, error) {
	return reportComposeProgress(database.DB(), taskID, nodeID, attempt, stage, progress, time.Now())
}

func reportComposeProgress(db *gorm.DB, taskID, nodeID int64, attempt int, stage string, progress int, now time.Time) (bool, error) {
	result := db.Exec(`UPDATE compose_tasks SET stage = ?, progress = ?, updated_at = ? WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND lease_expires_at > ?`, stage, progress, now, taskID, nodeID, attempt, now)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// RecordComposeAttemptStep appends one finished step to the attempt the caller
// still owns (M4-G execution log). Best-effort evidence, never a control
// signal: the caller ignores the result, and an attempt that was reaped,
// cancelled, requeued or re-claimed since the step finished answers rows
// affected 0 — which simply stops the log where it stopped. The append is one
// statement under the same guard as every other lifecycle write (own node, own
// attempt, lease alive, still running), so a lost race can only drop a step,
// never duplicate one or write it onto another attempt.
func (ComposeTaskStore) RecordComposeAttemptStep(taskID, nodeID int64, attempt int, step model.ComposeTaskAttemptStep) (bool, error) {
	return recordComposeAttemptStep(database.DB(), taskID, nodeID, attempt, step, time.Now())
}

func recordComposeAttemptStep(db *gorm.DB, taskID, nodeID int64, attempt int, step model.ComposeTaskAttemptStep, now time.Time) (bool, error) {
	payload, err := model.EncodeComposeAttemptStep(step)
	if err != nil {
		return false, err
	}
	result := db.Exec(`UPDATE compose_task_attempts a JOIN compose_tasks t ON t.id = a.task_id SET a.steps_json = JSON_ARRAY_APPEND(COALESCE(a.steps_json, JSON_ARRAY()), '$', CAST(? AS JSON)), a.updated_at = ? WHERE a.task_id = ? AND a.attempt = ? AND a.outcome = 'running' AND t.claimed_node_id = ? AND t.attempt_count = ? AND t.status = 'running' AND t.lease_expires_at > ?`, string(payload), now, taskID, attempt, nodeID, attempt, now)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// RequestComposeCancel flags a running task for the worker's controlled stop
// and audits the request (change.md: audit on cancel). A pending task never
// reaches here — the service cancels it directly with CancelAudited.
func (ComposeTaskStore) RequestComposeCancel(taskID, actorID int64, action string) (bool, error) {
	return requestComposeCancel(database.DB(), taskID, actorID, action, time.Now())
}

func requestComposeCancel(db *gorm.DB, taskID, actorID int64, action string, now time.Time) (bool, error) {
	requested := false
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE compose_tasks SET cancel_requested = 1, updated_at = ? WHERE id = ? AND status = 'running' AND cancel_requested = 0`, now, taskID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		item, found, err := findComposeTask(tx, taskID)
		if err != nil || !found {
			return err
		}
		requested = true
		return appendComposeTaskAudit(tx, item, action, actorID, now)
	})
	if err != nil {
		return false, err
	}
	return requested, nil
}

// ConfirmComposeCancel is the worker's side of the running-cancel protocol:
// the row becomes cancelled only once the caller has stopped the process and
// disposed temp files, and only if a cancel was actually requested.
func (ComposeTaskStore) ConfirmComposeCancel(taskID, nodeID int64, attempt int) (bool, error) {
	return confirmComposeCancel(database.DB(), taskID, nodeID, attempt, time.Now())
}

func confirmComposeCancel(db *gorm.DB, taskID, nodeID int64, attempt int, now time.Time) (bool, error) {
	confirmed := false
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE compose_tasks SET status = 'cancelled', finished_at = ?, updated_at = ? WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND cancel_requested = 1 AND lease_expires_at > ?`, now, now, taskID, nodeID, attempt, now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		confirmed = true
		return closeRunningComposeTaskAttempt(tx, taskID, "cancelled", "", "", now)
	})
	if err != nil {
		return false, err
	}
	return confirmed, nil
}

// CommitComposeOutput persists the verified output and the success flip in
// one transaction (spec §6.3): the output row exists only if the task row is
// still running and un-cancelled under the claiming node, and the task is
// success only if the output row was written.
//
// The attempt's closing step rides in the same transaction. It has to: the
// success flip closes the attempt, so a step appended afterwards could never
// pass the append guard — inside, the last line of the log and the success it
// reports are one fact. step carries what the worker measured (its start, its
// finish, its duration) and leaves the outcome to this write; the output row
// id is filled in here because only the INSERT knows it.
func (s ComposeTaskStore) CommitComposeOutput(out model.CompositeOutput, outputKey string, nodeID int64, attempt int, step model.ComposeTaskAttemptStep) (model.ComposeOutputCommit, error) {
	return commitComposeOutput(database.DB(), out, outputKey, nodeID, attempt, step, time.Now(), s.LockFiles)
}

func commitComposeOutput(db *gorm.DB, out model.CompositeOutput, outputKey string, nodeID int64, attempt int, step model.ComposeTaskAttemptStep, now time.Time, lockFiles func(*gorm.DB, []int64) error) (model.ComposeOutputCommit, error) {
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := out.ReadCovers(); err != nil {
			return err
		}
		if len(out.CoverCandidates) > 0 {
			ids := make([]int64, len(out.CoverCandidates))
			for index, candidate := range out.CoverCandidates {
				ids[index] = candidate.FileID
			}
			if lockFiles == nil {
				return errors.New("thumbnail file locking unavailable")
			}
			if err := lockFiles(tx, ids); err != nil {
				return err
			}
		}
		out.CreatedAt, out.UpdatedAt = now, now
		out.Video = model.ComposeOutputVideo{Status: "ready", CheckedAt: &now}
		if err := tx.Create(&out).Error; err != nil {
			return err
		}
		if out.Name != "" {
			out.FileName = model.ComposeOutputFileName(out.Name, out.ID, ".mp4")
			if err := tx.Exec(`UPDATE composite_outputs SET file_name=? WHERE id=?`, out.FileName, out.ID).Error; err != nil {
				return err
			}
		}
		result := tx.Exec(`UPDATE compose_tasks SET status = 'success', error_code = '', error_message = '', output_object_key = ?, composite_output_id = ?, finished_at = ?, progress = 100, cancel_requested = 0, updated_at = ? WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND cancel_requested = 0 AND lease_expires_at > ?`, outputKey, out.ID, now, now, out.TaskID, nodeID, attempt, now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrComposeCommitLost
		}
		if err := closeRunningComposeTaskAttempt(tx, out.TaskID, "success", "", "", now); err != nil {
			return err
		}
		outputID := out.ID
		step.Outcome = model.ComposeStepOutcomeSuccess
		step.Metrics.OutputID = &outputID
		payload, err := model.EncodeComposeAttemptStep(step)
		if err != nil {
			return err
		}
		// The row was closed to 'success' a statement ago in this transaction,
		// so matching on it is what keeps the step on the attempt that earned it.
		return tx.Exec(`UPDATE compose_task_attempts SET steps_json = JSON_ARRAY_APPEND(COALESCE(steps_json, JSON_ARRAY()), '$', CAST(? AS JSON)), updated_at = ? WHERE task_id = ? AND attempt = ? AND outcome = 'success'`, string(payload), now, out.TaskID, attempt).Error
	})
	if err != nil {
		return model.ComposeOutputCommit{}, err
	}
	return model.ComposeOutputCommit{OutputID: out.ID, TaskID: out.TaskID}, nil
}

// ReleaseComposeForRetry requeues a transiently failed attempt. attempt_count
// stays where the claim left it; the next claim re-reads the attempt cap.
func (ComposeTaskStore) ReleaseComposeForRetry(taskID, nodeID int64, attempt int, errorCode, message string) (bool, error) {
	return releaseComposeForRetry(database.DB(), taskID, nodeID, attempt, errorCode, message, time.Now())
}

func releaseComposeForRetry(db *gorm.DB, taskID, nodeID int64, attempt int, errorCode, message string, now time.Time) (bool, error) {
	return requeueRunningComposeTask(db, taskID, nodeID, attempt, false, errorCode, message, now)
}

// composeRetryDelay is durable backoff measured from the failed attempt's
// database transition. The cap prevents pathological waits for manually
// raised attempt budgets while keeping a rapid first recovery.
func composeRetryDelay(attempt int) time.Duration {
	delay := 30 * time.Second
	for i := 1; i < attempt && delay < 15*time.Minute; i++ {
		delay *= 2
		if delay > 15*time.Minute {
			return 15 * time.Minute
		}
	}
	return delay
}

// FailComposeTask records the terminal failure of an attempt the caller owns.
func (ComposeTaskStore) FailComposeTask(taskID, nodeID int64, attempt int, errorCode, message string) (bool, error) {
	return failComposeTask(database.DB(), taskID, nodeID, attempt, errorCode, message, time.Now())
}

func failComposeTask(db *gorm.DB, taskID, nodeID int64, attempt int, errorCode, message string, now time.Time) (bool, error) {
	failed := false
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE compose_tasks SET status = 'failed', error_code = ?, error_message = ?, finished_at = ?, updated_at = ? WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND lease_expires_at > ?`, errorCode, message, now, now, taskID, nodeID, attempt, now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		failed = true
		return closeRunningComposeTaskAttempt(tx, taskID, "failed", errorCode, message, now)
	})
	if err != nil {
		return false, err
	}
	return failed, nil
}

// RequeueExpiredComposeLease takes a dead worker's row back: the UPDATE only
// lands when the lease has already lapsed under the previous node, so a live
// worker's row — or one already taken over — cannot be touched by the scan.
// attempt_count is left alone; the next claim re-reads the cap.
func (ComposeTaskStore) RequeueExpiredComposeLease(taskID, previousNodeID int64, attempt int, errorCode, message string) (bool, error) {
	return requeueExpiredComposeLease(database.DB(), taskID, previousNodeID, attempt, errorCode, message, time.Now())
}

func requeueExpiredComposeLease(db *gorm.DB, taskID, previousNodeID int64, attempt int, errorCode, message string, now time.Time) (bool, error) {
	return requeueRunningComposeTask(db, taskID, previousNodeID, attempt, true, errorCode, message, now)
}

// FailExpiredComposeLease terminalizes a dead worker's row whose attempt
// budget is spent, under the same lapsed-lease guard as the requeue.
func (ComposeTaskStore) FailExpiredComposeLease(taskID, previousNodeID int64, attempt int, errorCode, message string) (bool, error) {
	return failExpiredComposeLease(database.DB(), taskID, previousNodeID, attempt, errorCode, message, time.Now())
}

func failExpiredComposeLease(db *gorm.DB, taskID, previousNodeID int64, attempt int, errorCode, message string, now time.Time) (bool, error) {
	failed := false
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE compose_tasks SET status = 'failed', error_code = ?, error_message = ?, finished_at = ?, updated_at = ? WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running' AND lease_expires_at < ?`, errorCode, message, now, now, taskID, previousNodeID, attempt, now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		failed = true
		return closeRunningComposeTaskAttempt(tx, taskID, "failed", errorCode, message, now)
	})
	if err != nil {
		return false, err
	}
	return failed, nil
}

// requeueRunningComposeTask sends one owned running attempt back to pending
// (transient failure or reaper takeover). It captures the task's stage and
// attempt number before the update clears them, closes that attempt row as
// failed, and requeues the task — all in one transaction, so a reader never
// sees a pending task whose last attempt is still open. A lapsed lease is
// part of the guard when the caller is the reaper.
func requeueRunningComposeTask(db *gorm.DB, taskID, nodeID int64, attempt int, lapsed bool, errorCode, message string, now time.Time) (bool, error) {
	requeued := false
	err := db.Transaction(func(tx *gorm.DB) error {
		selectSQL := `SELECT stage, attempt_count FROM compose_tasks WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running'`
		args := []any{taskID, nodeID, attempt}
		if lapsed {
			selectSQL += ` AND lease_expires_at < ?`
			args = append(args, now)
		} else {
			selectSQL += ` AND lease_expires_at > ?`
			args = append(args, now)
		}
		var stage string
		var attempt int64
		err := tx.Raw(selectSQL, args...).Row().Scan(&stage, &attempt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		updateSQL := `UPDATE compose_tasks SET status = 'pending', claimed_node_id = NULL, lease_expires_at = NULL, heartbeat_at = NULL, stage = '', error_code = ?, error_message = ?, next_attempt_at = ?, updated_at = ? WHERE id = ? AND claimed_node_id = ? AND attempt_count = ? AND status = 'running'`
		updateArgs := []any{errorCode, message, now.Add(composeRetryDelay(int(attempt))), now, taskID, nodeID, attempt}
		if lapsed {
			updateSQL += ` AND lease_expires_at < ?`
			updateArgs = append(updateArgs, now)
		} else {
			updateSQL += ` AND lease_expires_at > ?`
			updateArgs = append(updateArgs, now)
		}
		result := tx.Exec(updateSQL, updateArgs...)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		requeued = true
		return closeComposeTaskAttemptByNumber(tx, taskID, attempt, "failed", errorCode, message, stage, now)
	})
	if err != nil {
		return false, err
	}
	return requeued, nil
}

// Retry requeues one failed or cancelled task for another attempt (M4-G, PRD
// §5.8.5): the creation-time snapshot never changes, attempt_count keeps its
// history — attempt numbering is monotonic because the attempt table is unique
// on (task_id, attempt) — and max_attempts is rebased to attempt_count plus the
// full automatic quota, so the operator authorizes a run that again tolerates
// composeAutoRetryQuota transient failures. The manual attempt row is opened
// here so the audit trail shows who authorized the run.
//
// The guarded UPDATE refuses anything but a cancelled row or a failed row that
// is not execution_uncertain: an uncertain outcome has its own administrator
// verification path and must not be re-run around it. The service maps the
// refusal to compose_task_not_retryable.
func (ComposeTaskStore) Retry(item model.ComposeTask, actorID int64, action string) (bool, error) {
	return retryComposeTask(database.DB(), item.ID, actorID, action, time.Now())
}

func retryComposeTask(db *gorm.DB, taskID, actorID int64, action string, now time.Time) (bool, error) {
	retried := false
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE compose_tasks SET status = 'pending', claimed_node_id = NULL, lease_expires_at = NULL, heartbeat_at = NULL, next_attempt_at = NULL, cancel_requested = 0, stage = '', progress = 0, started_at = NULL, finished_at = NULL, error_code = '', error_message = '', max_attempts = attempt_count + ?, updated_at = ? WHERE id = ? AND (status = 'cancelled' OR (status = 'failed' AND error_code <> 'execution_uncertain'))`, composeAutoRetryQuota, now, taskID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return nil
		}
		item, found, err := findComposeTask(tx, taskID)
		if err != nil || !found {
			return err
		}
		// Cancelling a still-pending task closes the placeholder row this insert
		// opened, so retrying again lands on the same attempt number: reopen it
		// instead of colliding with uq_compose_task_attempts_task_attempt.
		if err := tx.Exec(`INSERT INTO compose_task_attempts (task_id, attempt, source, outcome, created_at, updated_at) VALUES (?, ?, 'manual', 'pending', ?, ?) ON DUPLICATE KEY UPDATE outcome = 'pending', started_at = NULL, finished_at = NULL, stage = '', error_code = '', error_message = '', staging_cleaned_at = NULL, updated_at = VALUES(updated_at)`, item.ID, item.AttemptCount+1, now, now).Error; err != nil {
			return err
		}
		retried = true
		return appendComposeTaskAudit(tx, item, action, actorID, now)
	})
	if err != nil {
		return false, err
	}
	return retried, nil
}

// closeRunningComposeTaskAttempt closes the current attempt of a task whose
// stage survives the transition (terminal failure, success, worker-confirmed
// cancel) — the JOIN copies the stage the attempt actually reached.
func closeRunningComposeTaskAttempt(tx *gorm.DB, taskID int64, outcome, errorCode, message string, now time.Time) error {
	return tx.Exec(`UPDATE compose_task_attempts a JOIN compose_tasks t ON t.id = a.task_id SET a.outcome = ?, a.error_code = ?, a.error_message = ?, a.finished_at = ?, a.stage = t.stage, a.updated_at = ? WHERE a.task_id = ? AND a.attempt = t.attempt_count AND a.outcome = 'running'`, outcome, errorCode, message, now, now, taskID).Error
}

func closeComposeTaskAttemptByNumber(tx *gorm.DB, taskID, attempt int64, outcome, errorCode, message, stage string, now time.Time) error {
	return tx.Exec(`UPDATE compose_task_attempts SET outcome = ?, error_code = ?, error_message = ?, finished_at = ?, stage = ?, updated_at = ? WHERE task_id = ? AND attempt = ? AND outcome IN ('pending', 'running')`, outcome, errorCode, message, now, stage, now, taskID, attempt).Error
}

// FindStagingCleanupCandidates only exposes attempts whose execution has a
// known terminal outcome. An execution_uncertain attempt is excluded until
// an administrator's verification record confirms the old process stopped.
func (ComposeTaskStore) FindStagingCleanupCandidates(limit int) ([]model.ComposeStagingCleanupCandidate, error) {
	return findComposeStagingCleanupCandidates(database.DB(), limit)
}

func findComposeStagingCleanupCandidates(db *gorm.DB, limit int) ([]model.ComposeStagingCleanupCandidate, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := db.Raw(`SELECT a.task_id, a.attempt FROM compose_task_attempts a WHERE a.staging_cleaned_at IS NULL AND a.outcome IN ('success', 'failed', 'cancelled') AND (a.error_code <> 'execution_uncertain' OR a.uncertain_reviewed_at IS NOT NULL) AND a.attempt > 0 ORDER BY a.id LIMIT ?`, limit).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.ComposeStagingCleanupCandidate, 0)
	for rows.Next() {
		var item model.ComposeStagingCleanupCandidate
		if err := rows.Scan(&item.TaskID, &item.Attempt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (ComposeTaskStore) MarkStagingCleaned(taskID int64, attempt int) (bool, error) {
	return markComposeStagingCleaned(database.DB(), taskID, attempt, time.Now())
}

func markComposeStagingCleaned(db *gorm.DB, taskID int64, attempt int, now time.Time) (bool, error) {
	result := db.Exec(`UPDATE compose_task_attempts a SET a.staging_cleaned_at = ? WHERE a.task_id = ? AND a.attempt = ? AND a.staging_cleaned_at IS NULL AND a.outcome IN ('success', 'failed', 'cancelled') AND (a.error_code <> 'execution_uncertain' OR a.uncertain_reviewed_at IS NOT NULL)`, now, taskID, attempt)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

// FindExpiredComposeLeases lists running tasks whose lease has lapsed — the
// recovery scan's only input (spec §5.3). It reads; it never mutates.
func (ComposeTaskStore) FindExpiredComposeLeases() ([]model.ComposeTask, error) {
	return findExpiredComposeLeases(database.DB(), time.Now())
}

func findExpiredComposeLeases(db *gorm.DB, now time.Time) ([]model.ComposeTask, error) {
	rows, err := db.Raw(`SELECT `+composeTaskColumns+` FROM compose_tasks WHERE status = 'running' AND lease_expires_at IS NOT NULL AND lease_expires_at < ? ORDER BY id`, now).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.ComposeTask, 0)
	for rows.Next() {
		item, err := scanComposeTask(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
