package service

import (
	"encoding/json"
	"errors"
	"github.com/wt-media/wt-media-cloud/internal/testutil/composefixture"
	"testing"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

type taskMemoryStore struct {
	tasks          []model.ComposeTask
	usages         []model.MaterialUsage
	attempts       []model.ComposeTaskAttempt
	nextID         int64
	creates        int
	cancels        int
	cancelBlocked  bool
	requests       int
	requestBlocked bool
	retryBlocked   bool
	retriedBy      int64
	lastFilter     repository.ComposeTaskFilter
}

func (s *taskMemoryStore) Find(id int64) (model.ComposeTask, bool, error) {
	for _, item := range s.tasks {
		if item.ID == id {
			return item, true, nil
		}
	}
	return model.ComposeTask{}, false, nil
}

func (s *taskMemoryStore) List(filter repository.ComposeTaskFilter) ([]model.ComposeTask, error) {
	s.lastFilter = filter
	return s.tasks, nil
}

func (s *taskMemoryStore) CancelAudited(item model.ComposeTask, _ int64, _ string) (bool, error) {
	s.cancels++
	if s.cancelBlocked {
		return false, nil
	}
	for i := range s.tasks {
		if s.tasks[i].ID == item.ID && s.tasks[i].Status == model.ComposeTaskPending {
			s.tasks[i].Status = model.ComposeTaskCancelled
			return true, nil
		}
	}
	return false, nil
}

// RequestComposeCancel mirrors the repository contract: only a running row
// without a flag yet accepts the request, and the flag lands on the row. The
// counter is writes, not calls — a refused request must leave no trace.
func (s *taskMemoryStore) RequestComposeCancel(taskID, _ int64, _ string) (bool, error) {
	if s.requestBlocked {
		return false, nil
	}
	for i := range s.tasks {
		if s.tasks[i].ID == taskID && s.tasks[i].Status == model.ComposeTaskRunning && !s.tasks[i].CancelRequested {
			s.tasks[i].CancelRequested = true
			s.requests++
			return true, nil
		}
	}
	return false, nil
}

// Retry mirrors the repository contract: a cancelled task, or a failed task
// outside the uncertain outcome, is requeued — the fake flips status pending,
// clears the failure code, keeps attempt_count, rebases the budget the way the
// statement does (attempt_count + the automatic quota), and records the actor
// for the audit assertion. The quota is the repository's own constant; this
// double states the number rather than importing it, so a change to the quota
// shows up as a red service test only where the number is actually observable.
func (s *taskMemoryStore) Retry(item model.ComposeTask, actorID int64, _ string) (bool, error) {
	if s.retryBlocked {
		return false, nil
	}
	for i := range s.tasks {
		if s.tasks[i].ID != item.ID {
			continue
		}
		status := s.tasks[i].Status
		if status != model.ComposeTaskCancelled && (status != model.ComposeTaskFailed || s.tasks[i].ErrorCode == "execution_uncertain") {
			return false, nil
		}
		s.tasks[i].Status = model.ComposeTaskPending
		s.tasks[i].ErrorCode = ""
		s.tasks[i].ErrorMessage = ""
		s.tasks[i].MaxAttempts = s.tasks[i].AttemptCount + 3
		s.tasks[i].Stage = ""
		s.tasks[i].Progress = 0
		s.retriedBy = actorID
		return true, nil
	}
	return false, nil
}

func (s *taskMemoryStore) ListAttempts(taskID int64) ([]model.ComposeTaskAttempt, error) {
	return s.attempts, nil
}

type taskMaterialMemoryStore struct {
	items []model.Material
}

func (s *taskMaterialMemoryStore) FindMaterial(id int64) (model.Material, bool, error) {
	for _, item := range s.items {
		if item.ID == id {
			return item, true, nil
		}
	}
	return model.Material{}, false, nil
}

func composeTaskFixture() (*ComposeTaskService, *taskMemoryStore, *strategyMemoryStore, *taskMaterialMemoryStore, identity.PublicUser) {
	team := identity.TeamID(7)
	definition := composefixture.Cut()
	strategies := &strategyMemoryStore{
		items:    []model.ComposeStrategy{{ID: 5, TeamID: 7, CategoryID: 1, TemplateID: 3, TemplateVersion: 1, Name: "切段", OutputSettings: testSettings(json.RawMessage(`{"start_seconds":0,"end_seconds":10}`)), Status: "enabled", OperatorID: operatorIDPtr(9), CreatedBy: 9}},
		template: model.ComposeTemplate{ID: 3, Code: definition.Code, Version: definition.Version, Schema: definition.Schema, ExecutorID: definition.ExecutorID, Status: "active"},
	}
	materials := &taskMaterialMemoryStore{items: []model.Material{
		{ID: 42, TeamID: 7, CategoryID: categoryPtr(1), Title: "素材一"},
		{ID: 43, TeamID: 7, CategoryID: categoryPtr(1), Title: "素材二"},
	}}
	tasks := &taskMemoryStore{usages: []model.MaterialUsage{
		{ID: 91, TeamID: 7, MaterialID: 42, UserID: 9, Status: model.MaterialUsageActive},
		{ID: 92, TeamID: 7, MaterialID: 43, UserID: 9, Status: model.MaterialUsageActive},
		{ID: 93, TeamID: 7, MaterialID: 42, UserID: 10, Status: model.MaterialUsageActive},
	}}
	svc := NewComposeTaskService(tasks, strategies)
	actor := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	return svc, tasks, strategies, materials, actor
}

func categoryPtr(id identity.CategoryID) *identity.CategoryID { return &id }

func TestCancelComposeTaskPendingOnlyAndNamed(t *testing.T) {
	svc, tasks, _, _, actor := composeTaskFixture()
	tasks.tasks = append(tasks.tasks,
		model.ComposeTask{ID: 500, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskPending, CreatedBy: 9},
		model.ComposeTask{ID: 501, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskSuccess, CreatedBy: 9},
	)

	cancelled, err := svc.Cancel(actor, 500)
	if err != nil || cancelled.Status != model.ComposeTaskCancelled || tasks.cancels != 1 {
		t.Fatalf("cancelled=%+v err=%v", cancelled, err)
	}
	if _, err := svc.Cancel(actor, 500); !errors.Is(err, ErrComposeTaskNotCancellable) {
		t.Fatalf("double cancel error = %v", err)
	}
	if _, err := svc.Cancel(actor, 501); !errors.Is(err, ErrComposeTaskNotCancellable) {
		t.Fatalf("non-pending cancel error = %v", err)
	}
	other := actor
	other.ID = 10
	if _, err := svc.Cancel(other, 500); !errors.Is(err, ErrComposeTaskNotFound) {
		t.Fatalf("foreign task cancel error = %v", err)
	}
}

func TestCancelComposeTaskLostRaceReloadsToNotCancellable(t *testing.T) {
	svc, tasks, _, _, actor := composeTaskFixture()
	tasks.tasks = append(tasks.tasks, model.ComposeTask{ID: 500, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskPending, CreatedBy: 9})
	tasks.cancelBlocked = true
	if _, err := svc.Cancel(actor, 500); !errors.Is(err, ErrComposeTaskNotCancellable) {
		t.Fatalf("lost-race cancel error = %v", err)
	}
	if tasks.cancels != 1 {
		t.Fatalf("cancels = %d", tasks.cancels)
	}
}

// M4-C5 T-05: a running task is not refused — cancelling it requests the
// worker's controlled stop and keeps answering running until the worker
// confirms. Only a terminal row is not cancellable.
func TestCancelComposeTaskRunningRequestsControlledStop(t *testing.T) {
	svc, tasks, _, _, actor := composeTaskFixture()
	running := model.ComposeTask{ID: 502, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskRunning, CreatedBy: 9}
	tasks.tasks = append(tasks.tasks, running)

	stored, err := svc.Cancel(actor, 502)
	if err != nil {
		t.Fatalf("running cancel error = %v", err)
	}
	if stored.Status != model.ComposeTaskRunning || !stored.CancelRequested {
		t.Fatalf("the row must stay running with the flag set: %+v", stored)
	}
	if tasks.requests != 1 || tasks.cancels != 0 {
		t.Fatalf("a running cancel must request, not flip: requests=%d cancels=%d", tasks.requests, tasks.cancels)
	}

	again, err := svc.Cancel(actor, 502)
	if err != nil || !again.CancelRequested {
		t.Fatalf("a repeated request is answered by the flag, not an error: %+v err=%v", again, err)
	}
	if tasks.requests != 1 {
		t.Fatalf("a second request must write nothing: %d", tasks.requests)
	}
}

func TestCancelComposeTaskTerminalRowsAreNamed(t *testing.T) {
	svc, tasks, _, _, actor := composeTaskFixture()
	for _, status := range []model.ComposeTaskStatus{model.ComposeTaskSuccess, model.ComposeTaskFailed, model.ComposeTaskCancelled} {
		id := 503 + int64(statusIndex(status))
		tasks.tasks = append(tasks.tasks, model.ComposeTask{ID: id, TeamID: 7, CategoryID: 1, Status: status, CreatedBy: 9})
		if _, err := svc.Cancel(actor, id); !errors.Is(err, ErrComposeTaskNotCancellable) {
			t.Fatalf("%s cancel error = %v", status, err)
		}
	}
	if tasks.requests != 0 || tasks.cancels != 0 {
		t.Fatalf("terminal rows must not be written: requests=%d cancels=%d", tasks.requests, tasks.cancels)
	}
}

func TestCancelComposeTaskLostRequestOnTerminalRowRefuses(t *testing.T) {
	svc, tasks, _, _, actor := composeTaskFixture()
	// The worker finished the task between the service's read and the flag
	// write: the request lands on nothing and the reloaded row is terminal.
	tasks.tasks = append(tasks.tasks, model.ComposeTask{ID: 506, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskRunning, CreatedBy: 9})
	tasks.requestBlocked = true
	if _, err := svc.Cancel(actor, 506); !errors.Is(err, ErrComposeTaskNotCancellable) {
		t.Fatalf("lost-race running cancel error = %v", err)
	}
	if tasks.requests != 0 {
		t.Fatalf("a refused request must write nothing: %d", tasks.requests)
	}
}

func statusIndex(status model.ComposeTaskStatus) int {
	switch status {
	case model.ComposeTaskSuccess:
		return 0
	case model.ComposeTaskFailed:
		return 1
	case model.ComposeTaskCancelled:
		return 2
	}
	return 3
}

// M4-G / T-09: retry is senior-or-admin only, scoped by canRead, and takes a
// cancelled task or any failure except the uncertain outcome — the uncertain
// one has its own administrator review path and must not be re-run around it.
func TestRetryComposeTaskRequiresSeniorRoleAndTakesEveryFailureButUncertain(t *testing.T) {
	svc, tasks, _, _, operator := composeTaskFixture()
	team := identity.TeamID(7)
	senior := identity.PublicUser{ID: 11, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	failed := func(id int64, code string) model.ComposeTask {
		return model.ComposeTask{ID: id, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskFailed, ErrorCode: code, CreatedBy: 9}
	}

	// A plain operator who can read the task is forbidden, not 404.
	tasks.tasks = append(tasks.tasks, failed(510, "storage_error"))
	if _, err := svc.Retry(operator, 510); !errors.Is(err, ErrComposeTaskForbidden) {
		t.Fatalf("operator retry error = %v", err)
	}

	// input_missing used to need a brand new task; under the one-task-per-pair
	// rule that is no longer possible, so the failed row itself is the way back.
	tasks.tasks[0].ErrorCode = "input_missing"
	stored, err := svc.Retry(senior, 510)
	if err != nil || stored.Status != model.ComposeTaskPending || tasks.retriedBy != 11 {
		t.Fatalf("input_missing must be retryable: stored=%+v err=%v", stored, err)
	}
	if tasks.tasks[0].ErrorCode != "" || tasks.tasks[0].MaxAttempts != tasks.tasks[0].AttemptCount+3 {
		t.Fatalf("retry must clear the code and rebase the budget: %+v", tasks.tasks[0])
	}

	// The uncertain outcome is the one refusal left, and the row stays where it is.
	tasks.tasks[0].Status = model.ComposeTaskFailed
	tasks.tasks[0].ErrorCode = "execution_uncertain"
	if _, err := svc.Retry(senior, 510); !errors.Is(err, ErrComposeTaskNotRetryable) {
		t.Fatalf("uncertain execution must use administrator review: %v", err)
	}
	if tasks.tasks[0].Status != model.ComposeTaskFailed || tasks.tasks[0].ErrorCode != "execution_uncertain" {
		t.Fatalf("refused retry must not move the row: %+v", tasks.tasks[0])
	}

	// A cancelled task is retryable whatever its error code says — 取消不看码.
	tasks.tasks[0].Status = model.ComposeTaskCancelled
	tasks.tasks[0].ErrorCode = ""
	stored, err = svc.Retry(senior, 510)
	if err != nil || stored.Status != model.ComposeTaskPending || tasks.retriedBy != 11 {
		t.Fatalf("cancelled retry: stored=%+v err=%v", stored, err)
	}

	// A task that is neither cancelled nor failed has no retry entry.
	tasks.tasks[0].Status = model.ComposeTaskRunning
	if _, err := svc.Retry(senior, 510); !errors.Is(err, ErrComposeTaskNotRetryable) {
		t.Fatalf("running task retry error = %v", err)
	}

	// Concurrent double-click: the loser sees a row that is already pending,
	// which is the state the winner asked for, so it answers the task instead
	// of an error (the refused-retry-with-pending-row branch).
	tasks.tasks[0].Status = model.ComposeTaskPending
	tasks.retryBlocked = true
	stored, err = svc.Retry(senior, 510)
	if err != nil || stored.Status != model.ComposeTaskPending {
		t.Fatalf("pending row after a concurrent retry: stored=%+v err=%v", stored, err)
	}
	tasks.retryBlocked = false
	tasks.tasks[0].Status = model.ComposeTaskFailed
	tasks.tasks[0].ErrorCode = "storage_error"
	stored, err = svc.Retry(senior, 510)
	if err != nil || stored.Status != model.ComposeTaskPending || tasks.retriedBy != 11 {
		t.Fatalf("stored=%+v retriedBy=%d err=%v", stored, tasks.retriedBy, err)
	}

	// A task the senior cannot read is 404, same as the list scope.
	tasks.tasks = append(tasks.tasks, model.ComposeTask{ID: 511, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskFailed, ErrorCode: "storage_error", CreatedBy: 10})
	if _, err := svc.Retry(operator, 511); !errors.Is(err, ErrComposeTaskNotFound) {
		t.Fatalf("foreign retry error = %v", err)
	}
}

func TestListComposeTaskAttemptsFollowsTheTaskScope(t *testing.T) {
	svc, _, _, _, actor := composeTaskFixture()
	if _, err := svc.ListAttempts(actor, 404); !errors.Is(err, ErrComposeTaskNotFound) {
		t.Fatalf("missing task attempts error = %v", err)
	}
}

func TestListComposeTasksScopesByRole(t *testing.T) {
	svc, tasks, _, _, actor := composeTaskFixture()
	if _, err := svc.List(actor, ListComposeTasksInput{Status: "pending"}); err != nil {
		t.Fatalf("list err=%v", err)
	}
	if tasks.lastFilter.OperatorID != 9 || tasks.lastFilter.IncludeUnownedCreatedBy != 9 || tasks.lastFilter.TeamID != 7 || len(tasks.lastFilter.CategoryIDs) != 1 || tasks.lastFilter.CategoryIDs[0] != 1 || tasks.lastFilter.Status != model.ComposeTaskPending {
		t.Fatalf("operator filter = %+v", tasks.lastFilter)
	}

	team := identity.TeamID(7)
	senior := identity.PublicUser{ID: 11, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	if _, err := svc.List(senior, ListComposeTasksInput{}); err != nil {
		t.Fatalf("senior list err=%v", err)
	}
	if tasks.lastFilter.OperatorID != 0 || tasks.lastFilter.IncludeUnownedCreatedBy != 0 || tasks.lastFilter.TeamID != 7 || len(tasks.lastFilter.CategoryIDs) != 0 {
		t.Fatalf("senior default filter = %+v", tasks.lastFilter)
	}
	if _, err := svc.List(senior, ListComposeTasksInput{OperatorScope: "team"}); err != nil {
		t.Fatalf("senior team list err=%v", err)
	}
	if tasks.lastFilter.OperatorID != 0 || tasks.lastFilter.IncludeUnownedCreatedBy != 0 || tasks.lastFilter.TeamID != 7 || len(tasks.lastFilter.CategoryIDs) != 0 {
		t.Fatalf("senior team filter = %+v", tasks.lastFilter)
	}
	if _, err := svc.List(senior, ListComposeTasksInput{OperatorID: 9}); err != nil {
		t.Fatalf("senior operator list err=%v", err)
	}
	if tasks.lastFilter.OperatorID != 9 || tasks.lastFilter.IncludeUnownedCreatedBy != 0 || len(tasks.lastFilter.CategoryIDs) != 0 {
		t.Fatalf("senior named-operator filter = %+v", tasks.lastFilter)
	}

	admin := identity.PublicUser{ID: 1, Role: identity.RoleAdmin, Status: identity.UserStatusEnabled}
	if _, err := svc.List(admin, ListComposeTasksInput{}); err != nil {
		t.Fatalf("admin list err=%v", err)
	}
	if tasks.lastFilter.TeamID != 0 || tasks.lastFilter.OperatorID != 0 || tasks.lastFilter.IncludeUnownedCreatedBy != 0 {
		t.Fatalf("admin filter = %+v", tasks.lastFilter)
	}

	disabled := actor
	disabled.Status = identity.UserStatusDisabled
	if _, err := svc.List(disabled, ListComposeTasksInput{}); !errors.Is(err, ErrComposeTaskForbidden) {
		t.Fatalf("disabled actor error = %v", err)
	}
}

func TestComposeTaskSeniorReadsEveryCategoryOfTheirTeam(t *testing.T) {
	svc, tasks, _, _, _ := composeTaskFixture()
	team := identity.TeamID(7)
	senior := identity.PublicUser{ID: 11, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	tasks.tasks = []model.ComposeTask{
		{ID: 611, TeamID: 7, CategoryID: 2, Status: model.ComposeTaskSuccess, CreatedBy: 9, OperatorID: operatorIDPtr(9)},
		{ID: 612, TeamID: 8, CategoryID: 2, Status: model.ComposeTaskSuccess, CreatedBy: 9, OperatorID: operatorIDPtr(9)},
	}
	if _, err := svc.Get(senior, 611); err != nil {
		t.Fatalf("senior must read a teammate's task in another category of the same team: %v", err)
	}
	if _, err := svc.Get(senior, 612); !errors.Is(err, ErrComposeTaskNotFound) {
		t.Fatalf("senior must not read another team's task: %v", err)
	}
}

func TestComposeTaskOperatorMineKeepsLegacyCreatorRowsVisible(t *testing.T) {
	svc, tasks, _, _, actor := composeTaskFixture()
	tasks.tasks = []model.ComposeTask{
		{ID: 601, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskSuccess, CreatedBy: 9},
		{ID: 602, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskSuccess, CreatedBy: 10},
		{ID: 603, TeamID: 7, CategoryID: 1, Status: model.ComposeTaskSuccess, CreatedBy: 9, OperatorID: operatorIDPtr(10)},
	}
	if _, err := svc.Get(actor, 601); err != nil {
		t.Fatalf("legacy row for its creator must stay visible: %v", err)
	}
	for _, id := range []int64{602, 603} {
		if _, err := svc.Get(actor, id); !errors.Is(err, ErrComposeTaskNotFound) {
			t.Fatalf("task %d error = %v", id, err)
		}
	}
}

func TestComposeTaskListRefusesForeignOperatorFilters(t *testing.T) {
	svc, _, _, _, actor := composeTaskFixture()
	for _, input := range []ListComposeTasksInput{
		{OperatorScope: "team"},
		{OperatorScope: "all"},
		{OperatorID: 10},
		{TeamID: 8},
	} {
		if _, err := svc.List(actor, input); !errors.Is(err, ErrComposeTaskForbidden) {
			t.Fatalf("input=%+v err=%v", input, err)
		}
	}
}

func TestAttemptReviewEvidenceFollowsReviewRole(t *testing.T) {
	owner := int64(8)
	team := identity.TeamID(2)
	task := model.ComposeTask{ID: 1, TeamID: 2, CategoryID: 3, OperatorID: &owner}
	for _, role := range []identity.Role{identity.RoleOperator, identity.RoleSeniorOperator, identity.RoleAdmin} {
		store := &taskMemoryStore{tasks: []model.ComposeTask{task}, attempts: []model.ComposeTaskAttempt{{ID: 9, TaskID: 1, Attempt: 1, UncertainReview: &model.ComposeUncertainReview{Evidence: "private review evidence"}}}}
		svc := NewComposeTaskService(store, nil)
		items, err := svc.ListAttempts(identity.PublicUser{ID: 8, TeamID: &team, CategoryIDs: []identity.CategoryID{3}, Role: role, Status: identity.UserStatusEnabled}, 1)
		if err != nil || len(items) != 1 {
			t.Fatalf("%s %v", role, err)
		}
		if (items[0].UncertainReview != nil) != (role != identity.RoleOperator) {
			t.Fatalf("evidence visibility %s", role)
		}
	}
}
