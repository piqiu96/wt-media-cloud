package repository

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	identity "github.com/wt-media/wt-media-cloud/internal/shared/identity"
	"gorm.io/gorm"
)

const replicationBatchKeyPrefix = "repl:"

var ErrReplicationTaskNotRetryable = errors.New("replication compose task is not retryable")

type ReplicationComposeItem struct {
	TaskID       int64
	Status       model.ComposeTaskStatus
	OutputID     *int64
	ErrorCode    string
	ErrorMessage string
}

func ReplicationComposeItemFromTask(task model.ComposeTask) ReplicationComposeItem {
	return ReplicationComposeItem{TaskID: task.ID, Status: task.Status, OutputID: task.CompositeOutput, ErrorCode: task.ErrorCode, ErrorMessage: task.ErrorMessage}
}

func CreateReplicationBatch(command ManualBatchCommand) (ManualBatchResult, error) {
	return createReplicationBatch(database.DB(), command, time.Now().UTC())
}

func createReplicationBatch(db *gorm.DB, command ManualBatchCommand, now time.Time) (ManualBatchResult, error) {
	if len(command.MaterialIDs) != 1 || len(command.RequestKey) != 64 || command.ResolveSettings == nil {
		return ManualBatchResult{}, ErrManualBatchInvalid
	}
	command.RequestKey = replicationBatchKeyPrefix + command.RequestKey[:64-len(replicationBatchKeyPrefix)]
	resolve := command.ResolveSettings
	var result ManualBatchResult
	err := db.Transaction(func(tx *gorm.DB) error {
		command.ResolveSettings = func(strategy model.ComposeStrategy, template model.ComposeTemplate) ([]model.ComposeOutputSetting, error) {
			groups, err := resolve(strategy, template)
			if err != nil || strategy.OperatorID == nil {
				return groups, err
			}
			// 手动批次只有在创建新批次时才解析配置。沿用策略、模板、负责人、素材的锁顺序。
			var owner identity.UserID
			err = tx.Raw(`SELECT u.id FROM users u JOIN user_category_scopes s ON s.user_id=u.id WHERE u.id=? AND u.team_id=? AND s.category_id=? AND u.status='enabled' AND u.role IN ('operator','senior_operator') LIMIT 1 FOR UPDATE`, *strategy.OperatorID, strategy.TeamID, strategy.CategoryID).Row().Scan(&owner)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrManualBatchInvalid
			}
			if err != nil {
				return nil, err
			}
			var materialID int64
			err = tx.Raw(`SELECT m.id FROM materials m JOIN source_contents s ON m.source_content_id=s.id WHERE m.id=? AND m.team_id=? AND s.team_id=m.team_id AND s.category_id=? AND m.status='available' FOR UPDATE`, command.MaterialIDs[0], strategy.TeamID, strategy.CategoryID).Row().Scan(&materialID)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrNotFound
			}
			if err != nil {
				return nil, err
			}
			_, _, err = createOrRestoreUsage(tx, CreateUsageInput{TeamID: identity.TeamID(strategy.TeamID), MaterialID: materialID, UserID: owner}, now)
			return groups, err
		}
		var err error
		result, err = createManualBatch(tx, command, now)
		if err == nil && result.Batch == nil {
			return errReplicationBatchRejected
		}
		return err
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if errors.Is(err, errReplicationBatchRejected) {
		return result, nil
	}
	return result, err
}

var errReplicationBatchRejected = errors.New("replication batch has no accepted material")

func ReplicationComposition(batchID, actorID int64, retryIDs []int64, retryKey string, authorize func(model.ComposeTaskBatch) bool) ([]ReplicationComposeItem, error) {
	return replicationComposition(database.DB(), batchID, actorID, retryIDs, retryKey, authorize, time.Now().UTC())
}

