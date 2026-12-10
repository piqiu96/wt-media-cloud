package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/wt-media/wt-media-cloud/internal/config"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	accounts "github.com/wt-media/wt-media-cloud/internal/modules/mediaaccount/service"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

type replicationRepoFixture struct {
	BatchRepository
	batch      model.Batch
	tasks      []model.Task
	factsError error
}

func (r *replicationRepoFixture) BatchByRequest(_ int64, key string) (model.Batch, error) {
	if r.batch.ID == 0 || r.batch.RequestKey != key {
		return model.Batch{}, ErrNotFound
	}
	return r.batch, nil
}

func (r *replicationRepoFixture) CreateReplicationBatch(_ context.Context, b model.Batch) (model.Batch, error) {
	b.ID = 194
	r.batch = b
	return b, nil
}

func (r *replicationRepoFixture) ReplicationBatchFacts(_ context.Context, id uint64) (model.Batch, []model.Task, error) {
	if r.factsError != nil {
		return model.Batch{}, nil, r.factsError
	}
	if id == 0 || id != r.batch.ID {
		return model.Batch{}, nil, ErrNotFound
	}
	return r.batch, r.tasks, nil
}

func replicationServiceFixture(t *testing.T) (*Service, identity.PublicUser, ReplicationBatchInput, *replicationRepoFixture) {
	t.Helper()
	svc, a, initial := fixture()
	r := &replicationRepoFixture{}
	svc.BatchRepo = r
	svc.Repo = batchOccupancyFixture{}
	svc.Prompts.Copywriting = config.CopywritingPrompt{DefaultStyle: "concise",
		Styles: []config.CopyStyle{{Key: "concise", Guide: "自然简洁"}}}
	svc.BatchCategory = func(id identity.CategoryID) (identity.Category, bool, error) {
		return identity.Category{ID: id, Enabled: true}, true, nil
	}
	svc.File = func(_ context.Context, _ identity.PublicUser, id, _ int64) (filemodel.File, error) {
		meta := `{"width":720,"height":405}`
		if id == 2 {
			meta = `{"width":414,"height":552}`
		}
		return filemodel.File{ID: id, Type: "image", SizeBytes: 100, SHA256: strings.Repeat("a", 64), MetadataJSON: []byte(meta)}, nil
	}
	in := ReplicationBatchInput{RequestKey: "replication-test", Name: "复刻任务", CategoryID: initial.CategoryID,
		Platform: initial.Platform, OriginalTitle: "原爆款标题", AIStyle: "concise", CoverTemplateID: 17,
		Pairs: []ReplicationPair{{MediaAccountID: initial.MediaAccountID, OutputID: initial.CompositeOutputID, PlatformAccountUID: "real-uid"}}}
	return svc, a, in, r
}

func TestReplicationPreparationUsesGenerationAndReplaysBeforeProviders(t *testing.T) {
	svc, actor, in, repo := replicationServiceFixture(t)
	generated := 0
	svc.GenerateJSON = func(_ context.Context, _ string, input string) (string, error) {
		generated++
		if !strings.Contains(input, in.OriginalTitle) || !strings.Contains(input, "自然简洁") {
			t.Fatalf("missing generation basis: %s", input)
		}
		return `{"description":"微调标题","topics":"","cover_title":"封面标题"}`, nil
	}
	cover := func(_ context.Context, _ identity.PublicUser, _ ReplicationBatchInput, row *model.BatchCandidate) error {
		if row.CoverTitle != "封面标题" {
			t.Fatalf("cover title %q", row.CoverTitle)
		}
		row.Content.CoverFileID = 1
		row.Content.PortraitCoverFileID = 2
		return nil
	}
	repo.factsError = errors.New("batch facts temporarily unavailable")
	got, err := svc.prepareReplicationBatch(context.Background(), actor, in, cover)
	if err != nil || got.BatchID != 194 || got.ExecutionStatus != model.BatchNotStarted || !repo.batch.Readiness.Ready || len(got.Items) != 1 || got.Items[0].Title != "微调标题" || !repo.batch.Config.Candidates[0].Content.Confirmed {
		t.Fatalf("prepare = %+v, stored = %+v, error = %v", got, repo.batch, err)
	}
	repo.factsError = nil
	svc.GenerateJSON = nil
	got, err = svc.prepareReplicationBatch(context.Background(), actor, in, nil)
	if err != nil || got.BatchID != 194 || generated != 1 {
		t.Fatalf("replay = %+v, %v (generation calls %d)", got, err, generated)
	}
	in.AIStyle = "不同风格"
	if _, err := svc.prepareReplicationBatch(context.Background(), actor, in, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("changed request = %v", err)
	}
}

