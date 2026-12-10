package service

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"sync"
	"time"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/infra/logger"
	discovery "github.com/wt-media/wt-media-cloud/internal/modules/contentpool/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	composemodel "github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/work/repository"
)

const replicationStepTimeout = 4 * time.Minute

type ReplicationPublishPair struct {
	MediaAccountID     uint64
	OutputID           int64
	PlatformAccountUID string
}
type ReplicationPublishInput struct {
	Name, RequestKey                 string
	CategoryID                       int64
	Platform, OriginalTitle, AIStyle string
	SourcePublicationID              uint64
	CoverMode                        string
	CoverTemplateID                  uint64
	BackgroundImageAssetID           uint64
	Pairs                            []ReplicationPublishPair
	Prepared                         map[int64]string
	PrepareOnly                      bool
}
type ReplicationPublishItem struct {
	ReplicationPublishPair
	Title                     string
	CoverFileID               int64
	PublicationTaskID, WorkID uint64
	Status                    string
}
type ReplicationPrepared struct {
	Candidate string
	FileIDs   []int64
}

type ReplicationPublication struct {
	BatchID, Revision                       uint64
	Started, Ended, Cancelled, HasException bool
	PublishedCount, UnresolvedCount         int64
	Items                                   []ReplicationPublishItem
	Prepared                                map[int64]ReplicationPrepared
	PreparationFailures                     map[int64]string
}
type ReplicationPublisher interface {
	Prepare(context.Context, identity.PublicUser, ReplicationPublishInput) (ReplicationPublication, error)
	Read(context.Context, identity.PublicUser, uint64) (ReplicationPublication, error)
	Start(context.Context, identity.PublicUser, uint64, uint64, string) error
}

var ErrReplicationContent = errors.New("replication publication content not prepared")
var errReplicationObservationRetry = errors.New("retry replication observation")

var replicationPublisherState struct {
	mu sync.RWMutex
	p  ReplicationPublisher
}

func SetReplicationPublisher(p ReplicationPublisher) {
	replicationPublisherState.mu.Lock()
	replicationPublisherState.p = p
	replicationPublisherState.mu.Unlock()
}

func currentReplicationPublisher() ReplicationPublisher {
	replicationPublisherState.mu.RLock()
	p := replicationPublisherState.p
	replicationPublisherState.mu.RUnlock()
	return p
}

func (s ReplicationService) syncReadyPublication(ctx context.Context, a identity.PublicUser, task model.ReplicationTask) model.ReplicationTask {
	publisher := currentReplicationPublisher()
	if publisher == nil || task.Status != model.ReplicationPublishReady || task.Operation != "" || task.PublicationBatchID == nil {
		return task
	}
	batch, err := publisher.Read(ctx, a, *task.PublicationBatchID)
	if err != nil {
		hlog.CtxWarnf(ctx, "module=work action=sync_replication_publication id=%d batch_id=%d error=%v", task.ID, *task.PublicationBatchID, err)
		return task
	}
	if !batch.Started && !batch.Cancelled && task.PublicationBatchRevision != nil && *task.PublicationBatchRevision == batch.Revision {
		return task
	}
	out := projectReplicationPublication(task, batch)
	if _, terminal := out.TaskFields["status"]; !terminal && batch.Started {
		out.TaskFields["status"] = model.ReplicationPublishing
	}
	if err := s.Repo.SyncUnleased(ctx, task, out, time.Now().UTC()); err != nil && !errors.Is(err, repository.ErrReplicationConflict) {
		hlog.CtxWarnf(ctx, "module=work action=persist_replication_publication id=%d batch_id=%d error=%v", task.ID, *task.PublicationBatchID, err)
		return task
	}
	refreshed, err := s.Repo.Get(a, task.ID)
	if err != nil {
		return task
	}
	return refreshed
}

func CleanupReplicationRequests(ctx context.Context, now time.Time) error {
	return WiredReplication().Repo.CleanupRequests(ctx, now)
}

