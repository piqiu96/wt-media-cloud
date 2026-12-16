package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"encoding/json"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

type ComposeScheduleRepository interface {
	DueStrategyIDs(time.Time) ([]int64, error)
	Run(repository.ScheduleRunOptions) (model.ComposeScheduleRun, bool, error)
	ListRunHistory(repository.ScheduleRunHistoryOptions) (model.ComposeScheduleRunHistoryPage, error)
}

type ComposeSchedulerService struct {
	store      ComposeScheduleRepository
	strategies interface {
		Find(int64) (model.ComposeStrategy, bool, error)
	}
	operators func() ([]identity.PublicUser, error)
	now       func() time.Time
}

func NewComposeSchedulerService(store ComposeScheduleRepository, strategies interface {
	Find(int64) (model.ComposeStrategy, bool, error)
}) *ComposeSchedulerService {
	return &ComposeSchedulerService{store: store, strategies: strategies, now: time.Now}
}

func RunDueComposeSchedules(now time.Time) (int, error) {
	return NewComposeSchedulerService(repository.ComposeScheduleStore{}, repository.StrategyStore{}).RunDue(now)
}

func RunComposeStrategyNow(actor identity.PublicUser, strategyID int64, requestKey string, previewTokens ...string) (model.ComposeScheduleRun, error) {
	service := NewComposeSchedulerService(repository.ComposeScheduleStore{}, repository.StrategyStore{})
	service.operators = identity.ListUsers
	return service.RunNow(actor, strategyID, requestKey, previewTokens...)
}

func ListComposeStrategyRunHistory(actor identity.PublicUser, strategyID int64, options repository.ScheduleRunHistoryOptions) (model.ComposeScheduleRunHistoryPage, error) {
	return NewComposeSchedulerService(repository.ComposeScheduleStore{}, repository.StrategyStore{}).RunHistory(actor, strategyID, options)
}

func (s *ComposeSchedulerService) RunHistory(actor identity.PublicUser, strategyID int64, options repository.ScheduleRunHistoryOptions) (model.ComposeScheduleRunHistoryPage, error) {
	if strategyID <= 0 || actor.Status != identity.UserStatusEnabled {
		return model.ComposeScheduleRunHistoryPage{}, ErrStrategyNotFound
	}
	strategy, found, err := s.strategies.Find(strategyID)
	if err != nil {
		return model.ComposeScheduleRunHistoryPage{}, err
	}
	if !found || !canReadStrategy(actor, strategy) {
		return model.ComposeScheduleRunHistoryPage{}, ErrStrategyNotFound
	}
	options.StrategyID = strategyID
	return s.store.ListRunHistory(options)
}

func (s *ComposeSchedulerService) RunDue(now time.Time) (int, error) {
	ids, err := s.store.DueStrategyIDs(now)
	if err != nil {
		return 0, err
	}
	processed := 0
	var failures []error
	for _, id := range ids {
		_, done, err := s.store.Run(repository.ScheduleRunOptions{ResolveTechnicalConfig: templateTechnicalConfig, StrategyID: id, Now: now, Validate: validateExecutionStrategy, NextRun: nextRunForStrategy})
		if err != nil {
			failures = append(failures, fmt.Errorf("strategy %d: %w", id, err))
			continue
		}
		if done {
			processed++
		}
	}
	return processed, errors.Join(failures...)
}