func TestReplicationGenerationFailureLeavesBatchUncreated(t *testing.T) {
	svc, actor, in, repo := replicationServiceFixture(t)
	svc.GenerateJSON = func(context.Context, string, string) (string, error) { return `{}`, nil }
	cover := func(context.Context, identity.PublicUser, ReplicationBatchInput, *model.BatchCandidate) error {
		t.Fatal("cover rendered from invalid output")
		return nil
	}
	_, err := svc.prepareReplicationBatch(context.Background(), actor, in, cover)
	var failure *ReplicationPreparationError
	if repo.batch.ID != 0 || !errors.As(err, &failure) || len(failure.Issues) != 1 || failure.Issues[0].Code != "generation_failed" {
		t.Fatalf("failed preparation = %+v, %v", repo.batch, err)
	}
}

func TestReplicationBilibiliPreparationUsesPlatformDefaults(t *testing.T) {
	svc, actor, in, repo := replicationServiceFixture(t)
	in.Platform = "bilibili"
	account := svc.Account
	svc.Account = func(a identity.PublicUser, id string) (accounts.Account, error) {
		value, err := account(a, id)
		value.Platform = accounts.Platform(in.Platform)
		return value, err
	}
	output := svc.Output
	svc.Output = func(a identity.PublicUser, id int64) (production.ComposeOutputDetail, error) {
		value, err := output(a, id)
		value.Output.Platforms = []string{in.Platform}
		return value, err
	}
	svc.File = func(_ context.Context, _ identity.PublicUser, id, _ int64) (filemodel.File, error) {
		meta := `{"width":400,"height":300,"format":"png"}`
		if id == 2 {
			meta = `{"width":160,"height":90,"format":"png"}`
		}
		return filemodel.File{ID: id, Type: "image", SizeBytes: 100, SHA256: strings.Repeat("a", 64), MetadataJSON: []byte(meta)}, nil
	}
	svc.GenerateJSON = func(context.Context, string, string) (string, error) {
		return `{"title":"精简标题","description":"","tags":"游戏\n实战","cover_title":"精彩实战"}`, nil
	}
	cover := func(_ context.Context, _ identity.PublicUser, _ ReplicationBatchInput, row *model.BatchCandidate) error {
		row.Content.CoverFileID, row.Content.SpaceCoverFileID = 1, 2
		return nil
	}
	got, err := svc.prepareReplicationBatch(context.Background(), actor, in, cover)
	if err != nil || len(got.Items) != 1 || got.Items[0].Title != "精简标题" {
		t.Fatalf("prepare = %+v, %v", got, err)
	}
	content := repo.batch.Config.Candidates[0].Content
	if !repo.batch.Readiness.Ready || content.Bilibili == nil || content.Bilibili.PartitionID != 1008 || content.Bilibili.Visibility != "public" || content.Bilibili.RightsReserved || len(content.Bilibili.Tags) != 2 {
		t.Fatalf("content = %+v, Bilibili = %+v", content, content.Bilibili)
	}
}

func TestReplicationProgressSeparatesPublicWorkAndUnresolvedRows(t *testing.T) {
	svc, actor, _, repo := replicationServiceFixture(t)
	repo.batch = model.Batch{ID: 194, TeamID: 7, OperatorID: 9, Targets: []model.BatchTarget{{CategoryID: 1}}}
	keys := []string{"42", "43", "44", "45", "46"}
	statuses := []model.Status{model.StatusPublished, model.StatusScheduled, model.StatusFailed, model.StatusUncertain, model.StatusPublished}
	workID := uint64(1337)
	for i, key := range keys {
		repo.batch.Config.Candidates = append(repo.batch.Config.Candidates, model.BatchCandidate{RowKey: key})
		repo.tasks = append(repo.tasks, model.Task{ID: uint64(52 + i), RowKey: &keys[i], Status: statuses[i]})
	}
	repo.tasks[0].WorkID = &workID
	out, err := svc.ReadReplicationBatch(context.Background(), actor, 194)
	if err != nil || out.PublishedCount != 1 || out.UnresolvedCount != 3 || !out.HasException || out.TaskCounts[model.StatusPublished] != 2 ||
		out.Items[0].WorkID != workID || out.Items[1].PublicationTaskID != 53 || out.Items[1].Status != model.StatusScheduled {
		t.Fatalf("progress = %+v, %v", out, err)
	}
}