func RunReplication(ctx context.Context, publisher ReplicationPublisher) error {
	svc := WiredReplication()
	deadline := time.Now().Add(5 * time.Second)
	for range 5 {
		processed, err := svc.runOne(ctx, publisher)
		if err != nil || !processed || ctx.Err() != nil || time.Now().After(deadline) {
			return err
		}
	}
	return nil
}

func (s ReplicationService) run(ctx context.Context, publisher ReplicationPublisher) error {
	_, err := s.runOne(ctx, publisher)
	return err
}

func (s ReplicationService) runOne(ctx context.Context, publisher ReplicationPublisher) (bool, error) {
	task, found, err := s.Repo.Claim(ctx, time.Now().UTC())
	if err != nil || !found {
		return false, err
	}
	stepCtx, cancel := context.WithTimeout(ctx, replicationStepTimeout)
	defer cancel()
	out, err := s.advanceReplication(stepCtx, task, publisher)
	if err != nil {
		logger.Job().Warnf("work_replication id=%d phase=%s operation=%s failure_type=%T error=%q", task.ID, task.Status, task.Operation, err, replicationText(err.Error(), 300))
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		if errors.Is(err, errReplicationObservationRetry) {
			out = repository.ReplicationUpdate{}
		} else {
			out = replicationFailure(task)
		}
	}
	err = s.Repo.Complete(ctx, task, out, time.Now().UTC())
	if errors.Is(err, repository.ErrReplicationConflict) {
		return true, nil
	}
	return true, err
}

func replicationFailure(task model.ReplicationTask) repository.ReplicationUpdate {
	out := map[string]any{"has_exception": true, "operation": "", "operation_item_id": nil}
	switch task.Status {
	case model.ReplicationMaterialPreparing:
		out["status"], out["error_message"] = model.ReplicationMaterialFailed, "素材准备失败，请重试或上传素材"
	case model.ReplicationComposing:
		out["status"], out["error_message"] = model.ReplicationComposePartial, "合成或发布内容准备失败，请核对明细后重试"
		if task.Operation == "start_compose" && task.ComposeBatchID == nil {
			out["status"] = model.ReplicationMaterialFailed
		}
	case model.ReplicationPublishReady:
		out["error_message"] = "发布批次未启动，请检查批次后重试"
	case model.ReplicationPublishing:
		out["error_message"] = "暂时无法读取关联发布批次"
	}
	return repository.ReplicationUpdate{TaskFields: out}
}

func (s ReplicationService) advanceReplication(ctx context.Context, task model.ReplicationTask, publisher ReplicationPublisher) (repository.ReplicationUpdate, error) {
	var out repository.ReplicationUpdate
	a, found, err := identity.ResolveUser(identity.UserID(task.OperatorID))
	if err != nil {
		return out, errors.Join(errReplicationObservationRetry, err)
	}
	if !found || !repository.CanMutateReplication(a) || int64(*a.TeamID) != task.TeamID || !a.CanAccess(a.ID, a.TeamID, identity.CategoryID(task.CategoryID)) {
		return out, errors.Join(errReplicationObservationRetry, ErrNotFound)
	}
	switch task.Status {
	case model.ReplicationMaterialPreparing:
		return s.prepareReplicationMaterial(ctx, a, task)
	case model.ReplicationComposing:
		return s.advanceReplicationComposition(ctx, a, task, publisher)
	case model.ReplicationPublishReady:
		if task.PublicationBatchID == nil {
			return out, ErrReplicationConflict
		}
		if task.Operation == "" {
			batch, err := publisher.Read(ctx, a, *task.PublicationBatchID)
			if err != nil {
				return out, err
			}
			if !batch.Started && !batch.Cancelled && task.PublicationBatchRevision != nil && *task.PublicationBatchRevision == batch.Revision {
				return out, nil
			}
			out = projectReplicationPublication(task, batch)
			if _, terminal := out.TaskFields["status"]; !terminal && batch.Started {
				out.TaskFields["status"] = model.ReplicationPublishing
			}
			return out, nil
		}
		if task.Operation != "publish" || task.PublicationBatchRevision == nil {
			return out, ErrReplicationConflict
		}
		key := replicationStageKey(task, "publish/"+strconv.FormatUint(task.Revision, 10))
		if err := publisher.Start(ctx, a, *task.PublicationBatchID, *task.PublicationBatchRevision, key); err != nil {
			batch, readErr := publisher.Read(ctx, a, *task.PublicationBatchID)
			if readErr != nil || !batch.Started {
				return out, err
			}
		}
		return repository.ReplicationUpdate{TaskFields: map[string]any{"status": model.ReplicationPublishing, "operation": "", "error_message": ""}}, nil
	case model.ReplicationPublishing:
		if task.PublicationBatchID == nil {
			return out, ErrReplicationConflict
		}
		batch, err := publisher.Read(ctx, a, *task.PublicationBatchID)
		if err != nil {
			return out, err
		}
		return projectReplicationPublication(task, batch), nil
	}
	return out, nil
}

