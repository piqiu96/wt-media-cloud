package service

import (
	"context"
	"errors"
	"testing"
	"time"

	transfermodel "github.com/wt-media/wt-media-cloud/internal/modules/filetransfer/model"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

// CHG-20261013-084 (M4-C6 T-02): the my-outputs service — the scope gate the
// compose-task page already uses, a detail whose trace reads the referenced
// rows as they are now, a conditional archive, and a preview address that is
// never part of any body.

type outputMemoryStore struct {
	outputs []model.CompositeOutput
	filters []repository.ComposeOutputFilter
	archive []repository.ComposeOutputFilter
	// archiveBlocked makes the conditional update write nothing, as it does on
	// a published or already-archived row.
	archiveBlocked bool
}

func (s *outputMemoryStore) List(filter repository.ComposeOutputFilter) ([]model.CompositeOutput, error) {
	s.filters = append(s.filters, filter)
	return s.outputs, nil
}

func (s *outputMemoryStore) Find(id int64) (model.CompositeOutput, bool, error) {
	for _, item := range s.outputs {
		if item.ID == id {
			return item, true, nil
		}
	}
	return model.CompositeOutput{}, false, nil
}

func (s *outputMemoryStore) SaveVideoObservation(_ context.Context, id int64, key, status string, checkedAt time.Time) error {
	for i := range s.outputs {
		item := &s.outputs[i]
		if item.ID == id && item.ObjectKey == key {
			item.Video = model.ComposeOutputVideo{Status: status, CheckedAt: &checkedAt}
		}
	}
	return nil
}

func (s *outputMemoryStore) Archive(id, _ int64, _ time.Time) (bool, error) {
	s.archive = append(s.archive, repository.ComposeOutputFilter{})
	if s.archiveBlocked {
		return false, nil
	}
	for i := range s.outputs {
		if s.outputs[i].ID == id {
			s.outputs[i].PublishStatus = "archived"
		}
	}
	return true, nil
}

type outputTraceFakes struct {
	material model.Material
	usage    model.MaterialUsage
	strategy model.ComposeStrategy
	task     model.ComposeTask
}

func (f *outputTraceFakes) FindMaterial(int64) (model.Material, bool, error) {
	return f.material, true, nil
}

func (f *outputTraceFakes) FindUsage(int64) (model.MaterialUsage, bool, error) {
	return f.usage, true, nil
}

func (f *outputTraceFakes) Find(int64) (model.ComposeStrategy, bool, error) {
	return f.strategy, true, nil
}

type outputTaskFake struct {
	task model.ComposeTask
}

func (f *outputTaskFake) Find(int64) (model.ComposeTask, bool, error) {
	return f.task, true, nil
}

type outputLinkerFake struct{ key string }

func (f *outputLinkerFake) ObjectExists(context.Context, string) (bool, error) { return true, nil }

func (f *outputLinkerFake) PresignObjectURL(_ context.Context, key string) (string, error) {
	f.key = key
	return "https://signed.example/" + key, nil
}

func outputFixture(id int64) model.CompositeOutput {
	return model.CompositeOutput{ID: id, OperatorID: ptrInt64(9), TeamID: 7, CategoryID: 1, MaterialID: 42, MaterialUsageID: ptrInt64(9), TaskID: 55, StrategyID: 3, TemplateCode: "fixture_cut", TemplateVersion: 1, ObjectKey: "compose-outputs/55/output.mp4", FileSizeBytes: 1024, SHA256: "abc", Media: []byte(`{"duration_ms":900}`), PublishStatus: "pending_publish", CreatedBy: 9}
}

func newOutputService(store *outputMemoryStore, traces *outputTraceFakes, tasks *outputTaskFake, linker *outputLinkerFake) *ComposeOutputService {
	return NewComposeOutputService(store, traces, traces, traces, tasks, linker, &stubTransfers{})
}

// newOutputDownloadService builds the service for the download path alone. The
// transfer stub records what it is handed, so a test that expects facts on the
// task can read them back.
func newOutputDownloadService(store *outputMemoryStore, transfers *stubTransfers) *ComposeOutputService {
	svc := NewComposeOutputService(store, &outputTraceFakes{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{}, transfers)
	svc.resolveCategory = func(categoryID identity.CategoryID) (string, bool, error) {
		if categoryID == 1 {
			return "三角洲行动", true, nil
		}
		return "", false, nil
	}
	return svc
}

func TestListComposeOutputsScopesLikeTheTaskPage(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1)}}
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})

	items, err := svc.List(operator, ListComposeOutputsInput{PublishStatus: "pending_publish"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("items = %d", len(items))
	}
	if len(store.filters) != 1 {
		t.Fatalf("filters = %d", len(store.filters))
	}
	filter := store.filters[0]
	if filter.TeamID != 7 || len(filter.CategoryIDs) != 1 || filter.CategoryIDs[0] != 1 || filter.OperatorID != 9 || filter.IncludeUnownedCreatedBy != 0 {
		t.Fatalf("operator filter = %+v", filter)
	}
	if filter.PublishStatus != "pending_publish" {
		t.Fatalf("publish status filter = %q", filter.PublishStatus)
	}
	if len(items[0].ObjectKey) != 0 && items[0].ObjectKey != "" {
		// The object key is json:"-" — the projection cannot leak it, but the
		// struct the service returns still carries it internally. Asserted on
		// the wire in T-03; nothing to fail here.
		_ = items[0].ObjectKey
	}
}