func TestReplicationCoverFitsSecondSlotWithoutCroppingTitle(t *testing.T) {
	doc := render.DefaultDocument(1600, 900)
	fitted := fitReplicationCover(doc, 3, 4, 0)
	if fitted.Width*4 != fitted.Height*3 || fitted.Layers[0].Y <= doc.Layers[0].Y || doc.Layers[0].Y != 576 {
		t.Fatalf("fit = %+v, original = %+v", fitted, doc)
	}
	if _, issues, err := render.Render(context.Background(), fitted, "短标题", nil); err != nil || len(issues) != 0 {
		t.Fatalf("render = %v, %v", issues, err)
	}
}

func TestReplicationCoverFitsBaiduMinimumForSmallTemplate(t *testing.T) {
	doc := render.DefaultDocument(640, 360)
	fitted := fitReplicationCover(doc, 16, 9, 45)
	if fitted.Width != 720 || fitted.Height != 405 || fitted.Layers[0].Y <= doc.Layers[0].Y {
		t.Fatalf("fit = %+v, original = %+v", fitted, doc)
	}
}

func TestReplicationPreparationRetriesOnlyFailedOutput(t *testing.T) {
	svc, actor, in, repo := replicationServiceFixture(t)
	in.Pairs = append(in.Pairs, ReplicationPair{MediaAccountID: 13, OutputID: 43, PlatformAccountUID: "real-uid"})
	readOutput := svc.Output
	svc.Output = func(a identity.PublicUser, id int64) (production.ComposeOutputDetail, error) {
		out, err := readOutput(a, id)
		out.Output.ID = id
		if id == 43 {
			out.Output.MaterialTitle = "第二条素材"
		}
		return out, err
	}
	generated := make(map[string]int)
	failSecond := true
	svc.GenerateJSON = func(_ context.Context, _ string, input string) (string, error) {
		if strings.Contains(input, `"row_keys"`) {
			return "", errors.New("force single-row fallback for partial failure test")
		}
		// The existing prompt includes the material title as the generation basis.
		key := "first"
		if strings.Contains(input, "第二条素材") {
			key = "second"
		}
		generated[key]++
		if key == "second" && failSecond {
			return "", errors.New("fixture model failure")
		}
		return `{"description":"微调标题","topics":"","cover_title":"封面标题"}`, nil
	}
	renders := make(map[int64]int)
	cover := func(_ context.Context, _ identity.PublicUser, _ ReplicationBatchInput, row *model.BatchCandidate) error {
		renders[row.CompositeOutputID]++
		row.Content.CoverFileID, row.Content.PortraitCoverFileID = 1, 2
		return nil
	}
	_, err := svc.prepareReplicationBatch(context.Background(), actor, in, cover)
	var failure *ReplicationPreparationError
	if !errors.As(err, &failure) || len(failure.PreparedCandidates) != 1 || failure.PreparedCandidates[0].OutputID != 42 || len(failure.Failures[43]) != 1 || len(failure.Failures[42]) != 0 || repo.batch.ID != 0 {
		t.Fatalf("partial preparation = %+v, %v", failure, err)
	}
	saved, err := json.Marshal(failure.PreparedCandidates)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(saved, &in.PreparedCandidates); err != nil {
		t.Fatal(err)
	}
	failSecond = false
	out, err := svc.prepareReplicationBatch(context.Background(), actor, in, cover)
	if err != nil || out.BatchID != 194 || len(out.Items) != 2 || generated["first"] != 1 || generated["second"] != 2 || renders[42] != 1 || renders[43] != 1 {
		t.Fatalf("retry = %+v, %v; generated=%v renders=%v", out, err, generated, renders)
	}
	in.PreparedCandidates = nil
	out, err = svc.prepareReplicationBatch(context.Background(), actor, in, nil)
	if err != nil || out.BatchID != 194 {
		t.Fatalf("request replay without cached artifacts = %+v, %v", out, err)
	}
}

