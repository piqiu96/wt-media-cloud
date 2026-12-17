package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/wt-media/wt-media-cloud/internal/testutil/composefixture"
	"testing"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

type strategyMemoryStore struct {
	items      []model.ComposeStrategy
	template   model.ComposeTemplate
	lastFilter repository.StrategyFilter
	writes     int
}

func testSettings(raw json.RawMessage) []model.ComposeOutputSetting {
	var params map[string]any
	if err := json.Unmarshal(raw, &params); err != nil {
		panic(err)
	}
	return []model.ComposeOutputSetting{{Name: "设置", Key: "default", Platforms: []string{"bilibili"}, Copies: 1, Params: params}}
}
func (s *StrategyService) listForTest(actor identity.PublicUser, query ComposeStrategyListQuery) ([]model.ComposeStrategy, error) {
	page, err := s.Page(context.Background(), actor, query)
	return page.Items, err
}
func (s *strategyMemoryStore) Page(_ context.Context, filter repository.StrategyFilter, page, size int) (repository.ComposeStrategyPage, error) {
	s.lastFilter = filter
	return repository.ComposeStrategyPage{Items: s.items}, nil
}
func (s *strategyMemoryStore) Find(id int64) (model.ComposeStrategy, bool, error) {
	for _, item := range s.items {
		if item.ID == id {
			return item, true, nil
		}
	}
	return model.ComposeStrategy{}, false, nil
}
func (s *strategyMemoryStore) FindTemplate(id int64, version uint32) (model.ComposeTemplate, bool, error) {
	return s.template, s.template.ID == id && s.template.Version == version, nil
}
func (s *strategyMemoryStore) CreateAudited(item model.ComposeStrategy, action string) (model.ComposeStrategy, error) {
	s.writes++
	item.ID = int64(len(s.items) + 1)
	s.items = append(s.items, item)
	return item, nil
}
func (s *strategyMemoryStore) UpdateAudited(item model.ComposeStrategy, action string) (model.ComposeStrategy, error) {
	s.writes++
	for i := range s.items {
		if s.items[i].ID == item.ID {
			s.items[i] = item
			return item, nil
		}
	}
	return item, nil
}

func strategyFixture() (*StrategyService, *strategyMemoryStore, identity.PublicUser) {
	team := identity.TeamID(7)
	definition := composefixture.Cut()
	store := &strategyMemoryStore{template: model.ComposeTemplate{ID: 3, Code: definition.Code, Version: definition.Version, Schema: definition.Schema, ExecutorID: definition.ExecutorID, Status: "active"}}
	service := NewStrategyService(store, func(identity.CategoryID) (identity.Category, bool, error) {
		return identity.Category{ID: 1, Type: identity.CategoryTypeGame, Enabled: true}, true, nil
	})
	actor := identity.PublicUser{ID: 9, Username: "senior9", Nickname: "九号", Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	service.operators = func() ([]identity.PublicUser, error) { return []identity.PublicUser{actor}, nil }
	return service, store, actor
}

func operatorIDPtr(id int64) *int64 { return &id }

func strategyRulesFixture() []model.ComposePriorityRule {
	return []model.ComposePriorityRule{{Priority: 1, Action: "match", Logic: "all", Conditions: []model.ComposeCondition{{Field: "like_count", Operator: "gte", Value: json.RawMessage(`0`)}}}}
}

func TestStrategyCreateRejectsUnknownConfigAndInactiveTemplate(t *testing.T) {
	svc, store, actor := strategyFixture()
	input := CreateStrategyInput{Aspect: "landscape", CategoryID: 1, OperatorID: 9, Name: "切段", TemplateID: 3, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12,"bgm":"x"}`))}
	if _, err := svc.Create(actor, input); !errors.Is(err, ErrStrategyInvalid) {
		t.Fatalf("unknown config error = %v", err)
	}
	input.OutputSettings = testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`))
	store.template.Status = "inactive"
	if _, err := svc.Create(actor, input); !errors.Is(err, ErrStrategyTemplateUnavailable) {
		t.Fatalf("inactive template error = %v", err)
	}
	if store.writes != 0 {
		t.Fatalf("writes = %d", store.writes)
	}
}

// 前端只列启用类目，服务端仍要自己把关：停用类目必须在写库前拒掉，
// 否则绕开页面直接调接口就能建出一条挂在已停用类目上的策略。
func TestStrategyCreateRejectsDisabledCategory(t *testing.T) {
	svc, store, actor := strategyFixture()
	svc.resolveCategory = func(identity.CategoryID) (identity.Category, bool, error) {
		return identity.Category{ID: 1, Type: identity.CategoryTypeGame, Enabled: false}, true, nil
	}
	input := CreateStrategyInput{Aspect: "landscape", CategoryID: 1, OperatorID: 9, Name: "切段", TemplateID: 3, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2}
	if _, err := svc.Create(actor, input); !errors.Is(err, ErrStrategyInvalid) {
		t.Fatalf("disabled category error = %v", err)
	}
	if store.writes != 0 {
		t.Fatalf("writes = %d", store.writes)
	}
}