func replicationComposition(db *gorm.DB, batchID, actorID int64, retryIDs []int64, retryKey string, authorize func(model.ComposeTaskBatch) bool, now time.Time) ([]ReplicationComposeItem, error) {
	var items []ReplicationComposeItem
	err := db.Transaction(func(tx *gorm.DB) error {
		batch, found, err := findComposeTaskBatch(tx, batchID)
		if err != nil {
			return err
		}
		if !found || !strings.HasPrefix(batch.RequestKey, replicationBatchKeyPrefix) || !authorize(batch) {
			return ErrNotFound
		}
		if len(retryIDs) > 0 {
			if err := retryReplicationCommand(tx, batchID, actorID, retryIDs, retryKey, now); err != nil {
				return err
			}
		}
		tasks, err := manualBatchTasks(tx, batchID)
		if err != nil {
			return err
		}
		items = make([]ReplicationComposeItem, 0, len(tasks))
		for _, task := range tasks {
			items = append(items, ReplicationComposeItemFromTask(task))
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	return items, err
}

func retryReplicationCommand(tx *gorm.DB, batchID, actorID int64, taskIDs []int64, key string, now time.Time) error {
	if key == "" {
		return retryReplicationRows(tx, batchID, actorID, taskIDs, now)
	}
	// 重试事实和请求回执在同一次提交中落库，允许编排 Worker 在丢失结果后安全续跑。
	var lockedBatchID int64
	if err := tx.Raw(`SELECT id FROM compose_task_batches WHERE id=? FOR UPDATE`, batchID).Row().Scan(&lockedBatchID); err != nil {
		return err
	}
	ids := slices.Clone(taskIDs)
	slices.Sort(ids)
	digest := sha256.Sum256([]byte(fmt.Sprintf("replication-retry:%d:%d:%s", actorID, batchID, key)))
	auditID := "replretry:" + hex.EncodeToString(digest[:])[:54]
	var stored []byte
	err := tx.Raw(`SELECT summary_json FROM audit_logs WHERE id=?`, auditID).Row().Scan(&stored)
	if err == nil {
		var receipt struct {
			TaskIDs []int64 `json:"task_ids"`
		}
		if err := json.Unmarshal(stored, &receipt); err != nil {
			return err
		}
		if !slices.Equal(ids, receipt.TaskIDs) {
			return ErrManualBatchConflict
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := retryReplicationRows(tx, batchID, actorID, ids, now); err != nil {
		return err
	}
	summary, err := json.Marshal(map[string][]int64{"task_ids": ids})
	if err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO audit_logs (id, actor_user_id, action, target_type, target_id, summary_json, created_at) VALUES (?, ?, 'compose_batch.replication_retry', 'compose_batch', ?, ?, ?)`, auditID, actorID, fmt.Sprint(batchID), summary, now).Error
}

func retryReplicationRows(tx *gorm.DB, batchID, actorID int64, taskIDs []int64, now time.Time) error {
	rows, err := tx.Raw(`SELECT id, status, error_code FROM compose_tasks WHERE batch_id=? AND id IN ? ORDER BY id FOR UPDATE`, batchID, taskIDs).Rows()
	if err != nil {
		return err
	}
	var seen int
	var hardFailure int64
	var failed []int64
	for rows.Next() {
		var taskID int64
		var status model.ComposeTaskStatus
		var code string
		if err := rows.Scan(&taskID, &status, &code); err != nil {
			rows.Close()
			return err
		}
		seen++
		if status == model.ComposeTaskFailed {
			if !model.RetryableComposeError(code) {
				hardFailure = taskID
			} else {
				failed = append(failed, taskID)
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if seen != len(taskIDs) {
		return ErrNotFound
	}
	if hardFailure != 0 {
		return fmt.Errorf("%w: task %d cannot be retried", ErrReplicationTaskNotRetryable, hardFailure)
	}
	for _, taskID := range failed {
		ok, err := retryComposeTask(tx, taskID, actorID, "compose_task.retry", now)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: task %d", ErrReplicationTaskNotRetryable, taskID)
		}
	}
	return nil
}
