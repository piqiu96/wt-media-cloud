package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/wt-media/wt-media-cloud/internal/config"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
)

type ReplicationPair struct {
	MediaAccountID     uint64
	OutputID           int64
	PlatformAccountUID string
}

type ReplicationBatchInput struct {
	Name               string
	RequestKey         string
	CategoryID         int64
	Platform           string
	OriginalTitle      string
	AIStyle            string
	CoverTemplateID    uint64
	Pairs              []ReplicationPair
	PreparedCandidates []ReplicationPreparedCandidate `json:"-"`
	PrepareOnly        bool                           `json:"-"`
}

type ReplicationPreparedCandidate struct {
	OutputID  int64                `json:"output_id,string"`
	BasisHash string               `json:"basis_hash"`
	Row       model.BatchCandidate `json:"row"`
}

type ReplicationBatchItem struct {
	ReplicationPair
	RowKey            string
	Title             string
	CoverFileID       int64
	PublicationTaskID uint64
	WorkID            uint64
	Status            model.Status
}

type ReplicationBatch struct {
	BatchID            uint64
	Revision           uint64
	ExecutionStatus    string
	Started            bool
	PublishedCount     int64
	UnresolvedCount    int64
	HasException       bool
	TaskCounts         map[model.Status]int64
	Items              []ReplicationBatchItem
	PreparedCandidates []ReplicationPreparedCandidate
}

type ReplicationPreparationError struct {
	Issues             []model.BatchIssue
	Failures           map[int64][]model.BatchIssue
	PreparedCandidates []ReplicationPreparedCandidate
	causes             []error
}

func (e *ReplicationPreparationError) Error() string {
	return "复刻批次存在未备齐的发布候选"
}

func (e *ReplicationPreparationError) Unwrap() error {
	return errors.Join(ErrInvalid, errors.Join(e.causes...))
}

type replicationBatchRepository interface {
	CreateReplicationBatch(context.Context, model.Batch) (model.Batch, error)
	ReplicationBatchFacts(context.Context, uint64) (model.Batch, []model.Task, error)
}

type replicationCoverProvider func(context.Context, identity.PublicUser, ReplicationBatchInput, *model.BatchCandidate) error

type replicationBatchDraft struct {
	Input     BatchInput
	Readiness model.BatchReadiness
	Prepared  []ReplicationPreparedCandidate
}

func (s *Service) replicationRepository() (replicationBatchRepository, error) {
	repo, ok := s.BatchRepo.(replicationBatchRepository)
	if !ok {
		return nil, errors.New("replication batch repository unavailable")
	}
	return repo, nil
}

func (s *Service) PrepareReplicationBatch(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput) (ReplicationBatch, error) {
	return s.prepareReplicationBatch(ctx, a, in, renderReplicationCovers)
}

func (s *Service) prepareReplicationBatch(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, cover replicationCoverProvider) (ReplicationBatch, error) {
	if !canPrepareBatch(a) {
		return ReplicationBatch{}, ErrNotFound
	}
	in.Name = strings.TrimSpace(in.Name)
	in.OriginalTitle = strings.TrimSpace(in.OriginalTitle)
	in.AIStyle = strings.TrimSpace(in.AIStyle)
	if !validBatchName(in.Name) || !validBatchKey(in.RequestKey) || in.CategoryID <= 0 || in.CoverTemplateID == 0 ||
		utf8.RuneCountInString(in.AIStyle) > 500 || utf8.RuneCountInString(in.OriginalTitle) > 1000 ||
		len(in.Pairs) == 0 || len(in.Pairs) > s.batchLimits().MaxCandidates || len(in.PreparedCandidates) > s.batchLimits().MaxCandidates {
		return ReplicationBatch{}, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return ReplicationBatch{}, err
	}
	repo, err := s.replicationRepository()
	if err != nil {
		return ReplicationBatch{}, err
	}
	// 用复刻入参计算指纹，AI 输出或封面文件 ID 不参与重放判断。
	digest := batchCommandHash(struct{ Replication ReplicationBatchInput }{in})
	if !in.PrepareOnly {
		if prior, found, err := s.replayReplicationBatch(ctx, a, in.RequestKey, digest); err != nil || found {
			return prior, err
		}
	}
	draft, err := s.replicationBatchInput(ctx, a, in, cover)
	if in.PrepareOnly {
		return ReplicationBatch{PreparedCandidates: draft.Prepared}, err
	}
	if err == nil {
		b := model.Batch{TeamID: int64(*a.TeamID), OperatorID: int64(a.ID), CreatedBy: int64(a.ID), RequestKey: in.RequestKey,
			RequestHash: digest, Revision: 1, ExecutionStatus: model.BatchNotStarted}
		b.ReplicationAccounts = make(map[string]string, len(in.Pairs))
		for _, pair := range in.Pairs {
			b.ReplicationAccounts[strconv.FormatUint(pair.MediaAccountID, 10)] = pair.PlatformAccountUID
		}
		var created model.Batch
		created, err = repo.CreateReplicationBatch(ctx, withBatchConfig(b, in.Name, draft.Input, draft.Readiness))
		if err == nil {
			return projectReplicationBatch(created, nil), nil
		}
		if errors.Is(err, repository.ErrOccupied) || errors.Is(err, repository.ErrConflict) || errors.Is(err, files.ErrNotFound) {
			err = &ReplicationPreparationError{PreparedCandidates: draft.Prepared, causes: []error{err}}
		}
	}
	// 并行请求可能已在本次生成期间完成软预占。
	if ctx.Err() == nil {
		if prior, found, replayErr := s.replayReplicationBatch(ctx, a, in.RequestKey, digest); replayErr != nil || found {
			return prior, replayErr
		}
	}
	return ReplicationBatch{}, err
}

