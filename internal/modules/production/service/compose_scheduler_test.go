package service

import (
	"errors"
	"testing"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

type scheduleFake struct {
	ids            []int64
	options        []repository.ScheduleRunOptions
	failID         int64
	runs           []model.ComposeScheduleRun
	listID         int64
	historyOptions repository.ScheduleRunHistoryOptions
}

func (f *scheduleFake) DueStrategyIDs(time.Time) ([]int64, error) { return f.ids, nil }
func (f *scheduleFake) Run(options repository.ScheduleRunOptions) (model.ComposeScheduleRun, bool, error) {
	f.options = append(f.options, options)
	if options.StrategyID == f.failID {
		return model.ComposeScheduleRun{}, false, errors.New("temporary database failure")
	}
	return model.ComposeScheduleRun{StrategyID: options.StrategyID, TriggerType: "manual"}, true, nil
}
func (f *scheduleFake) ListRunHistory(options repository.ScheduleRunHistoryOptions) (model.ComposeScheduleRunHistoryPage, error) {
	f.historyOptions = options
	items := make([]model.ComposeScheduleRunHistoryItem, len(f.runs))
	for i, run := range f.runs {
		items[i].ComposeScheduleRun = run
	}
	return model.ComposeScheduleRunHistoryPage{Items: items, Total: len(items), Page: options.Page, PageSize: options.PageSize}, nil
}

func TestComposeScheduleRunHistoryScopesAndPassesFilters(t *testing.T) {
	_, strategies, actor := strategyFixture()
	strategies.items = []model.ComposeStrategy{{ID: 11, TeamID: 7, CategoryID: 1, Status: "enabled"}}
	store := &scheduleFake{runs: []model.ComposeScheduleRun{{StrategyID: 11}}}
	svc := NewComposeSchedulerService(store, strategies)
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	options := repository.ScheduleRunHistoryOptions{Page: 2, PageSize: 10, TriggerType: "manual", CreatedFrom: &from}
	page, err := svc.RunHistory(actor, 11, options)
	if err != nil || page.Total != 1 || store.historyOptions.StrategyID != 11 || store.historyOptions.Page != 2 || store.historyOptions.TriggerType != "manual" || !store.historyOptions.CreatedFrom.Equal(from) {
		t.Fatalf("page=%+v options=%+v err=%v", page, store.historyOptions, err)
	}
	actor.CategoryIDs = []identity.CategoryID{4}
	if _, err := svc.RunHistory(actor, 11, options); err != nil {
		t.Fatalf("senior manages every category of the team: %v", err)
	}
	otherTeam := identity.TeamID(8)
	actor.TeamID = &otherTeam
	if _, err := svc.RunHistory(actor, 11, options); !errors.Is(err, ErrStrategyNotFound) {
		t.Fatalf("cross-team error=%v", err)
	}
}

func TestComposeSchedulerContinuesAfterOneStrategyFails(t *testing.T) {
	store := &scheduleFake{ids: []int64{1, 2}, failID: 1}
	svc := NewComposeSchedulerService(store, nil)
	count, err := svc.RunDue(time.Now())
	if count != 1 || err == nil || len(store.options) != 2 {
		t.Fatalf("count=%d err=%v options=%d", count, err, len(store.options))
	}
}

func TestComposeRunNowChecksActorAndUsesStableRequestKey(t *testing.T) {
	_, strategies, actor := strategyFixture()
	schedule := model.ComposeSchedule{Mode: "manual", Timezone: "Asia/Shanghai"}
	strategies.items = []model.ComposeStrategy{{ID: 11, TeamID: 7, CategoryID: 1, Status: "enabled", OperatorID: operatorIDPtr(9), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2, Schedule: &schedule}}
	store := &scheduleFake{}
	svc := NewComposeSchedulerService(store, strategies)
	svc.operators = func() ([]identity.PublicUser, error) { return []identity.PublicUser{actor}, nil }
	actor.Role = identity.RoleOperator
	if _, err := svc.RunNow(actor, 11, "request-001"); !errors.Is(err, ErrStrategyForbidden) {
		t.Fatalf("operator error=%v", err)
	}
	actor.Role = identity.RoleSeniorOperator
	if _, err := svc.RunNow(actor, 11, "bad"); !errors.Is(err, ErrStrategyInvalid) {
		t.Fatalf("short key error=%v", err)
	}
	if _, err := svc.RunNow(actor, 11, "request-001"); err != nil || len(store.options) != 1 || store.options[0].ManualKey != "request-001" {
		t.Fatalf("run error=%v options=%+v", err, store.options)
	}
}

func TestComposeRunNowUsesTheSeniorTeamScope(t *testing.T) {
	_, strategies, actor := strategyFixture()
	strategies.items = []model.ComposeStrategy{{ID: 11, TeamID: 7, CategoryID: 4, Status: "enabled", OperatorID: operatorIDPtr(10), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2}}
	store := &scheduleFake{}
	svc := NewComposeSchedulerService(store, strategies)
	other := identity.PublicUser{ID: 10, Username: "operator10", Nickname: "十号", Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: actor.TeamID, CategoryIDs: []identity.CategoryID{4}}
	svc.operators = func() ([]identity.PublicUser, error) { return []identity.PublicUser{actor, other}, nil }
	if _, err := svc.RunNow(actor, 11, "request-001"); err != nil || len(store.options) != 1 {
		t.Fatalf("senior runs another category of the team: err=%v options=%+v", err, store.options)
	}
	otherTeam := identity.TeamID(8)
	actor.TeamID = &otherTeam
	if _, err := svc.RunNow(actor, 11, "request-002"); !errors.Is(err, ErrStrategyNotFound) {
		t.Fatalf("cross-team error=%v", err)
	}
}

func TestComposeRunNowRefusesAnUnavailableOperatorBeforeRunning(t *testing.T) {
	_, strategies, actor := strategyFixture()
	strategies.items = []model.ComposeStrategy{{ID: 11, TeamID: 7, CategoryID: 1, Status: "enabled", OperatorID: operatorIDPtr(10), ExecutionMode: model.ComposeExecutionManual, PriorityRules: strategyRulesFixture(), SingleLimit: 1, DailyLimit: 2}}
	store := &scheduleFake{}
	svc := NewComposeSchedulerService(store, strategies)
	team := identity.TeamID(7)
	svc.operators = func() ([]identity.PublicUser, error) {
		return []identity.PublicUser{{ID: 9, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}}, nil
	}
	if _, err := svc.RunNow(actor, 11, "request-001"); !errors.Is(err, ErrStrategyInvalid) {
		t.Fatalf("unavailable operator error = %v", err)
	}
	if len(store.options) != 0 {
		t.Fatalf("a refused run must not reach the store: %+v", store.options)
	}
}
