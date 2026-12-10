package repository

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
)

func TestLiveReplicationCompositionReplaysAndRetriesOnlyScopedFailedRows(t *testing.T) {
	if os.Getenv("WT_MEDIA_TEST_LIVE_DB") != "1" {
		t.Skip("requires migrated loopback MySQL")
	}
	config.MustInitializeRuntimePaths()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range cfg.Databases {
		if db.Host != "127.0.0.1" && db.Host != "localhost" && db.Host != "::1" {
			t.Skip("requires loopback MySQL configuration")
		}
	}
	if err := database.Initialize(cfg.Databases); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	tx := database.DB().Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	var strategyID, actorID, materialID int64
	err = tx.Raw(`SELECT s.id,s.operator_id,m.id FROM compose_strategies s
 JOIN compose_templates t ON t.id=s.compose_template_id AND t.version=s.compose_template_version
 JOIN users u ON u.id=s.operator_id AND u.team_id=s.team_id AND u.status='enabled' AND u.role IN ('operator','senior_operator')
 JOIN user_category_scopes cs ON cs.user_id=u.id AND cs.category_id=s.category_id
 JOIN source_contents sc ON sc.team_id=s.team_id AND sc.category_id=s.category_id
 JOIN materials m ON m.source_content_id=sc.id AND m.team_id=s.team_id
 WHERE s.status='enabled' AND t.status='active' AND m.status='available'
 AND ((m.video_status='ready' AND COALESCE(m.source_object_key,'')<>'') OR COALESCE(sc.source_url,'')<>'') LIMIT 1`).Row().Scan(&strategyID, &actorID, &materialID)
	if err != nil {
		t.Fatalf("eligible fixture: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	command := ManualBatchCommand{ActorID: actorID, StrategyID: strategyID, OperatorID: actorID, Name: "复刻测试",
		RequestKey: fmt.Sprintf("%064x", now.UnixNano()), IntentHash: "replication-intent", MaterialIDs: []int64{materialID}, RemakeConfirmed: true,
		Authorize: func(s model.ComposeStrategy) error {
			if s.OperatorID == nil || *s.OperatorID != actorID {
				return ErrNotFound
			}
			return nil
		},
		ResolveSettings: func(model.ComposeStrategy, model.ComposeTemplate) ([]model.ComposeOutputSetting, error) {
			return []model.ComposeOutputSetting{{Key: "main", Name: "主片", Platforms: []string{"baidu"}, Copies: 3, Params: map[string]any{}}}, nil
		},
	}
	first, err := createReplicationBatch(tx, command, now)
	if err != nil || first.Batch == nil || len(first.Created) != 3 || first.Replayed {
		t.Fatalf("create: %+v, %v", first, err)
	}
	forbidden := func(model.ComposeTaskBatch) bool { return false }
	allowed := func(batch model.ComposeTaskBatch) bool { return batch.CreatedBy == actorID }
	if _, err := replicationComposition(tx, first.Batch.ID, actorID, nil, "", forbidden, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign read: %v", err)
	}
	command.ResolveSettings = func(model.ComposeStrategy, model.ComposeTemplate) ([]model.ComposeOutputSetting, error) {
		t.Fatal("replay resolved mutable settings")
		return nil, nil
	}
	second, err := createReplicationBatch(tx, command, now)
	if err != nil || second.Batch == nil || second.Batch.ID != first.Batch.ID || !second.Replayed || len(second.Created) != 3 {
		t.Fatalf("replay: %+v, %v", second, err)
	}
	for i, task := range second.Created {
		if task.ID != first.Created[i].ID || task.MaterialUsageID == nil {
			t.Fatalf("row %d changed: %+v", i, task)
		}
	}
	command.IntentHash = "different-intent"
	if _, err = createReplicationBatch(tx, command, now); !errors.Is(err, ErrManualBatchConflict) {
		t.Fatalf("intent conflict: %v", err)
	}
	failed, uncertain, success := first.Created[0].ID, first.Created[1].ID, first.Created[2].ID
	if err := tx.Exec(`UPDATE compose_tasks SET status='failed', error_code=CASE WHEN id=? THEN 'execution_uncertain' ELSE 'input_missing' END WHERE id IN (?,?)`, uncertain, failed, uncertain).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec(`UPDATE compose_tasks SET status='success',composite_output_id=9001 WHERE id=?`, success).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := replicationComposition(tx, first.Batch.ID, actorID, []int64{failed, uncertain}, "uncertain-001", allowed, now); !errors.Is(err, ErrReplicationTaskNotRetryable) {
		t.Fatalf("uncertain retry: %v", err)
	}
	if _, err := replicationComposition(tx, first.Batch.ID, actorID, []int64{failed, -1}, "foreign-001", allowed, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unrelated retry: %v", err)
	}
	before, err := replicationComposition(tx, first.Batch.ID, actorID, nil, "", allowed, now)
	if err != nil || len(before) != 3 || before[0].Status != model.ComposeTaskFailed {
		t.Fatalf("guarded retries wrote a row: %+v, %v", before, err)
	}
	for range 2 {
		items, err := replicationComposition(tx, first.Batch.ID, actorID, []int64{failed, success}, "retry-001", allowed, now)
		if err != nil || len(items) != 3 || items[0].TaskID != failed || items[0].Status != model.ComposeTaskPending || items[0].ErrorCode != "" ||
			items[1].Status != model.ComposeTaskFailed || items[1].ErrorCode != "execution_uncertain" || items[2].Status != model.ComposeTaskSuccess || items[2].OutputID == nil || *items[2].OutputID != 9001 {
			t.Fatalf("retry: %+v, %v", items, err)
		}
	}
	if err := tx.Exec(`UPDATE compose_tasks SET status='failed',error_code='input_missing' WHERE id=?`, failed).Error; err != nil {
		t.Fatal(err)
	}
	items, err := replicationComposition(tx, first.Batch.ID, actorID, []int64{success, failed}, "retry-001", allowed, now)
	if err != nil || items[0].Status != model.ComposeTaskFailed {
		t.Fatalf("lost response replay re-armed a subsequent failure: %+v, %v", items, err)
	}
	if _, err := replicationComposition(tx, first.Batch.ID, actorID, []int64{failed}, "retry-001", allowed, now); !errors.Is(err, ErrManualBatchConflict) {
		t.Fatalf("retry intent conflict: %v", err)
	}
	var attempts int
	if err := tx.Raw(`SELECT COUNT(*) FROM compose_task_attempts WHERE task_id=? AND source='manual' AND outcome='pending'`, failed).Row().Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("manual attempt count=%d, err=%v", attempts, err)
	}
}