func (s ReplicationService) prepareReplicationMaterial(ctx context.Context, a identity.PublicUser, task model.ReplicationTask) (repository.ReplicationUpdate, error) {
	var material production.ReplicationMaterial
	var err error
	team, category := identity.TeamID(task.TeamID), identity.CategoryID(task.CategoryID)
	refetch := task.Operation == "material" || task.Operation == "material_retry"
	switch {
	case task.UploadedFileID != nil && task.MaterialID == nil:
		material, err = production.BindReplicationUploadMaterial(ctx, a, team, category, *task.UploadedFileID)
	case task.MaterialID != nil:
		material, err = production.ResolveReplicationMaterial(ctx, a, team, category, *task.MaterialID, refetch)
	case task.Mode == "external":
		var id int64
		id, err = discovery.ImportReplicationMaterial(ctx, a, team, category, task.SourceURL)
		if err == nil {
			material, err = production.ResolveReplicationMaterial(ctx, a, team, category, id, true)
		}
	case task.SourceWorkID != nil:
		var source model.Work
		source, err = ReadInteractionWork(s.Repo.DB.WithContext(ctx), a, *task.SourceWorkID, false)
		if err == nil {
			material, err = production.ResolveReplicationSourceMaterial(ctx, a, team, category, source.CompositeOutputID, refetch)
		}
	default:
		err = ErrInvalid
	}
	if err != nil {
		return repository.ReplicationUpdate{}, err
	}
	fields := map[string]any{"operation": "", "operation_item_id": nil}
	if material.MaterialID > 0 {
		fields["material_id"] = material.MaterialID
	}
	if task.ReferenceTitle == "" && material.Title != "" {
		fields["reference_title"] = replicationText(material.Title, 1000)
	}
	switch material.Status {
	case production.ReplicationMaterialPreparing:
		if task.MaterialID != nil && task.Operation == "" {
			return repository.ReplicationUpdate{}, nil
		}
	case production.ReplicationMaterialReady:
		fields["status"], fields["operation"] = model.ReplicationComposing, "start_compose"
	default:
		fields["status"], fields["has_exception"], fields["error_message"] = model.ReplicationMaterialFailed, true, "素材不可用，请重试或上传素材"
	}
	return repository.ReplicationUpdate{TaskFields: fields}, nil
}

