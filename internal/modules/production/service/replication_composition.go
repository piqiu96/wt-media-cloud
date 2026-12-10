package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

const MaxReplicationCopies = 50

type ReplicationComposeItem = repository.ReplicationComposeItem

type ReplicationComposition struct {
	BatchID int64
	Items   []ReplicationComposeItem
}

func StartReplicationComposition(actor identity.PublicUser, strategyID, materialID int64, platform string, targetCount int, requestKey, name string) (ReplicationComposition, error) {
	platform = strings.TrimSpace(platform)
	if actor.ID <= 0 || targetCount <= 0 || targetCount > MaxReplicationCopies || (platform != "bilibili" && platform != "baidu" && platform != "xiaohongshu") {
		return ReplicationComposition{}, ErrComposeTaskInvalid
	}
	result, err := wiredComposeTaskService().createManualBatch(actor, CreateComposeTasksInput{
		StrategyID: strategyID, OperatorID: int64(actor.ID), MaterialIDs: []int64{materialID}, RequestKey: requestKey, Name: name,
		RemakeConfirmed: true,
	}, replicationBatchStore{actor: actor, platform: platform, copies: targetCount})
	if errors.Is(err, repository.ErrNotFound) {
		return ReplicationComposition{}, ErrComposeTaskNotFound
	}
	if err != nil {
		return ReplicationComposition{}, err
	}
	if len(result.Failed) > 0 {
		return ReplicationComposition{}, fmt.Errorf("%w: %s", result.Failed[0].Err, result.Failed[0].Message)
	}
	if result.Batch == nil || len(result.Created) != targetCount {
		return ReplicationComposition{}, fmt.Errorf("%w: replication batch copy count mismatch", ErrComposeTaskConflict)
	}
	composition := ReplicationComposition{BatchID: result.Batch.ID, Items: make([]ReplicationComposeItem, 0, len(result.Created))}
	for _, task := range result.Created {
		composition.Items = append(composition.Items, repository.ReplicationComposeItemFromTask(task))
	}
	return composition, nil
}

type replicationBatchStore struct {
	actor    identity.PublicUser
	platform string
	copies   int
}

func (store replicationBatchStore) CreateManualBatch(command repository.ManualBatchCommand) (repository.ManualBatchResult, error) {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%d", command.IntentHash, store.platform, store.copies)))
	command.IntentHash = hex.EncodeToString(digest[:])
	authorize := command.Authorize
	command.Authorize = func(strategy model.ComposeStrategy) error {
		if strategy.OperatorID == nil || *strategy.OperatorID != int64(store.actor.ID) || !replicationMaterialScope(store.actor, identity.TeamID(strategy.TeamID), strategy.CategoryID) {
			return ErrComposeTaskNotFound
		}
		return authorize(strategy)
	}
	resolve := command.ResolveSettings
	command.ResolveSettings = func(strategy model.ComposeStrategy, template model.ComposeTemplate) ([]model.ComposeOutputSetting, error) {
		groups, err := resolve(strategy, template)
		if err != nil {
			return nil, err
		}
		return replicationSettings(groups, store.platform, store.copies)
	}
	return repository.CreateReplicationBatch(command)
}

func replicationSettings(groups []model.ComposeOutputSetting, platform string, count int) ([]model.ComposeOutputSetting, error) {
	eligible := make([]model.ComposeOutputSetting, 0, len(groups))
	for _, group := range groups {
		if slices.Contains(group.Platforms, platform) {
			eligible = append(eligible, group)
		}
	}
	if len(eligible) == 0 {
		return nil, fmt.Errorf("%w: strategy has no output setting for %s", ErrComposeTaskInvalid, platform)
	}
	// 按策略既定顺序和份数分配，目标超过一轮时使用同一组比例继续分配。
	copies := make([]int, len(eligible))
	for count > 0 {
		progressed := false
		for i, group := range eligible {
			if group.Copies <= 0 {
				continue
			}
			n := min(count, group.Copies)
			if len(eligible) >= 3 {
				n = min(n, 20-copies[i])
			}
			if n <= 0 {
				continue
			}
			copies[i] += n
			count -= n
			progressed = true
		}
		if !progressed {
			return nil, fmt.Errorf("%w: strategy output copies cannot satisfy target count", ErrComposeTaskInvalid)
		}
	}
	out := make([]model.ComposeOutputSetting, 0, len(eligible))
	reserved := make(map[string]bool, len(eligible))
	for _, group := range eligible {
		reserved[group.Key] = true
	}
	for i, group := range eligible {
		group.Platforms = []string{platform}
		remaining := copies[i]
		for chunk := 1; remaining > 0; chunk++ {
			if chunk > 1 {
				key := fmt.Sprintf("replication_%d_%d", i+1, chunk)
				for reserved[key] {
					key += "_"
				}
				group.Key = key
			}
			group.Copies = min(remaining, 20)
			remaining -= group.Copies
			out = append(out, group)
		}
	}
	return out, nil
}

func ReadReplicationComposition(actor identity.PublicUser, batchID int64) (ReplicationComposition, error) {
	return replicationComposition(actor, batchID, nil, "")
}

func RetryReplicationComposition(actor identity.PublicUser, batchID int64, taskIDs []int64, requestKey ...string) (ReplicationComposition, error) {
	if len(taskIDs) == 0 || len(taskIDs) > MaxReplicationCopies || len(requestKey) > 1 {
		return ReplicationComposition{}, ErrComposeTaskInvalid
	}
	var key string
	if len(requestKey) == 1 {
		key = strings.TrimSpace(requestKey[0])
		if len(key) < 8 || len(key) > 64 {
			return ReplicationComposition{}, ErrComposeTaskInvalid
		}
	}
	return replicationComposition(actor, batchID, taskIDs, key)
}

func replicationComposition(actor identity.PublicUser, batchID int64, retryIDs []int64, retryKey string) (ReplicationComposition, error) {
	if actor.ID <= 0 || batchID <= 0 {
		return ReplicationComposition{}, ErrComposeTaskInvalid
	}
	authorize := func(batch model.ComposeTaskBatch) bool {
		return batch.CreatedBy == int64(actor.ID) && batch.OperatorID != nil && *batch.OperatorID == int64(actor.ID) &&
			replicationMaterialScope(actor, identity.TeamID(batch.TeamID), batch.CategoryID)
	}
	items, err := repository.ReplicationComposition(batchID, int64(actor.ID), retryIDs, retryKey, authorize)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ReplicationComposition{}, ErrComposeTaskNotFound
	case errors.Is(err, repository.ErrManualBatchConflict):
		return ReplicationComposition{}, ErrComposeTaskConflict
	case errors.Is(err, repository.ErrReplicationTaskNotRetryable):
		return ReplicationComposition{}, ErrComposeTaskNotRetryable
	case err != nil:
		return ReplicationComposition{}, err
	default:
		return ReplicationComposition{BatchID: batchID, Items: items}, nil
	}
}