func TestStrategyOperatorReadsAvailableTeamStrategyButCannotWrite(t *testing.T) {
	svc, store, actor := strategyFixture()
	store.items = []model.ComposeStrategy{{ID: 4, TeamID: 7, CategoryID: 1, Status: "enabled", OperatorID: operatorIDPtr(9), CreatedBy: 99}}
	actor.Role = identity.RoleOperator
	items, err := svc.listForTest(actor, ComposeStrategyListQuery{})
	if err != nil || len(items) != 1 || store.lastFilter.TeamID != 7 || !store.lastFilter.ActiveOnly || len(store.lastFilter.CategoryIDs) != 1 || store.lastFilter.CategoryIDs[0] != 1 || store.lastFilter.OperatorID != 9 {
		t.Fatalf("items=%v filter=%+v err=%v", items, store.lastFilter, err)
	}
	_, err = svc.Create(actor, CreateStrategyInput{})
	if !errors.Is(err, ErrStrategyForbidden) || store.writes != 0 {
		t.Fatalf("write error=%v writes=%d", err, store.writes)
	}
}

func TestStrategySeniorManagesEveryCategoryOfTheirTeam(t *testing.T) {
	svc, store, actor := strategyFixture()
	other := identity.PublicUser{ID: 10, Username: "operator10", Nickname: "十号", Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: actor.TeamID, CategoryIDs: []identity.CategoryID{4}}
	svc.operators = func() ([]identity.PublicUser, error) { return []identity.PublicUser{actor, other}, nil }
	created, err := svc.Create(actor, CreateStrategyInput{Aspect: "landscape", CategoryID: 4, OperatorID: 10, Name: "跨类目", TemplateID: 3, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2})
	if err != nil || created.CategoryID != 4 || created.TeamID != 7 {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	otherTeam := identity.TeamID(8)
	actor.TeamID = &otherTeam
	_, err = svc.Create(actor, CreateStrategyInput{Aspect: "landscape", TeamID: 7, CategoryID: 4, OperatorID: 10, Name: "x", TemplateID: 3, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2})
	if !errors.Is(err, ErrStrategyForbidden) || store.writes != 1 {
		t.Fatalf("error=%v writes=%d", err, store.writes)
	}
}

func TestStrategySeniorScopeIsTheTeamNotTheirOwnCategories(t *testing.T) {
	svc, store, actor := strategyFixture()
	store.items = []model.ComposeStrategy{{ID: 4, TeamID: 7, CategoryID: 4, Status: "enabled", OperatorID: operatorIDPtr(9)}}
	items, err := svc.listForTest(actor, ComposeStrategyListQuery{})
	if err != nil || len(items) != 1 || store.lastFilter.TeamID != 7 || len(store.lastFilter.CategoryIDs) != 0 {
		t.Fatalf("items=%v filter=%+v err=%v", items, store.lastFilter, err)
	}
	if _, err := svc.Get(actor, 4); err != nil {
		t.Fatalf("senior reads another category of the team: %v", err)
	}
	actor.CategoryIDs = nil
	if _, err := svc.listForTest(actor, ComposeStrategyListQuery{}); err != nil || len(items) != 1 {
		t.Fatalf("senior without category assignments still lists the team: items=%v err=%v", items, err)
	}
	if _, err := svc.Get(actor, 4); err != nil {
		t.Fatalf("senior without category assignments still reads the team: %v", err)
	}

	actor.Role = identity.RoleOperator
	actor.CategoryIDs = []identity.CategoryID{1}
	if _, err := svc.Get(actor, 4); !errors.Is(err, ErrStrategyNotFound) {
		t.Fatalf("ordinary operator must stay inside their categories: %v", err)
	}

	actor.Role = identity.RoleSeniorOperator
	actor.CategoryIDs = []identity.CategoryID{1}
	otherTeam := identity.TeamID(8)
	actor.TeamID = &otherTeam
	if _, err := svc.Get(actor, 4); !errors.Is(err, ErrStrategyNotFound) {
		t.Fatalf("senior must not read another team's strategy: %v", err)
	}
	if _, err = svc.listForTest(actor, ComposeStrategyListQuery{}); err != nil || store.lastFilter.TeamID != 8 {
		t.Fatalf("cross-team list filter=%+v err=%v", store.lastFilter, err)
	}
}

func TestStrategyUpdateKeepsBindingAndCopyRequiresActiveTemplate(t *testing.T) {
	svc, store, actor := strategyFixture()
	store.items = []model.ComposeStrategy{{ID: 4, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, Name: "原策略", OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2, Status: "enabled", OperatorID: operatorIDPtr(9), CreatedBy: 99}}
	updated, err := svc.Update(actor, 4, UpdateStrategyInput{Name: "新策略", OutputSettings: testSettings(json.RawMessage(`{"clip_from":6,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2})
	if err != nil || updated.TemplateID != 3 || updated.TemplateVersion != 1 || updated.CreatedBy != 99 || updated.Name != "新策略" {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	store.template.Status = "inactive"
	_, err = svc.Copy(actor, 4, "副本")
	if !errors.Is(err, ErrStrategyTemplateUnavailable) || store.writes != 1 {
		t.Fatalf("copy error=%v writes=%d", err, store.writes)
	}
	if _, err = svc.SetStatus(actor, 4, "disabled"); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SetStatus(actor, 4, "enabled"); !errors.Is(err, ErrStrategyTemplateUnavailable) {
		t.Fatalf("activation error=%v", err)
	}
}

func TestStrategyOperatorCannotReadInactiveTemplate(t *testing.T) {
	svc, store, actor := strategyFixture()
	store.items = []model.ComposeStrategy{{ID: 4, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), Status: "enabled", OperatorID: operatorIDPtr(9)}}
	actor.Role = identity.RoleOperator
	store.template.Status = "inactive"
	_, err := svc.Get(actor, 4)
	if !errors.Is(err, ErrStrategyNotFound) {
		t.Fatalf("get error=%v", err)
	}
}

func TestGuideStrategyStoresDownloadAddress(t *testing.T) {
	svc, store, actor := strategyFixture()
	definition := composefixture.Resource()
	store.template = model.ComposeTemplate{ID: 4, Code: definition.Code, Version: definition.Version, Schema: definition.Schema, ExecutorID: definition.ExecutorID, Status: "active"}
	config := json.RawMessage(`{"guide_video_url":"https://media.example.com/guide.mp4","insert_seconds":2,"guide_duration_seconds":0,"max_duration_seconds":0}`)
	created, err := svc.Create(actor, CreateStrategyInput{Aspect: "landscape", CategoryID: 1, OperatorID: 9, Name: "引导插入", TemplateID: 4, TemplateVersion: 1, OutputSettings: testSettings(config), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2})
	if err != nil || !sameJSON(created.Config, config) {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	if _, err := svc.Create(actor, CreateStrategyInput{Aspect: "landscape", CategoryID: 1, OperatorID: 9, Name: "无效链接", TemplateID: 4, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"guide_video_url":"file:///tmp/guide.mp4","insert_seconds":2,"guide_duration_seconds":0,"max_duration_seconds":0}`))}); !errors.Is(err, ErrStrategyInvalid) {
		t.Fatalf("file URL error = %v", err)
	}
}

func strategyCreateInput() CreateStrategyInput {
	return CreateStrategyInput{Aspect: "landscape",
		CategoryID: 1, Name: "切段", TemplateID: 3, TemplateVersion: 1,
		OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)),
		ExecutionMode:  model.ComposeExecutionManual,
		PriorityRules:  strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2,
	}
}