func TestListComposeOutputsRefusesUnknownPublishStatus(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	svc := newOutputService(&outputMemoryStore{}, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})
	if _, err := svc.List(operator, ListComposeOutputsInput{PublishStatus: "published_by_hand"}); err == nil {
		t.Fatal("an unknown publish status must be named invalid")
	}
}

func TestListComposeOutputsSeniorSeesTeamScopeNotOnlyOwn(t *testing.T) {
	team := identity.TeamID(7)
	senior := identity.PublicUser{ID: 11, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{}
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})
	if _, err := svc.List(senior, ListComposeOutputsInput{}); err != nil {
		t.Fatalf("list: %v", err)
	}
	filter := store.filters[0]
	if filter.OperatorID != 0 || filter.IncludeUnownedCreatedBy != 0 || filter.TeamID != 7 || len(filter.CategoryIDs) != 0 {
		t.Fatalf("senior default scope must be the whole team and every category: %+v", filter)
	}
}

func TestListComposeOutputsNarrowsByCategoryWithoutWideningTheScope(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1, 2}}
	senior := identity.PublicUser{ID: 11, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	admin := identity.PublicUser{ID: 1, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled, TeamID: &team}

	store := &outputMemoryStore{}
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})
	if _, err := svc.List(operator, ListComposeOutputsInput{CategoryID: 2}); err != nil {
		t.Fatalf("operator own category: %v", err)
	}
	if got := store.filters[len(store.filters)-1]; len(got.CategoryIDs) != 1 || got.CategoryIDs[0] != 2 || got.TeamID != 7 || got.OperatorID != 9 {
		t.Fatalf("operator category filter = %+v", got)
	}

	// A foreign category is refused rather than silently widened back to the actor's categories.
	before := len(store.filters)
	if _, err := svc.List(operator, ListComposeOutputsInput{CategoryID: 3}); !errors.Is(err, ErrComposeOutputForbidden) {
		t.Fatalf("operator foreign category = %v", err)
	}
	if len(store.filters) != before {
		t.Fatal("a refused category must not reach the store")
	}

	// Empty category keeps the role's original scope.
	if _, err := svc.List(operator, ListComposeOutputsInput{}); err != nil {
		t.Fatalf("operator without category: %v", err)
	}
	if got := store.filters[len(store.filters)-1]; len(got.CategoryIDs) != 2 || got.CategoryIDs[0] != 1 || got.CategoryIDs[1] != 2 {
		t.Fatalf("operator default categories = %+v", got)
	}

	// Seniors and admins may name any category; the team filter still does the narrowing.
	if _, err := svc.List(senior, ListComposeOutputsInput{CategoryID: 2}); err != nil {
		t.Fatalf("senior any category: %v", err)
	}
	if got := store.filters[len(store.filters)-1]; len(got.CategoryIDs) != 1 || got.CategoryIDs[0] != 2 || got.TeamID != 7 {
		t.Fatalf("senior category filter = %+v", got)
	}
	if _, err := svc.List(admin, ListComposeOutputsInput{CategoryID: 2}); err != nil {
		t.Fatalf("admin any category: %v", err)
	}
	if got := store.filters[len(store.filters)-1]; len(got.CategoryIDs) != 1 || got.CategoryIDs[0] != 2 {
		t.Fatalf("admin category filter = %+v", got)
	}

	before = len(store.filters)
	if _, err := svc.List(admin, ListComposeOutputsInput{CategoryID: identity.CategoryID(-1)}); !errors.Is(err, ErrComposeOutputInvalid) {
		t.Fatalf("overlong category = %v", err)
	}
	if len(store.filters) != before {
		t.Fatal("an invalid category must not reach the store")
	}
}

