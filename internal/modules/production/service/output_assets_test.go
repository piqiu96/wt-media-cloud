package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
	"github.com/wt-media/wt-media-cloud/internal/testutil/composefixture"
)

type verifyingOutputLink struct {
	exists bool
	err    error
	signs  int
	checks int
}

func (l *verifyingOutputLink) ObjectExists(context.Context, string) (bool, error) {
	l.checks++
	return l.exists, l.err
}
func (l *verifyingOutputLink) PresignObjectURL(context.Context, string) (string, error) {
	l.signs++
	return "signed", nil
}
func TestOutputObjectMustBeVerifiedBeforeGrant(t *testing.T) {
	for _, tc := range []struct {
		name    string
		exists  bool
		failure error
		want    error
	}{{"missing", false, nil, ErrComposeOutputUnavailable}, {"storage error", false, errors.New("secret storage endpoint"), ErrComposeOutputVerificationFailed}} {
		t.Run(tc.name, func(t *testing.T) {
			link := &verifyingOutputLink{exists: tc.exists, err: tc.failure}
			s := NewComposeOutputService(&outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1)}}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTaskFake{}, link, &stubTransfers{})
			_, err := s.VideoURL(context.Background(), identity.PublicUser{ID: 1, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}, 1)
			if !errors.Is(err, tc.want) || link.signs != 0 {
				t.Fatalf("err=%v signs=%d", err, link.signs)
			}
		})
	}
}
func TestUnknownOutputOwnerHiddenFromOrdinaryCreator(t *testing.T) {
	o := outputFixture(1)
	o.OperatorID = nil
	team := identity.TeamID(7)
	actor := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	if canReadComposeOutput(actor, o) {
		t.Fatal("unowned asset granted to creator")
	}
}

type outputPagingFake struct {
	outputMemoryStore
	calls    int
	filter   repository.ComposeOutputFilter
	template model.ComposeTemplate
}

func (f *outputPagingFake) Page(_ context.Context, filter repository.ComposeOutputFilter, p, n int) (repository.ComposeOutputPage, error) {
	f.calls++
	f.filter = filter
	return repository.ComposeOutputPage{Items: append([]model.CompositeOutput{}, f.outputs...), Total: int64(len(f.outputs)), Page: p, PageSize: n}, nil
}
func (f *outputPagingFake) OriginalTemplate(string, uint32) (model.ComposeTemplate, bool, error) {
	return f.template, f.template.Code != "", nil
}
func TestOutputEmptyCategoriesShortCircuitBeforeRepository(t *testing.T) {
	team := identity.TeamID(7)
	actor := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team}
	repo := &outputPagingFake{}
	s := NewComposeOutputService(repo, &outputTraceFakes{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTaskFake{}, &verifyingOutputLink{}, &stubTransfers{})
	page, err := s.Page(context.Background(), actor, ListComposeOutputsInput{})
	if err != nil || len(page.Items) != 0 || repo.calls != 0 {
		t.Fatalf("page=%+v err=%v calls=%d", page, err, repo.calls)
	}
}
func TestOutputTraceUsesOriginalSnapshotAndSafeOriginalSchema(t *testing.T) {
	o := outputFixture(1)
	repo := &outputPagingFake{outputMemoryStore: outputMemoryStore{outputs: []model.CompositeOutput{o}}, template: model.ComposeTemplate{Code: "fixture_cut", Version: 1, Schema: json.RawMessage(`{"type":"object","properties":{"guide_video_url":{"type":"string","default":"https://secret.example/guide","editable":false},"clip_to":{"type":"number","editable":true}}}`)}}
	traces := &outputTraceFakes{strategy: model.ComposeStrategy{ID: 3, Name: "策略", Config: json.RawMessage(`{"clip_to":999,"guide_video_url":"https://current.secret"}`)}}
	task := &outputTaskFake{task: model.ComposeTask{ID: 55, Status: model.ComposeTaskSuccess, ConfigSnapshot: json.RawMessage(`{"clip_to":2,"guide_video_url":"https://original.secret"}`), SettingKey: "original", SettingName: "原组", PlatformsJSON: json.RawMessage(`["baidu"]`)}}
	s := NewComposeOutputService(repo, traces, traces, traces, task, &verifyingOutputLink{exists: true}, &stubTransfers{})
	detail, err := s.Get(identity.PublicUser{ID: 1, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}, 1)
	if err != nil {
		t.Fatal(err)
	}
	wire, _ := json.Marshal(detail)
	if bytes.Contains(wire, []byte("secret")) || bytes.Contains(wire, []byte("999")) {
		t.Fatalf("mutable or private data leaked: %s", wire)
	}
	if !bytes.Contains(wire, []byte(`"clip_to":2`)) || detail.Trace.ComposeTask.SettingKey != "original" || detail.Trace.Publishing.Available {
		t.Fatalf("detail=%s", wire)
	}
}