func (s ReplicationService) advanceReplicationComposition(ctx context.Context, a identity.PublicUser, task model.ReplicationTask, publisher ReplicationPublisher) (repository.ReplicationUpdate, error) {
	var out repository.ReplicationUpdate
	switch task.Operation {
	case "prepare_publish":
		return s.prepareReplicationPublication(ctx, a, task, publisher)
	case "start_compose":
		if task.MaterialID == nil {
			return out, ErrReplicationConflict
		}
		composition, err := production.StartReplicationComposition(a, task.ComposeStrategyID, *task.MaterialID, task.Platform, int(task.TargetCount), replicationStageKey(task, "compose"), task.Name)
		if err != nil {
			return out, classifyReplicationCompositionWrite(err)
		}
		out, err = projectReplicationComposition(task, composition, true)
		if err != nil {
			return out, errors.Join(errReplicationObservationRetry, err)
		}
		out.TaskFields["compose_batch_id"] = composition.BatchID
		return out, nil
	case "retry_compose":
		if task.ComposeBatchID == nil || task.OperationItemID == nil {
			return out, ErrReplicationConflict
		}
		for _, item := range task.Items {
			if item.ID != *task.OperationItemID {
				continue
			}
			if item.Status == "prepare_failed" || item.Status == "composed" {
				return s.prepareReplicationPublication(ctx, a, task, publisher)
			}
			if item.ComposeTaskID == nil {
				return out, ErrReplicationConflict
			}
			composition, err := production.RetryReplicationComposition(a, *task.ComposeBatchID, []int64{*item.ComposeTaskID}, replicationStageKey(task, "retry/"+strconv.FormatUint(task.Revision, 10)))
			if err != nil {
				return out, classifyReplicationCompositionWrite(err)
			}
			out, err = projectReplicationComposition(task, composition, false)
			if err != nil {
				return out, errors.Join(errReplicationObservationRetry, err)
			}
			return out, nil
		}
		return out, ErrReplicationConflict
	}
	if task.ComposeBatchID == nil {
		return out, ErrReplicationConflict
	}
	composition, err := production.ReadReplicationComposition(a, *task.ComposeBatchID)
	if err != nil {
		return out, errors.Join(errReplicationObservationRetry, err)
	}
	return projectReplicationComposition(task, composition, false)
}

func classifyReplicationCompositionWrite(err error) error {
	if errors.Is(err, production.ErrComposeTaskInvalid) || errors.Is(err, production.ErrComposeTaskNotFound) ||
		errors.Is(err, production.ErrComposeTaskConflict) || errors.Is(err, production.ErrComposeTaskNotRetryable) {
		return err
	}
	return errors.Join(errReplicationObservationRetry, err)
}

func projectReplicationComposition(task model.ReplicationTask, composition production.ReplicationComposition, initial bool) (repository.ReplicationUpdate, error) {
	var out repository.ReplicationUpdate
	if len(task.Items) != len(composition.Items) {
		return out, ErrReplicationConflict
	}
	items := append([]model.ReplicationItem(nil), task.Items...)
	byID := make(map[int64]production.ReplicationComposeItem, len(composition.Items))
	for _, fact := range composition.Items {
		byID[fact.TaskID] = fact
	}
	var completed, pending, preparationFailed uint
	for i := range items {
		item := &items[i]
		fact := composition.Items[i]
		if !initial {
			if item.ComposeTaskID == nil {
				return out, ErrReplicationConflict
			}
			var exists bool
			fact, exists = byID[*item.ComposeTaskID]
			if !exists {
				return out, ErrReplicationConflict
			}
		}
		sameOutput := fact.OutputID != nil && item.CompositeOutputID != nil && *fact.OutputID == *item.CompositeOutputID
		if !sameOutput {
			item.PreparedCandidate = nil
		}
		previousStatus, previousError := item.Status, item.ErrorMessage
		item.ComposeTaskID, item.CompositeOutputID = &fact.TaskID, fact.OutputID
		item.ErrorMessage = ""
		switch fact.Status {
		case composemodel.ComposeTaskSuccess:
			if fact.OutputID == nil || *fact.OutputID <= 0 {
				return out, ErrReplicationConflict
			}
			item.Status = "composed"
			if sameOutput && previousStatus == "prepare_failed" {
				item.Status, item.ErrorMessage = previousStatus, previousError
				preparationFailed++
			}
			completed++
		case composemodel.ComposeTaskFailed, composemodel.ComposeTaskCancelled:
			item.Status, item.ErrorMessage = "compose_failed", replicationText(fact.ErrorMessage, 500)
		default:
			item.Status = "composing"
			pending++
		}
	}
	fields := map[string]any{"operation": "", "operation_item_id": nil, "composed_count": completed, "has_exception": completed+pending < task.TargetCount}
	if pending == 0 {
		if (preparationFailed == 0 && completed == task.TargetCount) || task.Degraded && completed > preparationFailed {
			fields["operation"] = "prepare_publish"
		} else {
			fields["status"] = model.ReplicationComposePartial
		}
	}
	if task.Operation == "" && completed == task.ComposedCount && fields["has_exception"] == task.HasException && pending > 0 && reflect.DeepEqual(items, task.Items) {
		return out, nil
	}
	return repository.ReplicationUpdate{TaskFields: fields, Items: items}, nil
}

