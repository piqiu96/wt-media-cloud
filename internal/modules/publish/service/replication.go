package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/config"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

type ReplicationPair struct {
	MediaAccountID     uint64
	OutputID           int64
	PlatformAccountUID string
}

type ReplicationBatchInput struct {
	Name                   string
	RequestKey             string
	CategoryID             int64
	Platform               string
	OriginalTitle          string
	AIStyle                string
	SourcePublicationID    uint64
	CoverMode              string
	CoverTemplateID        uint64
	BackgroundImageAssetID uint64
	Pairs                  []ReplicationPair
	PreparedCandidates     []ReplicationPreparedCandidate `json:"-"`
	PrepareOnly            bool                           `json:"-"`
}

func (in ReplicationBatchInput) effectiveCoverMode() string {
	switch in.CoverMode {
	case "direct":
		return "direct"
	case "template":
		return "template"
	default:
		if in.CoverTemplateID > 0 {
			return "template"
		}
		return "direct"
	}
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
	if in.CoverMode != "" && in.CoverMode != "direct" && in.CoverMode != "template" {
		return ReplicationBatch{}, ErrInvalid
	}
	coverMode := in.effectiveCoverMode()
	if !validBatchName(in.Name) || !validBatchKey(in.RequestKey) || in.CategoryID <= 0 ||
		(coverMode == "template" && in.CoverTemplateID == 0) ||
		(coverMode == "direct" && (in.CoverTemplateID != 0 || in.BackgroundImageAssetID != 0)) ||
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
	inherited := s.loadReplicationSourceDefaults(in)
	coverMode := in.effectiveCoverMode()
	needGen := make([]int, 0, len(rows))
	eligibleIdx := make([]bool, len(rows))
	digests := make([]string, len(rows))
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
		digests[i] = digest
		reused, err := s.restoreReplicationCandidate(ctx, a, in.Platform, row, cached[row.CompositeOutputID], digest)
		if err != nil {
			failure.record(batchRowError(*row, "cover", "cover_unavailable", "无法读取已生成的封面", err))
			continue
		}
		eligibleIdx[i] = true
		if reused {
			failure.PreparedCandidates = append(failure.PreparedCandidates, ReplicationPreparedCandidate{OutputID: row.CompositeOutputID, BasisHash: digest, Row: *row})
		} else {
			needGen = append(needGen, i)
		}
	}
	batchDone := make(map[int]bool, len(needGen))
	if len(needGen) > 1 && ctx.Err() == nil {
		batchDone = s.generateReplicationContentsBatch(ctx, a, in, style.Guide, coverMode, inherited, rows, needGen)
	}
	usedTitles := make([]string, 0, len(rows))
	for i := range rows {
		if eligibleIdx[i] && (batchDone[i] || !slices.Contains(needGen, i)) {
			if t := strings.TrimSpace(rows[i].Content.PublicationTitle(in.Platform)); t != "" {
				usedTitles = append(usedTitles, t)
			}
		}
	}
	for _, i := range needGen {
		if err := ctx.Err(); err != nil {
			failure.causes = append(failure.causes, err)
			return replicationBatchDraft{}, failure
		}
		row := &rows[i]
		if !batchDone[i] {
			if err := s.generateReplicationContent(ctx, a, in, style.Guide, coverMode, inherited, usedTitles, row); err != nil {
				failure.record(batchRowError(*row, "content", "generation_failed", "自动生成文案失败", err))
				continue
			}
			if t := strings.TrimSpace(row.Content.PublicationTitle(in.Platform)); t != "" {
				usedTitles = append(usedTitles, t)
			}
		}
		if err := cover(ctx, a, in, row); err != nil {
			failure.record(batchRowError(*row, "cover", "cover_generation_failed", "自动生成封面失败", err))
			continue
		}
		failure.PreparedCandidates = append(failure.PreparedCandidates, ReplicationPreparedCandidate{OutputID: row.CompositeOutputID, BasisHash: digests[i], Row: *row})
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

type replicationSourceDefaults struct {
	HasTopics   bool
	Topics      string
	Declaration string
	HasTags     bool
	Tags        []string
	PartitionID int64
	Partition   string
	Statement   string
	Visibility  string
}

func (s *Service) loadReplicationSourceDefaults(in ReplicationBatchInput) replicationSourceDefaults {
	if in.SourcePublicationID == 0 || s.Repo == nil {
		return replicationSourceDefaults{}
	}
	task, err := s.Repo.Get(in.SourcePublicationID)
	if err != nil || task.Platform != in.Platform {
		return replicationSourceDefaults{}
	}
	var out replicationSourceDefaults
	switch in.Platform {
	case platform.Baidu:
		out.HasTopics = true
		out.Topics = strings.TrimSpace(task.Content.Topics)
		out.Declaration = strings.TrimSpace(task.Content.Declaration)
		return out
	case platform.Bilibili:
		if task.Content.Bilibili != nil {
			if len(task.Content.Bilibili.Tags) > 0 && validGeneratedTags(strings.Join(task.Content.Bilibili.Tags, "\n")) {
				out.HasTags = true
				out.Tags = append([]string(nil), task.Content.Bilibili.Tags...)
			}
			out.PartitionID = task.Content.Bilibili.PartitionID
			out.Partition = task.Content.Bilibili.PartitionName
			out.Statement = task.Content.Bilibili.Statement
			out.Visibility = task.Content.Bilibili.Visibility
		}
	}
	return out
}

func replicationGenerationFields(p, coverMode string, inherited replicationSourceDefaults) (string, []string, bool) {
	switch p {
	case platform.Bilibili:
		fields := []string{"title", "description"}
		if !inherited.HasTags {
			fields = append(fields, "tags")
		}
		if coverMode == "template" {
			fields = append(fields, "cover_title")
		}
		return "title", fields, true
	case platform.Baidu:
		fields := []string{"description"}
		if !inherited.HasTopics {
			fields = append(fields, "topics")
		}
		if coverMode == "template" {
			fields = append(fields, "cover_title")
		}
		return "description", fields, true
	default:
		return "", nil, false
	}
}

const (
	defaultBilibiliPartitionName  = "游戏"
	defaultReplicationBatchPrompt = "你是视频矩阵运营文案助手。请一次性为同一来源视频的多个不同发布账号生成互不重复、切入角度和措辞明显不同的发布文案。不得虚构视频情节或数据，不得照抄原标题，各条标题之间不得重复或仅做近义词微调。"
)

func applyReplicationGeneratedContent(p, coverMode string, inherited replicationSourceDefaults, generated map[string]string, revisions map[string]string, row *model.BatchCandidate) error {
	row.FieldRevisions = revisions
	if coverMode == "template" {
		row.CoverTitle = strings.TrimSpace(generated["cover_title"])
	} else {
		row.CoverTitle = ""
	}
	row.Content = model.Content{Description: generated["description"], Confirmed: true}
	rules, ok := platformRule(p)
	if !ok {
		return fmt.Errorf("%w: missing replication platform defaults", ErrInvalid)
	}
	switch p {
	case platform.Baidu:
		if inherited.HasTopics {
			row.Content.Topics = inherited.Topics
		} else {
			row.Content.Topics = generated["topics"]
		}
		if publicationTextLength(row.Content.Description, row.Content.Topics) > rules.DescriptionMaxLength {
			return fmt.Errorf("百度标题与话题合计超过%d字", rules.DescriptionMaxLength)
		}
		if inherited.Declaration != "" && slices.Contains(rules.StatementOptions, inherited.Declaration) {
			row.Content.Declaration = inherited.Declaration
		} else {
			row.Content.Declaration, _ = rules.Defaults["declaration"].(string)
		}
		return nil
	case platform.Bilibili:
		tags := inherited.Tags
		if !inherited.HasTags {
			tags = strings.Split(generated["tags"], "\n")
		}
		partitionID, partitionName := inherited.PartitionID, inherited.Partition
		if partitionID <= 0 || partitionName == "" {
			for _, partition := range rules.PartitionOptions {
				if partition.Name == defaultBilibiliPartitionName {
					partitionID, partitionName = partition.ID, partition.Name
					break
				}
			}
		}
		if partitionID > 0 && partitionName != "" {
			statement, _ := rules.Defaults["statement"].(string)
			visibility, _ := rules.Defaults["visibility"].(string)
			if inherited.Statement != "" && slices.Contains(rules.StatementOptions, inherited.Statement) {
				statement = inherited.Statement
			}
			if inherited.Visibility != "" && slices.Contains(rules.VisibilityOptions, inherited.Visibility) {
				visibility = inherited.Visibility
			}
			row.Content.Title = generated["title"]
			row.Content.Bilibili = &model.BilibiliContent{PartitionID: partitionID, PartitionName: partitionName,
				Tags: tags, Statement: statement, Visibility: visibility}
			return nil
		}
	}
	return fmt.Errorf("%w: missing replication platform defaults", ErrInvalid)
}

func (s *Service) generateReplicationContentsBatch(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, guide, coverMode string, inherited replicationSourceDefaults, rows []model.BatchCandidate, indices []int) map[int]bool {
	done := make(map[int]bool, len(indices))
	if s.GenerateJSON == nil || len(indices) < 2 {
		return done
	}
	titleField, fields, ok := replicationGenerationFields(in.Platform, coverMode, inherited)
	if !ok {
		return done
	}
	rule, ruleOK := platformRule(in.Platform)
	limits := generationLimits(in.Platform)
	if !ruleOK || limits == nil {
		return done
	}
	var categoryName string
	if s.BatchCategory != nil {
		if category, found, err := s.BatchCategory(identity.CategoryID(in.CategoryID)); err == nil && found {
			categoryName = category.Name
		}
	}
	rowKeys := make([]string, 0, len(indices))
	for _, idx := range indices {
		rowKeys = append(rowKeys, rows[idx].RowKey)
	}
	itemExample := generationOutputExample(in.Platform, fields)
	itemExample["row_key"] = rowKeys[0]
	current := map[string]string{titleField: in.OriginalTitle}
	if in.Platform == platform.Baidu && inherited.HasTopics && inherited.Topics != "" {
		current["topics"] = inherited.Topics
	}
	basis, _ := json.Marshal(map[string]any{
		"platform": in.Platform, "category_name": categoryName, "original_title": in.OriginalTitle,
		"current_content": current, "count": len(indices), "row_keys": rowKeys,
		"selected_fields": fields, "instruction": guide,
		"output_example": map[string]any{"items": []map[string]string{itemExample}},
	})
	basePrompt := strings.TrimSpace(s.Prompts.Copywriting.ReplicationBatchPrompt)
	if basePrompt == "" {
		basePrompt = defaultReplicationBatchPrompt
	}
	system := fmt.Sprintf("%s 本次需生成 %d 套文案，只返回一个 JSON 对象，格式为 {\"items\": [...]}，数组长度必须恰好为 %d，且每项必须包含 row_key 以及 selected_fields 中的全部字符串字段。各套文案须突出更新变化、白嫖/领奖福利或核心玩法，激发评论互动，且不同账号的切入角度与互动句式必须明显区分，禁止具体日期和公告官话。", basePrompt, len(indices), len(indices))
	switch in.Platform {
	case platform.Baidu:
		system += fmt.Sprintf("description为百度正文标题，推荐12-18字且开头固定「<类目简称>：」格式，与话题合计（含分隔空格）不得超过%d字；如已有固定话题请控制description长度确保总字数不超限；如生成topics须给1-2个百度真实常见高频#话题。", rule.DescriptionMaxLength)
	case platform.Bilibili:
		system += fmt.Sprintf("title为B站玩家口吻标题，推荐12-20字（硬上限%d字，不含换行）且靠前带类目简称；description默认返回空字符串；如包含tags须为5-8个换行分隔的高搜索价值独立标签（硬上限%d个，不写日期废标签）。", rule.TitleMaxLength, rule.TagsMaxCount)
	default:
		return done
	}
	if coverMode == "template" {
		system += "cover_title为醒目封面大字，固定带类目简称且不超过14字（推荐8-14字），提炼最抓眼的中心要点与点击钩子，各条互不重复且不写成无动力的4-6字碎词。"
	}
	if s.Prompts.Copywriting.Prompt != "" {
		system = s.Prompts.Copywriting.Prompt + "\n" + system
	}
	raw, err := s.GenerateJSON(ctx, system, string(basis))
	if err != nil {
		hlog.CtxWarnf(ctx, "module=publish action=replication_batch_copywriting_fallback platform=%s count=%d reason=generate_error error=%v", in.Platform, len(indices), err)
		return done
	}
	var payload struct {
		Items []map[string]string `json:"items"`
	}
	if json.Unmarshal([]byte(raw), &payload) != nil || len(payload.Items) == 0 {
		hlog.CtxWarnf(ctx, "module=publish action=replication_batch_copywriting_fallback platform=%s count=%d reason=invalid_json", in.Platform, len(indices))
		return done
	}
	byKey := make(map[string]map[string]string, len(payload.Items))
	for _, item := range payload.Items {
		if k := strings.TrimSpace(item["row_key"]); k != "" {
			byKey[k] = item
		}
	}
	revisions := make(map[string]string, len(fields))
	for _, field := range fields {
		revisions[field] = "1"
	}
	seenTitles := make(map[string]bool, len(indices))
	for pos, idx := range indices {
		row := &rows[idx]
		item := byKey[row.RowKey]
		if item == nil && pos < len(payload.Items) {
			item = payload.Items[pos]
		}
		if item == nil {
			continue
		}
		valid := true
		generated := make(map[string]string, len(fields))
		for _, field := range fields {
			val, exists := item[field]
			if !exists {
				valid = false
				break
			}
			length := platformTextLength(in.Platform, val)
			if field == "cover_title" {
				length = utf8.RuneCountInString(val)
			}
			if length > limits[field] || field == "title" && strings.ContainsAny(val, "\r\n") ||
				field != "topics" && !(in.Platform == platform.Bilibili && field == "description") && strings.TrimSpace(val) == "" {
				valid = false
				break
			}
			if field == "tags" && !validGeneratedTags(val) {
				valid = false
				break
			}
			generated[field] = val
		}
		if !valid {
			continue
		}
		normTitle := strings.TrimSpace(generated[titleField])
		if seenTitles[normTitle] {
			continue
		}
		if err := applyReplicationGeneratedContent(in.Platform, coverMode, inherited, generated, revisions, row); err != nil {
			continue
		}
		seenTitles[normTitle] = true
		done[idx] = true
	}
	if len(done) < len(indices) {
		hlog.CtxWarnf(ctx, "module=publish action=replication_batch_copywriting_partial platform=%s requested=%d accepted=%d", in.Platform, len(indices), len(done))
	}
	return done
}

func (s *Service) generateReplicationContent(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, guide, coverMode string, inherited replicationSourceDefaults, usedTitles []string, row *model.BatchCandidate) error {
	titleField, fields, ok := replicationGenerationFields(in.Platform, coverMode, inherited)
	if !ok {
		return ErrInvalid
	}
	revisions := make(map[string]string, len(fields))
	for _, field := range fields {
		revisions[field] = "1"
	}
	content := map[string]string{titleField: in.OriginalTitle}
	if in.Platform == platform.Baidu && inherited.HasTopics && inherited.Topics != "" {
		content["topics"] = inherited.Topics
	}
	instruction := guide
	if len(usedTitles) > 0 {
		avoid := strings.Join(usedTitles, "；")
		if utf8.RuneCountInString(instruction)+utf8.RuneCountInString(avoid) < 460 {
			instruction = strings.TrimSpace(instruction + "。请避开已生成的重复标题：" + avoid)
		}
	}
	generate, err := s.PreparePublicationGeneration(a, GenerationInput{
		RowKey: row.RowKey, InputRevision: row.InputRevision, Platform: in.Platform, CategoryID: in.CategoryID,
		CompositeOutputID: row.CompositeOutputID, Fields: fields, FieldRevisions: revisions,
		Content: content, Instruction: instruction,
	})
	if err != nil {
		return err
	}
	generated, err := generate(ctx)
	if err != nil {
		return err
	}
	return applyReplicationGeneratedContent(in.Platform, coverMode, inherited, generated.Content, generated.FieldRevisions, row)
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
		case model.StatusPending, model.StatusQueued, model.StatusRunning, model.StatusUncertain, model.StatusReviewing, model.StatusScheduled:
			out.UnresolvedCount++
		}
		switch task.Status {
		case model.StatusFailed, model.StatusUncertain:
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