func (s *ComposeSchedulerService) RunNow(actor identity.PublicUser, strategyID int64, requestKey string, previewTokens ...string) (model.ComposeScheduleRun, error) {
	if !canManageStrategies(actor) {
		return model.ComposeScheduleRun{}, ErrStrategyForbidden
	}
	requestKey = strings.TrimSpace(requestKey)
	if len(requestKey) < 8 || len(requestKey) > 64 {
		return model.ComposeScheduleRun{}, fmt.Errorf("%w: request_key must be 8-64 characters", ErrStrategyInvalid)
	}
	strategy, found, err := s.strategies.Find(strategyID)
	if err != nil {
		return model.ComposeScheduleRun{}, err
	}
	if !found || !inCategoryScope(actor, strategy.TeamID, strategy.CategoryID) {
		return model.ComposeScheduleRun{}, ErrStrategyNotFound
	}
	if strategy.Status != model.ComposeStrategyEnabled {
		return model.ComposeScheduleRun{}, fmt.Errorf("%w: strategy is disabled", ErrStrategyInvalid)
	}
	operatorID := int64(0)
	if strategy.OperatorID != nil {
		operatorID = *strategy.OperatorID
	}
	if _, ok, err := resolveComposeOperator(s.operators, strategy.TeamID, strategy.CategoryID, operatorID); err != nil {
		return model.ComposeScheduleRun{}, err
	} else if !ok {
		return model.ComposeScheduleRun{}, fmt.Errorf("%w: strategy operator is unavailable", ErrStrategyInvalid)
	}
	if err := model.ValidateComposePriorityRules(strategy.PriorityRules); err != nil {
		return model.ComposeScheduleRun{}, fmt.Errorf("%w: %v", ErrStrategyInvalid, err)
	}
	if strategy.ExecutionMode == model.ComposeExecutionScheduled {
		if strategy.Schedule == nil {
			return model.ComposeScheduleRun{}, fmt.Errorf("%w: scheduled strategy has no plan", ErrStrategyInvalid)
		}
		if err := validateComposeSchedule(*strategy.Schedule); err != nil {
			return model.ComposeScheduleRun{}, err
		}
	}
	token := ""
	if len(previewTokens) > 0 {
		token = previewTokens[0]
	}
	result, processed, err := s.store.Run(repository.ScheduleRunOptions{ResolveTechnicalConfig: templateTechnicalConfig, StrategyID: strategyID, Now: s.now(), ManualKey: requestKey, Validate: validateExecutionStrategy, NextRun: nextRunForStrategy, PreviewToken: token})
	if err != nil {
		return model.ComposeScheduleRun{}, err
	}
	if !processed {
		return model.ComposeScheduleRun{}, fmt.Errorf("%w: strategy is not available", ErrStrategyInvalid)
	}
	return result, nil
}

// PreviewComposeStrategyExecution performs no mutation: only the confirmed command creates work.
func PreviewComposeStrategyExecution(actor identity.PublicUser, id int64) (repository.ComposeExecutionPreview, error) {
	if !canManageStrategies(actor) {
		return repository.ComposeExecutionPreview{}, ErrStrategyForbidden
	}
	strategy, err := GetComposeStrategy(actor, id)
	if err != nil {
		return repository.ComposeExecutionPreview{}, err
	}
	if strategy.Status != model.ComposeStrategyEnabled {
		return repository.ComposeExecutionPreview{}, fmt.Errorf("%w: strategy is disabled", ErrStrategyInvalid)
	}
	if err := validateExecutionStrategy(strategy); err != nil {
		return repository.ComposeExecutionPreview{}, err
	}
	return (repository.ComposeScheduleStore{}).Preview(strategy, time.Now().UTC())
}

func validateExecutionStrategy(s model.ComposeStrategy) error {
	groups := s.EffectiveOutputSettings()
	if len(groups) == 0 {
		return fmt.Errorf("%w: output settings invalid", ErrStrategyInvalid)
	}
	tpl, found, err := (repository.StrategyStore{}).FindTemplate(s.TemplateID, s.TemplateVersion)
	if err != nil {
		return err
	}
	if !found || tpl.Status != "active" {
		return ErrStrategyTemplateUnavailable
	}
	def, err := deployedTemplate(tpl.Code, tpl.Version)
	if err != nil || tpl.ExecutorID != def.ExecutorID || !sameJSON(tpl.Schema, def.Schema) {
		return ErrStrategyTemplateUnavailable
	}
	for _, g := range groups {
		raw, _ := json.Marshal(g.Params)
		if _, err := def.Executor.ValidateParams(raw); err != nil {
			return fmt.Errorf("%w: %s parameters invalid", ErrStrategyInvalid, g.Name)
		}
	}
	return nil
}