func (s ReplicationService) prepareReplicationPublication(ctx context.Context, a identity.PublicUser, task model.ReplicationTask, publisher ReplicationPublisher) (repository.ReplicationUpdate, error) {
	var sourcePublicationID uint64
	if task.Mode == "internal" && task.SourceWorkID != nil && s.Repo.DB != nil {
		if source, err := ReadInteractionWork(s.Repo.DB.WithContext(ctx), a, *task.SourceWorkID, false); err == nil {
			sourcePublicationID = source.PublicationID
		}
	}
	return prepareReplicationPublicationWithSource(ctx, a, task, sourcePublicationID, publisher)
}

func prepareReplicationPublication(ctx context.Context, a identity.PublicUser, task model.ReplicationTask, publisher ReplicationPublisher) (repository.ReplicationUpdate, error) {
	return prepareReplicationPublicationWithSource(ctx, a, task, 0, publisher)
}

func prepareReplicationPublicationWithSource(ctx context.Context, a identity.PublicUser, task model.ReplicationTask, sourcePublicationID uint64, publisher ReplicationPublisher) (repository.ReplicationUpdate, error) {
	pairs := make([]ReplicationPublishPair, 0, len(task.Items))
	prepared := make(map[int64]string)
	for _, item := range task.Items {
		selected := task.OperationItemID != nil && *task.OperationItemID == item.ID
		if item.CompositeOutputID == nil || (item.Status != "composed" && (item.Status != "prepare_failed" || !selected && (task.Degraded || task.OperationItemID != nil))) {
			continue
		}
		outputID := *item.CompositeOutputID
		pairs = append(pairs, ReplicationPublishPair{MediaAccountID: item.MediaAccountID, OutputID: outputID, PlatformAccountUID: item.PlatformAccountUID})
		if item.PreparedCandidate != nil {
			prepared[outputID] = *item.PreparedCandidate
		}
	}
	prepareOnly := !task.Degraded && task.OperationItemID != nil && len(pairs) < int(task.TargetCount)
	if len(pairs) == 0 || !task.Degraded && !prepareOnly && len(pairs) != int(task.TargetCount) {
		return repository.ReplicationUpdate{}, ErrReplicationConflict
	}
	pairDigest, err := repository.ReplicationDigest(pairs)
	if err != nil {
		return repository.ReplicationUpdate{}, err
	}
	batch, err := publisher.Prepare(ctx, a, ReplicationPublishInput{Name: task.Name, RequestKey: replicationStageKey(task, "prepare_publish/"+pairDigest), CategoryID: task.CategoryID,
		Platform: task.Platform, OriginalTitle: replicationText(task.ReferenceTitle, 1000), AIStyle: task.ContentPreset.CopywritingStyleID,
		SourcePublicationID: sourcePublicationID, CoverMode: task.ContentPreset.EffectiveCoverMode(),
		CoverTemplateID: task.ContentPreset.CoverTemplateID, BackgroundImageAssetID: task.ContentPreset.BackgroundImageAssetID,
		Pairs: pairs, Prepared: prepared, PrepareOnly: prepareOnly})
	if err != nil || prepareOnly {
		if err != nil && !errors.Is(err, ErrReplicationContent) {
			return repository.ReplicationUpdate{}, errors.Join(errReplicationObservationRetry, err)
		}
		out := replicationFailure(task)
		if err == nil {
			out.TaskFields["error_message"] = ""
		}
		for _, item := range task.Items {
			if item.CompositeOutputID == nil {
				continue
			}
			id := *item.CompositeOutputID
			if reason, failed := batch.PreparationFailures[id]; failed {
				item.Status, item.ErrorMessage, item.PreparedCandidate = "prepare_failed", replicationText(reason, 500), nil
			} else if candidate, ready := batch.Prepared[id]; ready {
				item.Status, item.ErrorMessage = "composed", ""
				item.PreparedCandidate, item.CandidateFileIDs = &candidate.Candidate, candidate.FileIDs
			} else {
				continue
			}
			out.Items = append(out.Items, item)
		}
		return out, nil
	}
	out := projectReplicationPublication(task, batch)
	out.TaskFields["publication_batch_id"], out.TaskFields["status"], out.TaskFields["operation"], out.TaskFields["operation_item_id"] = batch.BatchID, model.ReplicationPublishReady, "", nil
	for i := range out.Items {
		item := &out.Items[i]
		item.PreparedCandidate = nil
		if task.Degraded && (item.Status == "compose_failed" || item.Status == "prepare_failed") {
			item.Status = "dropped"
		}
	}
	return out, nil
}