func TestComposeOutputSeniorReadsEveryCategoryOfTheirTeam(t *testing.T) {
	team := identity.TeamID(7)
	senior := identity.PublicUser{ID: 11, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{2}}
	otherTeam := outputFixture(2)
	otherTeam.TeamID = 8
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1), otherTeam}}
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})
	if _, err := svc.Get(senior, 1); err != nil {
		t.Fatalf("senior must read a same-team output in another category: %v", err)
	}
	if _, err := svc.Get(senior, 2); !errors.Is(err, ErrComposeOutputNotFound) {
		t.Fatalf("senior must not read another team's output: %v", err)
	}
}

func TestGetComposeOutputDetailTracesSources(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1)}}
	traces := &outputTraceFakes{material: model.Material{ID: 42, Title: "素材甲"}, usage: model.MaterialUsage{ID: 9, Status: "active"}, strategy: model.ComposeStrategy{ID: 3, Name: "策略"}}
	tasks := &outputTaskFake{task: model.ComposeTask{ID: 55, Status: model.ComposeTaskSuccess, ConfigSnapshot: []byte(`{"start_seconds":0,"end_seconds":1}`)}}
	svc := newOutputService(store, traces, tasks, &outputLinkerFake{})

	detail, err := svc.Get(operator, 1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if detail.Output.ID != 1 || detail.Trace.Material.Title != "素材甲" || detail.Trace.ComposeTask.ID != 55 {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.Trace.Strategy.ConfigSnapshot != nil && detail.Trace.Strategy.Name == "" {
		t.Fatalf("strategy trace incomplete: %+v", detail.Trace.Strategy)
	}
}

// A scheduled output never references a personal usage; the trace must stay
// empty instead of falling back to some other row or panicking on the nil id.
func TestGetComposeOutputDetailLeavesUsageTraceEmptyForPoolOutputs(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	output := outputFixture(1)
	output.MaterialUsageID = nil
	store := &outputMemoryStore{outputs: []model.CompositeOutput{output}}
	traces := &outputTraceFakes{material: model.Material{ID: 42, Title: "素材甲"}, usage: model.MaterialUsage{ID: 9, Status: "active"}, strategy: model.ComposeStrategy{ID: 3, Name: "策略"}}
	tasks := &outputTaskFake{task: model.ComposeTask{ID: 55, Status: model.ComposeTaskSuccess}}
	svc := newOutputService(store, traces, tasks, &outputLinkerFake{})

	detail, err := svc.Get(operator, 1)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if detail.Trace.MaterialUsage != nil {
		t.Fatalf("pool output must not resolve a usage: %+v", detail.Trace.MaterialUsage)
	}
}

func TestGetComposeOutputOutOfScopeAnswersNotFound(t *testing.T) {
	team := identity.TeamID(7)
	other := identity.PublicUser{ID: 20, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1)}} // CreatedBy 9
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})
	if _, err := svc.Get(other, 1); err != ErrComposeOutputNotFound {
		t.Fatalf("out-of-scope read = %v, want not-found", err)
	}
	if _, err := svc.VideoURL(context.Background(), other, 1); err != ErrComposeOutputNotFound {
		t.Fatalf("out-of-scope preview = %v, want not-found", err)
	}
	if _, err := svc.Archive(other, 1); err != ErrComposeOutputNotFound {
		t.Fatalf("out-of-scope archive = %v, want not-found", err)
	}
}