type sourcePublicationRepoFixture struct {
	batchOccupancyFixture
	source model.Task
}

func (f sourcePublicationRepoFixture) Get(id uint64) (model.Task, error) {
	if id == f.source.ID {
		return f.source, nil
	}
	return model.Task{}, ErrNotFound
}

func TestReplicationBatchGenerationUsesSingleCallAndInheritsSourceTopics(t *testing.T) {
	svc, actor, in, repo := replicationServiceFixture(t)
	svc.Repo = sourcePublicationRepoFixture{source: model.Task{
		ID: 501, Platform: "baidu",
		Content: model.Content{Topics: "#三角洲行动", Declaration: "无需声明"},
	}}
	in.SourcePublicationID = 501
	in.CoverMode = "direct"
	in.CoverTemplateID = 0
	in.Pairs = append(in.Pairs, ReplicationPair{MediaAccountID: 13, OutputID: 43, PlatformAccountUID: "real-uid"})
	readOutput := svc.Output
	svc.Output = func(a identity.PublicUser, id int64) (production.ComposeOutputDetail, error) {
		out, err := readOutput(a, id)
		out.Output.ID = id
		return out, err
	}
	calls := 0
	svc.GenerateJSON = func(_ context.Context, _ string, input string) (string, error) {
		calls++
		if strings.Contains(input, `"cover_title"`) || strings.Contains(input, `"topics"`) && strings.Contains(input, `"selected_fields":["description","topics"]`) {
			t.Fatalf("direct mode with inherited topics should not request cover_title or topics: %s", input)
		}
		return `{"items":[{"row_key":"42","description":"第一版实战拆解"},{"row_key":"43","description":"第二版兜底高燃思路"}]}`, nil
	}
	cover := func(_ context.Context, _ identity.PublicUser, _ ReplicationBatchInput, row *model.BatchCandidate) error {
		if row.CoverTitle != "" {
			t.Fatalf("expected empty cover_title in direct mode, got %q", row.CoverTitle)
		}
		row.Content.CoverFileID, row.Content.PortraitCoverFileID = 1, 2
		return nil
	}
	got, err := svc.prepareReplicationBatch(context.Background(), actor, in, cover)
	if err != nil || calls != 1 || len(got.Items) != 2 {
		t.Fatalf("batch prepare = %+v, err=%v, calls=%d", got, err, calls)
	}
	if repo.batch.Config.Candidates[0].Content.Description != "第一版实战拆解" ||
		repo.batch.Config.Candidates[1].Content.Description != "第二版兜底高燃思路" ||
		repo.batch.Config.Candidates[0].Content.Topics != "#三角洲行动" {
		t.Fatalf("unexpected candidates = %+v", repo.batch.Config.Candidates)
	}
}

func TestEncodeCenterCroppedCoverJPEGMeetsPlatformSlotSpecs(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1080, 1920))
	for y := 0; y < 1920; y++ {
		for x := 0; x < 1080; x++ {
			src.Set(x, y, color.RGBA{R: 30, G: 80, B: 160, A: 255})
		}
	}
	for _, slotName := range []string{"baidu-landscape", "baidu-portrait", "bilibili-feed", "bilibili-space"} {
		spec, ok := files.PublicationCoverSlot(slotName)
		if !ok {
			t.Fatalf("missing slot %s", slotName)
		}
		encoded, err := encodeCenterCroppedCoverJPEG(src, spec)
		if err != nil {
			t.Fatalf("slot %s encode failed: %v", slotName, err)
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(encoded))
		if err != nil {
			t.Fatalf("slot %s decode failed: %v", slotName, err)
		}
		if cfg.Width*spec.Height != cfg.Height*spec.Width || cfg.Width < spec.MinWidth || cfg.Height < spec.MinHeight || cfg.Width > 1920 || cfg.Height > 1920 {
			t.Fatalf("slot %s got %dx%d", slotName, cfg.Width, cfg.Height)
		}
	}
}