func projectReplicationPublication(task model.ReplicationTask, batch ReplicationPublication) repository.ReplicationUpdate {
	byAccount := make(map[uint64]ReplicationPublishItem, len(batch.Items))
	for _, item := range batch.Items {
		byAccount[item.MediaAccountID] = item
	}
	items := append([]model.ReplicationItem(nil), task.Items...)
	for i := range items {
		item := &items[i]
		fact, ok := byAccount[item.MediaAccountID]
		if !ok || item.CompositeOutputID == nil || *item.CompositeOutputID != fact.OutputID {
			continue
		}
		item.Title = fact.Title
		item.CoverFileID = nil
		if fact.CoverFileID > 0 {
			item.CoverFileID = &fact.CoverFileID
		}
		item.VideoURL = fmt.Sprintf("/api/v1/compose-outputs/%d/video-url", fact.OutputID)
		item.Status, item.ErrorMessage = "publish_ready", ""
		if batch.Started && fact.PublicationTaskID == 0 {
			item.Status = "dropped"
		}
		if fact.PublicationTaskID != 0 {
			item.PublicationTaskID = &fact.PublicationTaskID
			item.Status = fact.Status
			if fact.Status == "published" && fact.WorkID == 0 {
				item.Status, item.ErrorMessage = "uncertain", "公开记录待核实"
			}
			if fact.Status == "failed" {
				item.ErrorMessage = "发布失败，请查看关联任务"
			}
		}
		if fact.WorkID != 0 {
			item.WorkID = &fact.WorkID
		}
	}
	fields := map[string]any{"has_exception": batch.HasException, "published_count": batch.PublishedCount, "error_message": ""}
	revisionChanged := batch.Revision != 0 && (task.PublicationBatchRevision == nil || *task.PublicationBatchRevision != batch.Revision)
	if revisionChanged {
		fields["publication_batch_revision"] = batch.Revision
	}
	if batch.Cancelled {
		fields["status"] = model.ReplicationCancelled
	} else if batch.Ended && batch.UnresolvedCount == 0 {
		fields["status"] = model.ReplicationTerminalStatus(task.TargetCount, uint(batch.PublishedCount))
	}
	if !revisionChanged && !batch.Ended && !batch.Cancelled && task.Status == model.ReplicationPublishing && int64(task.PublishedCount) == batch.PublishedCount && task.HasException == batch.HasException && task.ErrorMessage == "" && reflect.DeepEqual(items, task.Items) {
		return repository.ReplicationUpdate{}
	}
	return repository.ReplicationUpdate{TaskFields: fields, Items: items}
}

func replicationText(s string, maxRunes int) string {
	chars := []rune(s)
	return string(chars[:min(len(chars), maxRunes)])
}