func TestStrategyCreateRequiresAnAvailableOperator(t *testing.T) {
	svc, store, actor := strategyFixture()
	input := strategyCreateInput()
	if _, err := svc.Create(actor, input); !errors.Is(err, ErrStrategyInvalid) || store.writes != 0 {
		t.Fatalf("missing operator err=%v writes=%d", err, store.writes)
	}
	input.OperatorID = 10
	if _, err := svc.Create(actor, input); !errors.Is(err, ErrStrategyInvalid) || store.writes != 0 {
		t.Fatalf("unknown operator err=%v writes=%d", err, store.writes)
	}
	input.OperatorID = 9
	created, err := svc.Create(actor, input)
	if err != nil || created.OperatorID == nil || *created.OperatorID != 9 || created.OperatorName != "九号" {
		t.Fatalf("created=%+v err=%v", created, err)
	}
}

func TestStrategyOperatorSeesOnlyAssignedEnabledStrategies(t *testing.T) {
	svc, store, actor := strategyFixture()
	other := int64(10)
	store.items = []model.ComposeStrategy{
		{ID: 4, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), Status: "enabled", OperatorID: operatorIDPtr(9)},
		{ID: 5, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), Status: "enabled", OperatorID: &other},
		{ID: 6, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), Status: "enabled"},
	}
	actor.Role = identity.RoleOperator
	if _, err := svc.listForTest(actor, ComposeStrategyListQuery{}); err != nil {
		t.Fatal(err)
	}
	if store.lastFilter.OperatorID != 9 {
		t.Fatalf("operator list filter = %+v", store.lastFilter)
	}
	if _, err := svc.Get(actor, 4); err != nil {
		t.Fatalf("assigned strategy must be readable: %v", err)
	}
	for _, id := range []int64{5, 6} {
		if _, err := svc.Get(actor, id); !errors.Is(err, ErrStrategyNotFound) {
			t.Fatalf("strategy %d error = %v", id, err)
		}
	}
}