func TestOutputVideoFilterReadsSavedStatusWithoutCheckingObjects(t *testing.T) {
	output := outputFixture(1)
	output.Video.Status = "ready"
	repo := &outputPagingFake{outputMemoryStore: outputMemoryStore{outputs: []model.CompositeOutput{output}}}
	link := &verifyingOutputLink{err: errors.New("storage unavailable")}
	s := NewComposeOutputService(repo, &outputTraceFakes{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTaskFake{}, link, &stubTransfers{})
	actor := identity.PublicUser{Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}
	input := ListComposeOutputsInput{VideoStatus: "ready"}
	page, err := s.Page(context.Background(), actor, input)
	if err != nil || len(page.Items) != 1 || page.Items[0].Video.Status != "ready" || repo.filter.VideoStatus != "ready" {
		t.Fatalf("page=%+v filter=%+v err=%v", page, repo.filter, err)
	}
	input.VideoStatus = "failed"
	if _, err = s.Page(context.Background(), actor, input); err != nil || repo.filter.VideoStatus != "failed" || link.checks != 0 {
		t.Fatalf("filter=%+v checks=%d err=%v", repo.filter, link.checks, err)
	}
}

func TestOutputPreviewWritesMissingAndRecoveryButPreservesStateOnStorageError(t *testing.T) {
	output := outputFixture(1)
	output.Video.Status = "ready"
	repo := &outputMemoryStore{outputs: []model.CompositeOutput{output}}
	link := &verifyingOutputLink{}
	s := NewComposeOutputService(repo, &outputTraceFakes{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTaskFake{}, link, &stubTransfers{})
	actor := identity.PublicUser{ID: 1, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}
	if _, err := s.VideoURL(context.Background(), actor, 1); !errors.Is(err, ErrComposeOutputUnavailable) || repo.outputs[0].Video.Status != "failed" {
		t.Fatalf("missing: video=%+v err=%v", repo.outputs[0].Video, err)
	}
	failedAt := repo.outputs[0].Video.CheckedAt
	link.err = errors.New("storage unavailable")
	if _, err := s.VideoURL(context.Background(), actor, 1); !errors.Is(err, ErrComposeOutputVerificationFailed) || repo.outputs[0].Video.CheckedAt != failedAt {
		t.Fatalf("transient: video=%+v err=%v", repo.outputs[0].Video, err)
	}
	link.err, link.exists = nil, true
	if url, err := s.VideoURL(context.Background(), actor, 1); err != nil || url != "signed" || repo.outputs[0].Video.Status != "ready" || link.signs != 1 {
		t.Fatalf("recovered: video=%+v url=%q err=%v", repo.outputs[0].Video, url, err)
	}
}

type availableOutputTrace struct{ outputTraceFakes }

func (f *availableOutputTrace) OutputInputAvailable(model.Material) (bool, error) { return true, nil }
func TestRemakeRequiresExecutableOriginalParamsAndIgnoresMissingOutputObject(t *testing.T) {
	team := identity.TeamID(7)
	owner := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	definition := composefixture.Cut()
	for _, tc := range []struct {
		params string
		remake bool
	}{{`{"clip_from":0,"clip_to":2}`, true}, {`{}`, false}} {
		o := outputFixture(1)
		o.Video.Status = "failed"
		task := model.ComposeTask{ID: o.TaskID, TeamID: o.TeamID, CategoryID: o.CategoryID, OperatorID: o.OperatorID, MaterialID: o.MaterialID, StrategyID: o.StrategyID, TemplateCode: o.TemplateCode, TemplateVersion: o.TemplateVersion, SettingKey: "original", SettingName: "原组", PlatformsJSON: json.RawMessage(`["bilibili"]`), ConfigSnapshot: json.RawMessage(tc.params), Status: model.ComposeTaskSuccess}
		repo := &outputPagingFake{outputMemoryStore: outputMemoryStore{outputs: []model.CompositeOutput{o}}, template: model.ComposeTemplate{Code: "fixture_cut", Version: 1, Status: "active", ExecutorID: definition.ExecutorID, Schema: definition.Schema}}
		category := identity.CategoryID(1)
		traces := &availableOutputTrace{outputTraceFakes{material: model.Material{ID: 42, TeamID: 7, CategoryID: &category, Status: model.MaterialAvailable, SourceURL: "https://source"}, strategy: model.ComposeStrategy{ID: 3, TeamID: 7, CategoryID: 1, OperatorID: ptrInt64(9), Status: model.ComposeStrategyEnabled}}}
		s := NewComposeOutputService(repo, traces, traces, traces, &outputTaskFake{task: task}, &verifyingOutputLink{exists: false}, &stubTransfers{})
		s.operators = func() ([]identity.PublicUser, error) { return []identity.PublicUser{owner}, nil }
		detail, err := s.Get(owner, 1)
		if err != nil {
			t.Fatal(err)
		}
		if detail.Output.Actions.Remake != tc.remake || detail.Output.Actions.Download || detail.Output.Video.Status != "failed" {
			t.Fatalf("params=%s actions=%+v video=%+v", tc.params, detail.Output.Actions, detail.Output.Video)
		}
	}
}

func TestOutputDownloadVerificationFailureNeverQueuesTransfer(t *testing.T) {
	for _, link := range []*verifyingOutputLink{{exists: false}, {err: errors.New("private storage failure")}} {
		transfers := &stubTransfers{}
		s := NewComposeOutputService(&outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1)}}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTaskFake{}, link, transfers)
		team := identity.TeamID(7)
		_, err := s.CreateOutputDownload(identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}, 1)
		if err == nil || transfers.count != 0 {
			t.Fatalf("err=%v transfers=%d", err, transfers.count)
		}
	}
}