func (s *Service) replayReplicationBatch(ctx context.Context, a identity.PublicUser, key, digest string) (ReplicationBatch, bool, error) {
	b, err := s.BatchRepo.BatchByRequest(int64(a.ID), key)
	if errors.Is(err, ErrNotFound) {
		return ReplicationBatch{}, false, nil
	}
	if err != nil {
		return ReplicationBatch{}, false, err
	}
	if !ownsBatch(a, b) || !canReadBatch(a, b) {
		return ReplicationBatch{}, false, ErrNotFound
	}
	if b.RequestHash != digest {
		return ReplicationBatch{}, false, &BatchConflictError{BatchID: b.ID, Revision: b.Revision}
	}
	out, err := s.ReadReplicationBatch(ctx, a, b.ID)
	return out, true, err
}

func (s *Service) replicationBatchInput(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, cover replicationCoverProvider) (replicationBatchDraft, error) {
	count := len(in.Pairs)
	input := BatchInput{Platform: in.Platform, Targets: []model.BatchTarget{{CategoryID: in.CategoryID, TargetCount: int64(count)}},
		ExecutionSetting: model.BatchExecutionSetting{ConcurrencyLimit: 1, BetweenGroupPolicy: "pause_on_exception", ExceptionTaskLimit: 1}}
	targets, err := s.batchTargets(a, in.Platform, input.Targets)
	if err != nil {
		return replicationBatchDraft{}, err
	}
	styles, defaultStyle := s.Prompts.Copywriting.ForPlatform(in.Platform)
	styleKey := in.AIStyle
	if styleKey == "" {
		styleKey = defaultStyle
	}
	styleIndex := slices.IndexFunc(styles, func(style config.CopyStyle) bool { return style.Key == styleKey })
	if styleIndex < 0 {
		return replicationBatchDraft{}, ErrInvalid
	}
	rows := make([]model.BatchCandidate, 0, count)
	pairs := make([]model.BatchPair, 0, count)
	accounts := make([]model.BatchAccountLimit, 0, count)
	outputIDs := make([]int64, 0, count)
	for order, pair := range in.Pairs {
		key := strconv.FormatInt(pair.OutputID, 10)
		batchPair := model.BatchPair{CategoryID: in.CategoryID, MediaAccountID: pair.MediaAccountID, CompositeOutputID: pair.OutputID}
		pairs = append(pairs, batchPair)
		accounts = append(accounts, model.BatchAccountLimit{MediaAccountID: pair.MediaAccountID, Limit: 1})
		outputIDs = append(outputIDs, pair.OutputID)
		rows = append(rows, model.BatchCandidate{BatchPair: batchPair, RowKey: key, InputRevision: "1", Order: order})
	}
	allocation := model.BatchAllocation{Accounts: accounts, ManualPairs: pairs}
	inventory, err := s.loadAllocation(ctx, a, in.Platform, targets, allocation, false)
	if err != nil {
		return replicationBatchDraft{}, err
	}
	occupied, err := s.batchOccupied(in.Platform, outputIDs, 0)
	if err != nil {
		return replicationBatchDraft{}, err
	}
	cached := make(map[int64]ReplicationPreparedCandidate, len(in.PreparedCandidates))
	for _, candidate := range in.PreparedCandidates {
		cached[candidate.OutputID] = candidate
	}
	failure := &ReplicationPreparationError{Failures: make(map[int64][]model.BatchIssue)}
	style := styles[styleIndex]
	for i := range rows {
		if err := ctx.Err(); err != nil {
			failure.causes = append(failure.causes, err)
			return replicationBatchDraft{}, failure
		}
		row := &rows[i]
		if err := s.replicationRowResources(a, in.Platform, *row, in.Pairs[i].PlatformAccountUID, inventory, occupied[row.CompositeOutputID]); err != nil {
			failure.record(err)
			continue
		}
		digest := replicationCandidateBasis(a, in, *row, style)
		reused, err := s.restoreReplicationCandidate(ctx, a, in.Platform, row, cached[row.CompositeOutputID], digest)
		if err != nil {
			failure.record(batchRowError(*row, "cover", "cover_unavailable", "无法读取已生成的封面", err))
			continue
		}
		if !reused {
			if err := s.generateReplicationContent(ctx, a, in, style.Guide, row); err != nil {
				failure.record(batchRowError(*row, "content", "generation_failed", "自动生成文案失败", err))
				continue
			}
			if err := cover(ctx, a, in, row); err != nil {
				failure.record(batchRowError(*row, "cover", "cover_generation_failed", "自动生成封面失败", err))
				continue
			}
		}
		failure.PreparedCandidates = append(failure.PreparedCandidates, ReplicationPreparedCandidate{OutputID: row.CompositeOutputID, BasisHash: digest, Row: *row})
	}
	if err := ctx.Err(); err != nil {
		failure.causes = append(failure.causes, err)
		return replicationBatchDraft{}, failure
	}
	if len(failure.Issues) != 0 {
		return replicationBatchDraft{}, failure
	}
	input.Config = model.BatchConfig{BatchAllocation: allocation, Candidates: rows}
	readiness, err := s.checkBatch(ctx, a, input, nil, true)
	if err != nil {
		failure.record(err)
		return replicationBatchDraft{}, failure
	}
	if !readiness.Ready {
		for _, issue := range readiness.Issues {
			failure.addIssue(issue)
		}
		return replicationBatchDraft{}, failure
	}
	return replicationBatchDraft{Input: input, Readiness: readiness, Prepared: failure.PreparedCandidates}, nil
}