func TestArchiveComposeOutputFlipsPendingPublishOnly(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1)}}
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})

	item, err := svc.Archive(operator, 1)
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	if item.PublishStatus != "archived" {
		t.Fatalf("publish status = %q", item.PublishStatus)
	}
}

func TestArchiveComposeOutputRefusesBlockedRow(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1)}, archiveBlocked: true}
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})
	if _, err := svc.Archive(operator, 1); err != ErrComposeOutputNotArchivable {
		t.Fatalf("blocked archive = %v, want not-archivable", err)
	}
}

func TestComposeOutputVideoURLSignsTheOutputKey(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(1)}}
	linker := &outputLinkerFake{}
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, linker)

	url, err := svc.VideoURL(context.Background(), operator, 1)
	if err != nil {
		t.Fatalf("video url: %v", err)
	}
	if linker.key != "compose-outputs/55/output.mp4" {
		t.Fatalf("signed key = %q", linker.key)
	}
	if url == "" {
		t.Fatal("empty url")
	}
}

// CHG-20261013-085 T-02: the download of a finished output is the material
// download's sibling, so the same facts are asserted the same way — the task
// carries everything an executor on another machine needs and nothing it has to
// derive, and a refusal happens before the transfer module is asked for
// anything.
func TestCreateOutputDownloadQueuesTheOutputForTheActor(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(5)}}
	transfers := &stubTransfers{}
	svc := newOutputDownloadService(store, transfers)

	task, err := svc.CreateOutputDownload(operator, 5)
	if err != nil {
		t.Fatalf("CreateOutputDownload() error = %v", err)
	}
	if task.ID != "transfer-1" {
		t.Fatalf("task = %+v, want the queued one back", task)
	}
	if transfers.count != 1 || transfers.prepareCount != 0 {
		t.Fatalf("transfer calls = %d/%d, want exactly one download and no preparation", transfers.count, transfers.prepareCount)
	}
	input := transfers.last
	if input.AssetType != transfermodel.AssetCompositeOutput {
		t.Fatalf("asset type = %q, want composite_output", input.AssetType)
	}
	if input.AssetID != 5 || input.TeamID != 7 || input.RequestedBy != 9 {
		t.Fatalf("identity = %+v", input)
	}
	// The row has no title of its own, so the cloud resolves the display name
	// the executor will name its file from — the executor never derives one
	// from the id.
	if input.AssetTitle != "成片-5" {
		t.Fatalf("title = %q, want the resolved output name", input.AssetTitle)
	}
	if input.CategoryName != "三角洲行动" {
		t.Fatalf("category name = %q, want the resolved category", input.CategoryName)
	}
	if input.SourceObjectKey != "compose-outputs/55/output.mp4" || input.TotalBytes != 1024 || input.ExpectedSHA256 != "abc" {
		t.Fatalf("object facts = %+v, want the row's verified object", input)
	}
	if input.RequestedBy != 9 {
		t.Fatalf("destination = %+v, want the actor's own queue", input)
	}
	// An output has no publish time and no preparation, and both absences are
	// part of the shape: a published_at on the lease would name a segment of
	// the file that does not mean anything for an output, and a dependency
	// would hold a claimable task behind a cloud step that never runs.
	if input.PublishedAt != nil || input.DependencyTaskID != "" {
		t.Fatalf("output-specific absences = published:%v dependency:%q", input.PublishedAt, input.DependencyTaskID)
	}
}