func TestOutputPagePreservesPersistedAssetFileName(t *testing.T) {
	output := outputFixture(1)
	output.Name = "素材 · 短版"
	output.FileName = "素材 · 短版-1.mp4"
	repo := &outputPagingFake{outputMemoryStore: outputMemoryStore{outputs: []model.CompositeOutput{output}}}
	svc := NewComposeOutputService(repo, &outputTraceFakes{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTaskFake{}, &verifyingOutputLink{exists: true}, &stubTransfers{})
	page, err := svc.Page(context.Background(), identity.PublicUser{ID: 1, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}, ListComposeOutputsInput{})
	if err != nil || len(page.Items) != 1 || page.Items[0].FileName != output.FileName {
		t.Fatalf("page=%+v err=%v", page, err)
	}
}

type publicationFake struct{ ComposeOutputRepository }

func (publicationFake) Publications(context.Context, []int64) ([]repository.OutputPublication, error) {
	return []repository.OutputPublication{{OutputID: 1, Platform: "baidu", Published: true}, {OutputID: 1, Platform: "baidu"}, {OutputID: 1, Platform: "bilibili"}}, nil
}
func TestIndependentOutputPublicationStatuses(t *testing.T) {
	svc := ComposeOutputService{outputs: publicationFake{}}
	items := []model.CompositeOutput{{ID: 1, Platforms: []string{"baidu", "bilibili", "xiaohongshu"}}, {ID: 2, Platforms: []string{"baidu"}, PublishStatus: "published"}}
	if err := svc.projectOutputFacts(context.Background(), 3, items); err != nil {
		t.Fatal(err)
	}
	states := items[0].PlatformStatuses
	if states["baidu"] != "published" || states["bilibili"] != "arranged" || states["xiaohongshu"] != "unarranged" || items[1].PlatformStatuses["baidu"] != "unarranged" {
		t.Fatal(items)
	}
}
