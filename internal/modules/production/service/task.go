package service

import (
	"errors"
	"fmt"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	"strings"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

var (
	ErrComposeTaskInvalid        = errors.New("compose task input is invalid")
	ErrComposeTaskForbidden      = errors.New("compose task operation is forbidden")
	ErrComposeTaskNotFound       = errors.New("compose task not found")
	ErrComposeTaskNotCancellable = errors.New("compose task is not cancellable")
	ErrComposeTaskNotRetryable   = errors.New("compose task is not retryable")
	ErrComposeTaskConflict       = errors.New("compose task conflicts with a task this material already has")
)

type CreateComposeTasksInput struct {
	SourceOutputID   int64                    `json:"source_output_id"`
	RequestKey       string                   `json:"request_key"`
	MaterialIDs      []int64                  `json:"material_ids"`
	SettingOverrides []ComposeSettingOverride `json:"setting_overrides"`
	StrategyID       int64                    `json:"strategy_id"`
	// OperatorID is optional on the wire; when present it must name the
	// strategy's own operator, because a task snapshots that assignment.
	OperatorID int64  `json:"operator_id"`
	Name       string `json:"name"`
}

type ListComposeTasksInput struct {
	BatchID       int64     `json:"batch_id"`
	Search        string    `json:"search"`
	Page          int       `json:"page"`
	PageSize      int       `json:"page_size"`
	Status        string    `json:"status"`
	TriggerType   string    `json:"trigger_type"`
	StrategyID    int64     `json:"compose_strategy_id"`
	TeamID        int64     `json:"team_id"`
	OperatorID    int64     `json:"operator_id"`
	OperatorScope string    `json:"operator_scope"`
	CreatedFrom   time.Time `json:"created_from"`
	CreatedBefore time.Time `json:"created_before"`
}

// CreateComposeTaskFailure is one rejected item of a batch command. Err is one
// of the named compose task sentinels so the handler maps it to the contract
// errcode; Message is the per-item reason the page shows.
type CreateComposeTaskFailure struct {
	MaterialID int64
	RequestKey string
	Err        error
	Message    string
}

type CreateComposeTasksResult struct {
	Batch    *model.ComposeTaskBatch
	Replayed bool
	Created  []model.ComposeTask
	Failed   []CreateComposeTaskFailure
}

type ComposeTaskRepository interface {
	Find(int64) (model.ComposeTask, bool, error)
	List(repository.ComposeTaskFilter) ([]model.ComposeTask, error)
	CancelAudited(model.ComposeTask, int64, string) (bool, error)
	RequestComposeCancel(taskID, actorID int64, action string) (bool, error)
	Retry(model.ComposeTask, int64, string) (bool, error)
	ListAttempts(int64) ([]model.ComposeTaskAttempt, error)
}

type composeTaskStrategySource interface {
	Find(int64) (model.ComposeStrategy, bool, error)
	FindTemplate(int64, uint32) (model.ComposeTemplate, bool, error)
}

type ComposeTaskService struct {
	tasks      ComposeTaskRepository
	strategies composeTaskStrategySource
	operators  func() ([]identity.PublicUser, error)
}

func NewComposeTaskService(tasks ComposeTaskRepository, strategies composeTaskStrategySource) *ComposeTaskService {
	return &ComposeTaskService{tasks: tasks, strategies: strategies}
}

func wiredComposeTaskService() *ComposeTaskService {
	service := NewComposeTaskService(repository.ComposeTaskStore{}, repository.StrategyStore{})
	service.operators = identity.ListUsers
	return service
}

func ListComposeTasks(actor identity.PublicUser, input ListComposeTasksInput) ([]model.ComposeTask, error) {
	return wiredComposeTaskService().List(actor, input)
}

func GetComposeTask(actor identity.PublicUser, id int64) (model.ComposeTask, error) {
	return wiredComposeTaskService().Get(actor, id)
}

func CreateComposeTasks(actor identity.PublicUser, input CreateComposeTasksInput) (CreateComposeTasksResult, error) {
	return wiredComposeTaskService().Create(actor, input)
}

func CancelComposeTask(actor identity.PublicUser, id int64) (model.ComposeTask, error) {
	return wiredComposeTaskService().Cancel(actor, id)
}

func (s *ComposeTaskService) Retry(actor identity.PublicUser, id int64) (model.ComposeTask, error) {
	item, found, err := s.tasks.Find(id)
	if err != nil {
		return model.ComposeTask{}, err
	}
	if !found || !canReadComposeTask(actor, item) {
		return model.ComposeTask{}, ErrComposeTaskNotFound
	}
	if item.Status != model.ComposeTaskFailed || !model.RetryableComposeError(item.ErrorCode) {
		return model.ComposeTask{}, ErrComposeTaskNotRetryable
	}
	ok, err := s.tasks.Retry(item, int64(actor.ID), "compose_task.retry")
	if err != nil {
		return model.ComposeTask{}, err
	}
	stored, found, err := s.tasks.Find(id)
	if err != nil {
		return model.ComposeTask{}, err
	}
	if !found {
		return model.ComposeTask{}, ErrComposeTaskNotFound
	}
	if !ok && stored.Status != model.ComposeTaskPending {
		return model.ComposeTask{}, ErrComposeTaskNotRetryable
	}
	return s.withOperatorName(stored)
}

func (s *ComposeTaskService) ListAttempts(actor identity.PublicUser, id int64) ([]model.ComposeTaskAttempt, error) {
	if _, err := s.Get(actor, id); err != nil {
		return nil, err
	}
	items, err := s.tasks.ListAttempts(id)
	if err != nil {
		return nil, err
	}
	return items, nil
}

func RetryComposeTask(actor identity.PublicUser, id int64) (model.ComposeTask, error) {
	return wiredComposeTaskService().Retry(actor, id)
}

func ListComposeTaskAttempts(actor identity.PublicUser, id int64) ([]model.ComposeTaskAttempt, error) {
	return wiredComposeTaskService().ListAttempts(actor, id)
}

func (s *ComposeTaskService) Create(actor identity.PublicUser, input CreateComposeTasksInput) (CreateComposeTasksResult, error) {
	store, ok := s.tasks.(manualBatchRepository)
	if !ok {
		return CreateComposeTasksResult{}, ErrComposeTaskInvalid
	}
	return s.createManualBatch(actor, input, store)
}

func (s *ComposeTaskService) Get(actor identity.PublicUser, id int64) (model.ComposeTask, error) {
	item, found, err := s.tasks.Find(id)
	if err != nil {
		return model.ComposeTask{}, err
	}
	if !found || !canReadComposeTask(actor, item) {
		return model.ComposeTask{}, ErrComposeTaskNotFound
	}
	return s.withOperatorName(item)
}

func composeTaskFilter(actor identity.PublicUser, input ListComposeTasksInput) (repository.ComposeTaskFilter, error) {
	if actor.Status != identity.UserStatusEnabled {
		return repository.ComposeTaskFilter{}, ErrComposeTaskForbidden
	}
	filter := repository.ComposeTaskFilter{BatchID: input.BatchID, Search: strings.TrimSpace(input.Search), StrategyID: input.StrategyID, CreatedFrom: input.CreatedFrom, CreatedBefore: input.CreatedBefore}
	if input.TriggerType != "" {
		if input.TriggerType != "manual" && input.TriggerType != "scheduled" && input.TriggerType != "immediate" {
			return repository.ComposeTaskFilter{}, fmt.Errorf("%w: unknown trigger_type %s", ErrComposeTaskInvalid, input.TriggerType)
		}
		filter.TriggerType = input.TriggerType
	}
	if input.Status != "" {
		status := model.ComposeTaskStatus(input.Status)
		switch status {
		case model.ComposeTaskPending, model.ComposeTaskRunning, model.ComposeTaskSuccess, model.ComposeTaskFailed, model.ComposeTaskCancelled:
			filter.Status = status
		default:
			return repository.ComposeTaskFilter{}, fmt.Errorf("%w: unknown status %s", ErrComposeTaskInvalid, input.Status)
		}
	}
	scope, err := resolveComposeListScope(actor, input.TeamID, input.OperatorID, input.OperatorScope)
	if err != nil {
		if errors.Is(err, errComposeScopeForbidden) {
			return repository.ComposeTaskFilter{}, ErrComposeTaskForbidden
		}
		return repository.ComposeTaskFilter{}, fmt.Errorf("%w: %v", ErrComposeTaskInvalid, err)
	}
	filter.TeamID, filter.OperatorID, filter.IncludeUnownedCreatedBy = scope.TeamID, scope.OperatorID, scope.IncludeUnowned
	// Operators stay inside the categories they cover; seniors and admins see every
	// category of the team they are allowed to read.
	if actor.Role == identity.RoleOperator {
		filter.CategoryIDs = actor.CategoryIDs
		if len(filter.CategoryIDs) == 0 {
			filter.CategoryIDs = append(filter.CategoryIDs, 0)
		}
	}
	return filter, nil
}

func (s *ComposeTaskService) List(actor identity.PublicUser, input ListComposeTasksInput) ([]model.ComposeTask, error) {
	filter, err := composeTaskFilter(actor, input)
	if err != nil {
		return nil, err
	}
	items, err := s.tasks.List(filter)
	if err != nil {
		return nil, err
	}
	return s.withOperatorNames(items)
}

func (s *ComposeTaskService) withOperatorName(item model.ComposeTask) (model.ComposeTask, error) {
	items, err := s.withOperatorNames([]model.ComposeTask{item})
	if err != nil {
		return model.ComposeTask{}, err
	}
	return items[0], nil
}

func (s *ComposeTaskService) withOperatorNames(items []model.ComposeTask) ([]model.ComposeTask, error) {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if item.OperatorID != nil {
			ids = append(ids, *item.OperatorID)
		}
	}
	names, err := composeOperatorNameLookup(s.operators, ids)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].OperatorID != nil {
			items[i].OperatorName = names[*items[i].OperatorID]
		}
	}
	if store, ok := s.tasks.(interface {
		TaskLabels([]int64) ([]repository.TaskLabel, error)
	}); ok && len(items) > 0 {
		taskIDs := make([]int64, len(items))
		byID := map[int64]*model.ComposeTask{}
		for index := range items {
			taskIDs[index] = items[index].ID
			byID[items[index].ID] = &items[index]
		}
		labels, err := store.TaskLabels(taskIDs)
		if err != nil {
			return nil, err
		}
		thumbnailIDs := make([]int64, 0, len(labels))
		for _, label := range labels {
			if label.ThumbnailID > 0 {
				thumbnailIDs = append(thumbnailIDs, label.ThumbnailID)
			}
		}
		var urls map[int64]string
		if len(thumbnailIDs) > 0 {
			urls, err = files.SavedThumbnailURLs(database.DB(), thumbnailIDs)
		}
		if err != nil && !errors.Is(err, files.ErrNotFound) {
			return nil, err
		}
		for _, label := range labels {
			item := byID[label.ID]
			item.MaterialTitle = label.MaterialTitle
			item.StrategyName = label.StrategyName
			item.BatchName = label.BatchName
			item.OutputName = label.OutputName
			item.OutputThumbnailURL = urls[label.ThumbnailID]
		}
	}
	return items, loadTaskVideos(items)
}

