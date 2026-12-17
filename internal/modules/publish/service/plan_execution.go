package service

import (
	"context"
	"errors"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"strings"
	"time"
	"unicode/utf8"
)

type PlanExecutionRepository interface {
	FinishPlan(uint64, int64, model.FinishPlanInput, time.Time) (model.Plan, error)
	ReconcileStoppedPlan(uint64, time.Time) error
	ControlPlan(uint64, int64, uint64, string, string, uint64, uint64, time.Time) (model.PlanCancelResult, error)
}
type PlanExecutionReadRepository interface {
	PlanProgress(uint64, time.Time) (repository.PlanProgress, error)
}

func (s *Service) planOwner(a identity.PublicUser, id uint64) (model.Plan, []model.Batch, error) {
	p, b, e := s.readPlan(a, id)
	if e == nil && !planOwn(a, p) {
		return model.Plan{}, nil, ErrNotFound
	}
	if e == nil && s.PlanExecutionRepo == nil {
		return model.Plan{}, nil, errors.New("plan execution unavailable")
	}
	return p, b, e
}

type PlanReasonInput struct {
	ExpectedRevision uint64 `json:"expected_revision,string"`
	Reason           string `json:"reason"`
}

func (s *Service) CancelPlan(a identity.PublicUser, id uint64, in PlanReasonInput) (any, error) {
	if in.ExpectedRevision == 0 || !validOptionalReason(in.Reason) {
		return nil, ErrInvalid
	}
	if _, _, err := s.planOwner(a, id); err != nil {
		return nil, err
	}
	out, err := s.PlanExecutionRepo.ControlPlan(id, int64(a.ID), in.ExpectedRevision, "cancel", strings.TrimSpace(in.Reason), 0, 0, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	detail, err := s.GetPlan(a, id)
	if err != nil {
		return nil, err
	}
	return map[string]any{"plan": detail.Plan, "affected_batch_ids": out.AffectedBatchIDs, "settling_batch_ids": out.SettlingBatchIDs}, nil
}

func (s *Service) ReconcileStoppingPlans(ctx context.Context) error {
	reader, ok := s.PlanRepo.(interface {
		StoppingPlanIDs(uint64, int) ([]uint64, error)
	})
	if !ok {
		return errors.New("plan settlement reads unavailable")
	}
	var after uint64
	var lastErr error
	for {
		ids, err := reader.StoppingPlanIDs(after, 100)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return lastErr
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return err
			}
			after = id
			if err := s.PlanExecutionRepo.ReconcileStoppedPlan(id, time.Now().UTC()); err != nil {
				lastErr = err
			}
		}
	}
}

func (s *Service) FinishPlan(a identity.PublicUser, id uint64, in model.FinishPlanInput) (PlanDetail, error) {
	if in.ExpectedRevision == 0 || in.ExpectedShortfalls == nil || in.EndReason != "achieved" && in.EndReason != "unmet" || in.EndReason == "unmet" && strings.TrimSpace(in.EndNote) == "" || utf8.RuneCountInString(in.EndNote) > 2000 {
		return PlanDetail{}, ErrInvalid
	}
	if _, _, e := s.planOwner(a, id); e != nil {
		return PlanDetail{}, e
	}
	if _, e := s.PlanExecutionRepo.FinishPlan(id, int64(a.ID), in, time.Now().UTC()); e != nil {
		return PlanDetail{}, e
	}
	return s.GetPlan(a, id)
}