func (s *Service) generateReplicationContent(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, guide string, row *model.BatchCandidate) error {
	titleField := "description"
	fields := []string{titleField, "topics", "cover_title"}
	if in.Platform == "bilibili" {
		titleField = "title"
		fields = []string{titleField, "description", "tags", "cover_title"}
	}
	revisions := make(map[string]string, len(fields))
	for _, field := range fields {
		revisions[field] = "1"
	}
	generate, err := s.PreparePublicationGeneration(a, GenerationInput{
		RowKey: row.RowKey, InputRevision: row.InputRevision, Platform: in.Platform, CategoryID: in.CategoryID,
		CompositeOutputID: row.CompositeOutputID, Fields: fields, FieldRevisions: revisions,
		Content: map[string]string{titleField: in.OriginalTitle}, Instruction: guide,
	})
	if err != nil {
		return err
	}
	generated, err := generate(ctx)
	if err != nil {
		return err
	}
	row.FieldRevisions = generated.FieldRevisions
	row.CoverTitle = strings.TrimSpace(generated.Content["cover_title"])
	row.Content = model.Content{Description: generated.Content["description"], Confirmed: true}
	for _, rules := range GetPlatformRules().Platforms {
		if rules.Platform != in.Platform {
			continue
		}
		if in.Platform == "baidu" {
			row.Content.Topics = generated.Content["topics"]
			row.Content.Declaration, _ = rules.Defaults["declaration"].(string)
			return nil
		}
		for _, partition := range rules.PartitionOptions {
			if partition.Name == "游戏" {
				statement, _ := rules.Defaults["statement"].(string)
				visibility, _ := rules.Defaults["visibility"].(string)
				row.Content.Title = generated.Content["title"]
				row.Content.Bilibili = &model.BilibiliContent{PartitionID: partition.ID, PartitionName: partition.Name,
					Tags: strings.Split(generated.Content["tags"], "\n"), Statement: statement, Visibility: visibility}
				return nil
			}
		}
	}
	return fmt.Errorf("%w: missing replication platform defaults", ErrInvalid)
}