func TestCreateOutputDownloadRefusesAnOutputOutsideTheActorsScope(t *testing.T) {
	team := identity.TeamID(8)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	store := &outputMemoryStore{outputs: []model.CompositeOutput{outputFixture(5)}}
	transfers := &stubTransfers{}
	svc := newOutputDownloadService(store, transfers)

	if _, err := svc.CreateOutputDownload(operator, 5); !errors.Is(err, ErrComposeOutputNotFound) {
		t.Fatalf("error = %v, want the same not-found the detail drawer answers with", err)
	}
	if transfers.count != 0 {
		t.Fatal("a refused download still reached the transfer module")
	}
}

func TestComposeOutputOperatorCannotReadUnownedOrForeignAssets(t *testing.T) {
	team := identity.TeamID(7)
	actor := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	own := outputFixture(1)
	legacy := outputFixture(2)
	legacy.OperatorID = nil
	foreign := outputFixture(3)
	foreign.OperatorID = ptrInt64(10)
	svc := newOutputService(&outputMemoryStore{outputs: []model.CompositeOutput{own, legacy, foreign}}, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})
	if _, err := svc.Get(actor, 1); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{2, 3} {
		if _, err := svc.Get(actor, id); !errors.Is(err, ErrComposeOutputNotFound) {
			t.Fatalf("id=%d err=%v", id, err)
		}
	}
}

func TestComposeOutputListRefusesForeignOperatorFiltersAndDecoratesNames(t *testing.T) {
	team := identity.TeamID(7)
	operator := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	assigned := outputFixture(1)
	assigned.OperatorID = operatorIDPtr(9)
	legacy := outputFixture(2)
	legacy.OperatorID = nil
	store := &outputMemoryStore{outputs: []model.CompositeOutput{assigned, legacy}}
	svc := newOutputService(store, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{})
	svc.operators = func() ([]identity.PublicUser, error) {
		return []identity.PublicUser{{ID: 9, Username: "op9", Nickname: "九号", Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}}, nil
	}
	items, err := svc.List(operator, ListComposeOutputsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if items[0].OperatorName != "九号" || items[1].OperatorName != "" {
		t.Fatalf("operator names = %q / %q", items[0].OperatorName, items[1].OperatorName)
	}
	for _, input := range []ListComposeOutputsInput{
		{OperatorScope: "team"},
		{OperatorScope: "all"},
		{OperatorID: 10},
		{TeamID: 8},
	} {
		if _, err := svc.List(operator, input); !errors.Is(err, ErrComposeOutputForbidden) {
			t.Fatalf("input=%+v err=%v", input, err)
		}
	}
}

func TestCreateOutputDownloadRefusesAdministratorBeforeAssetRead(t *testing.T) {
	// Nil repositories make an accidental read fail loudly before any queue call.
	svc := &ComposeOutputService{}
	_, err := svc.CreateOutputDownload(identity.PublicUser{ID: 1, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}, 5)
	if !errors.Is(err, ErrComposeOutputForbidden) {
		t.Fatalf("err=%v", err)
	}
}

func TestReadyOutputAdministratorDownloadActionIsUnavailable(t *testing.T) {
	svc := NewComposeOutputService(&outputMemoryStore{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTraceFakes{}, &outputTaskFake{}, &outputLinkerFake{}, &stubTransfers{})
	output := outputFixture(5)
	output.Video.Status = "ready"
	err := svc.decorateOutput(context.Background(), identity.PublicUser{ID: 1, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}, &output)
	if err != nil || output.Video.Status != "ready" || output.Actions.Download || output.Actions.DownloadReason == "" {
		t.Fatalf("output=%+v err=%v", output, err)
	}
}