// Cancel flips a pending task to cancelled, and asks the worker's controlled
// stop for a running one (spec §5.4): the running row keeps answering running
// with cancel_requested set until the worker has stopped FFmpeg and disposed
// its temp files. Reading and cancelling share the visibility gate — cancel
// needs no separate permission. When a conditional update writes nothing the
// task is reloaded and named by what it is now: gone answers not-found, a
// terminal row answers not-cancellable.
func (s *ComposeTaskService) Cancel(actor identity.PublicUser, id int64) (model.ComposeTask, error) {
	item, found, err := s.tasks.Find(id)
	if err != nil {
		return model.ComposeTask{}, err
	}
	if !found || !canReadComposeTask(actor, item) {
		return model.ComposeTask{}, ErrComposeTaskNotFound
	}
	switch item.Status {
	case model.ComposeTaskPending:
		ok, err := s.tasks.CancelAudited(item, int64(actor.ID), "compose_task.cancel")
		if err != nil {
			return model.ComposeTask{}, err
		}
		stored, found, err := s.tasks.Find(id)
		if err != nil {
			return model.ComposeTask{}, err
		}
		if !found {
			return model.ComposeTask{}, ErrComposeTaskNotFound
		}
		if !ok && stored.Status != model.ComposeTaskCancelled {
			return model.ComposeTask{}, ErrComposeTaskNotCancellable
		}
		return s.withOperatorName(stored)
	case model.ComposeTaskRunning:
		requested, err := s.tasks.RequestComposeCancel(id, int64(actor.ID), "compose_task.cancel")
		if err != nil {
			return model.ComposeTask{}, err
		}
		stored, found, err := s.tasks.Find(id)
		if err != nil {
			return model.ComposeTask{}, err
		}
		if !found {
			return model.ComposeTask{}, ErrComposeTaskNotFound
		}
		// The request writes nothing when the flag is already set (answered
		// by the reload) or the worker finished the row in between (terminal,
		// refused below). A running row without the flag after a refused
		// request is a state nothing should be able to produce.
		if stored.Status == model.ComposeTaskRunning && (requested || stored.CancelRequested) {
			return s.withOperatorName(stored)
		}
	}
	return model.ComposeTask{}, ErrComposeTaskNotCancellable
}

// canReadComposeTask scopes the page: admins see everything, seniors see
// every category of their team, operators only their own tasks inside the categories
// they cover.
func canReadComposeTask(actor identity.PublicUser, item model.ComposeTask) bool {
	if actor.Status != identity.UserStatusEnabled {
		return false
	}
	if actor.Role == identity.RoleAdmin {
		return true
	}
	if actor.TeamID == nil || int64(*actor.TeamID) != item.TeamID {
		return false
	}
	if actor.Role == identity.RoleSeniorOperator {
		return true
	}
	if actor.Role != identity.RoleOperator {
		return false
	}
	inCategory := false
	for _, categoryID := range actor.CategoryIDs {
		if categoryID == item.CategoryID {
			inCategory = true
		}
	}
	if !inCategory {
		return false
	}
	// Historical rows have no operator. Their creator still reaches them,
	// but the row is not attributed to the creator.
	return (item.OperatorID != nil && *item.OperatorID == int64(actor.ID)) || (item.OperatorID == nil && item.CreatedBy == int64(actor.ID))
}