func (s *Service) readReplicationBatch(ctx context.Context, a identity.PublicUser, id uint64) (model.Batch, []model.Task, error) {
	repo, err := s.replicationRepository()
	if err != nil {
		return model.Batch{}, nil, err
	}
	b, tasks, err := repo.ReplicationBatchFacts(ctx, id)
	if err != nil {
		return model.Batch{}, nil, err
	}
	if !canReadBatch(a, b) {
		return model.Batch{}, nil, ErrNotFound
	}
	return b, tasks, nil
}

func (s *Service) ReadReplicationBatch(ctx context.Context, a identity.PublicUser, id uint64) (ReplicationBatch, error) {
	b, tasks, err := s.readReplicationBatch(ctx, a, id)
	if err != nil {
		return ReplicationBatch{}, err
	}
	return projectReplicationBatch(b, tasks), nil
}

func projectReplicationBatch(b model.Batch, tasks []model.Task) ReplicationBatch {
	out := ReplicationBatch{BatchID: b.ID, Revision: b.Revision, ExecutionStatus: b.ExecutionStatus, Started: b.StartedAt != nil,
		TaskCounts: make(map[model.Status]int64), Items: make([]ReplicationBatchItem, 0, len(b.Config.Candidates))}
	positions := make(map[string]int, len(b.Config.Candidates))
	for _, row := range b.Config.Candidates {
		positions[row.RowKey] = len(out.Items)
		out.Items = append(out.Items, ReplicationBatchItem{ReplicationPair: ReplicationPair{MediaAccountID: row.MediaAccountID, OutputID: row.CompositeOutputID},
			RowKey: row.RowKey, Title: row.Content.PublicationTitle(b.Platform), CoverFileID: row.Content.CoverFileID})
	}
	for _, task := range tasks {
		out.TaskCounts[task.Status]++
		switch task.Status {
		case model.StatusPending, model.StatusQueued, model.StatusRunning, model.StatusAwaitingHuman, model.StatusUncertain, model.StatusReviewing, model.StatusScheduled:
			out.UnresolvedCount++
		}
		switch task.Status {
		case model.StatusFailed, model.StatusAwaitingHuman, model.StatusUncertain:
			out.HasException = true
		case model.StatusPublished:
			if task.WorkID != nil && *task.WorkID > 0 {
				out.PublishedCount++
			} else {
				out.UnresolvedCount++
				out.HasException = true
			}
		}
		if task.RowKey != nil {
			if pos, ok := positions[*task.RowKey]; ok {
				item := &out.Items[pos]
				item.PublicationTaskID, item.Status = task.ID, task.Status
				if task.WorkID != nil {
					item.WorkID = *task.WorkID
				}
			}
		}
	}
	return out
}

func (s *Service) StartReplicationBatch(ctx context.Context, a identity.PublicUser, id, expectedRevision uint64, key string) (model.BatchStartResult, error) {
	b, _, err := s.readReplicationBatch(ctx, a, id)
	if err != nil {
		return model.BatchStartResult{}, err
	}
	if !ownsBatch(a, b) {
		return model.BatchStartResult{}, ErrNotFound
	}
	if expectedRevision == 0 {
		return model.BatchStartResult{}, ErrInvalid
	}
	in := model.BatchStartInput{RequestKey: key, ExpectedRevision: expectedRevision,
		IncludedRowKeys: make([]string, 0, len(b.Config.Candidates)), ExcludedRowKeys: []string{},
		ExpectedShortfalls: make([]model.ExpectedShortfall, 0, len(b.Targets))}
	for _, row := range b.Config.Candidates {
		in.IncludedRowKeys = append(in.IncludedRowKeys, row.RowKey)
	}
	for _, target := range b.Targets {
		in.ExpectedShortfalls = append(in.ExpectedShortfalls, model.ExpectedShortfall{CategoryID: target.CategoryID})
	}
	// StartBatch 同时执行预览校验和提交时的事务复核。
	return s.StartBatch(ctx, a, id, in)
}

var _ replicationBatchRepository = repository.Store{}

func replicationBatchPairError() error {
	return &BatchInputError{Issue: model.BatchIssue{Field: "candidates", Code: "replication_pairs_locked", Message: "复刻批次沿用复刻任务选定的账号与成片"}, Cause: ErrInvalid}
}