func TestStrategyCopyAndEnableRequireTheAssignedOperator(t *testing.T) {
	svc, store, actor := strategyFixture()
	base := model.ComposeStrategy{ID: 4, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, Name: "原策略", OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2, Status: "disabled"}
	store.items = []model.ComposeStrategy{base}
	if _, err := svc.Copy(actor, 4, "副本"); !errors.Is(err, ErrStrategyInvalid) || store.writes != 0 {
		t.Fatalf("unassigned copy err=%v writes=%d", err, store.writes)
	}
	if _, err := svc.SetStatus(actor, 4, "enabled"); !errors.Is(err, ErrStrategyInvalid) || store.writes != 0 {
		t.Fatalf("unassigned enable err=%v writes=%d", err, store.writes)
	}
	base.OperatorID = operatorIDPtr(9)
	store.items[0] = base
	copied, err := svc.Copy(actor, 4, "副本")
	if err != nil || copied.OperatorID == nil || *copied.OperatorID != 9 {
		t.Fatalf("copy=%+v err=%v", copied, err)
	}
	if _, err := svc.SetStatus(actor, 4, "enabled"); err != nil {
		t.Fatalf("enable err=%v", err)
	}
}

func TestStrategyUpdateRejectsLeavingAnEnabledStrategyUnassigned(t *testing.T) {
	svc, store, actor := strategyFixture()
	store.items = []model.ComposeStrategy{{ID: 4, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, Name: "原策略", OutputSettings: testSettings(json.RawMessage(`{"clip_from":5,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2, Status: "enabled"}}
	input := UpdateStrategyInput{Name: "新策略", OutputSettings: testSettings(json.RawMessage(`{"clip_from":6,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2}
	if _, err := svc.Update(actor, 4, input); !errors.Is(err, ErrStrategyInvalid) || store.writes != 0 {
		t.Fatalf("unassigned enabled update err=%v writes=%d", err, store.writes)
	}
	input.OperatorID = 9
	updated, err := svc.Update(actor, 4, input)
	if err != nil || updated.OperatorID == nil || *updated.OperatorID != 9 {
		t.Fatalf("update=%+v err=%v", updated, err)
	}
}

func TestStrategyCreateIndependentOutputSettingsAndValidatesEveryGroup(t *testing.T) {
	svc, store, actor := strategyFixture()
	input := CreateStrategyInput{Aspect: "landscape", CategoryID: 1, OperatorID: 9, Name: "多组", TemplateID: 3, TemplateVersion: 1, ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, OutputSettings: []model.ComposeOutputSetting{
		{Key: "first", Name: "短版", Platforms: []string{"bilibili"}, Copies: 2, Params: map[string]any{"clip_from": 0, "clip_to": 5}},
		{Key: "second", Name: "长版", Platforms: []string{"baidu", "xiaohongshu"}, Copies: 3, Params: map[string]any{"clip_from": 1, "clip_to": 15}}}}
	item, err := svc.Create(actor, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(item.EffectiveOutputSettings()) != 2 || len(item.OutputSettingsJSON) == 0 || item.DailyLimit != 0 {
		t.Fatalf("item=%+v", item)
	}
	input.OutputSettings[1].Params["clip_to"] = 0
	if _, err = svc.Create(actor, input); !errors.Is(err, ErrStrategyInvalid) {
		t.Fatalf("invalid second group err=%v", err)
	}
	if store.writes != 1 {
		t.Fatalf("writes=%d", store.writes)
	}
}

func TestStrategyUpdateUsesSubmittedGroups(t *testing.T) {
	svc, store, actor := strategyFixture()
	old := model.ComposeStrategy{ID: 4, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, Name: "旧策略", OutputSettings: testSettings(json.RawMessage(`{"clip_from":0,"clip_to":9}`)), Status: "enabled", OperatorID: operatorIDPtr(9)}
	store.items = []model.ComposeStrategy{old}
	updated, err := svc.Update(actor, 4, UpdateStrategyInput{Name: "新策略", OutputSettings: testSettings(json.RawMessage(`{"clip_from":1,"clip_to":12}`)), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := updated.EffectiveOutputSettings()[0].Params["clip_to"]; got != float64(12) {
		t.Fatalf("legacy edit clip_to=%v", got)
	}
}
