package service

import (
	"context"
	"encoding/json"
	"errors"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	outputmodel "github.com/wt-media/wt-media-cloud/internal/modules/production/model"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"reflect"
	"testing"
)

type candidateTasks struct {
	*memoryTasks
	entries        []model.OutputOccupancy
	unavailableIDs []int64
	unavailableErr error
	excludeBatchID uint64
	err            error
	called         bool
	platform       string
	requested      []int64
}

func (r *candidateTasks) PlatformUnavailableOutputIDs(platform string, excludeBatchID uint64) ([]int64, error) {
	r.platform = platform
	r.excludeBatchID = excludeBatchID
	return r.unavailableIDs, r.unavailableErr
}

func (r *candidateTasks) OutputOccupancies(platform string, ids []int64) ([]model.OutputOccupancy, error) {
	r.called = true
	r.platform = platform
	r.requested = ids
	return r.entries, r.err
}
func (r *candidateTasks) List(Filter) ([]model.Task, int64, error) {
	panic("candidate occupancy must not read a publication page")
}
func TestOutputCandidatesUseProductionScopeAndGlobalOccupancy(t *testing.T) {
	for _, actor := range []identity.PublicUser{{Role: identity.RoleOperator}, {Role: identity.RoleSeniorOperator}, {Role: identity.RoleAdmin}} {
		role := actor.Role
		t.Run(string(role), func(t *testing.T) {
			s, a, _ := fixture()
			a.Role = role
			repo := &candidateTasks{memoryTasks: s.Repo.(*memoryTasks), entries: []model.OutputOccupancy{{OutputID: 129, Hard: true}, {OutputID: 130, BatchID: 88, BatchName: "隔离批次", OperatorID: int64(a.ID)}}}
			s.Repo = repo
			input := production.ListComposeOutputsInput{Page: 8, PageSize: 10, Search: "source", Platform: "baidu"}
			s.OutputPage = func(_ context.Context, actor identity.PublicUser, got production.ListComposeOutputsInput) (OutputPage, error) {
				want := input
				if role == identity.RoleSeniorOperator {
					want.CategoryIDs = a.CategoryIDs
				}
				if !reflect.DeepEqual(actor, a) || !reflect.DeepEqual(got, want) {
					t.Fatalf("production actor or filters changed: %+v %+v", actor, got)
				}
				return OutputPage{Items: []outputmodel.CompositeOutput{{ID: 129}, {ID: 130}, {ID: 131}}, Total: 83, Page: 8, PageSize: 10}, nil
			}
			page, err := s.OutputCandidates(context.Background(), a, input)
			if err != nil || page.Total != 83 || page.Page != 8 || len(page.Items) != 3 || !page.Items[0].Occupied || !page.Items[1].Occupied || page.Items[2].Occupied {
				t.Fatalf("page=%+v err=%v", page, err)
			}
			if page.Items[0].OccupancyStatus != "hard_occupied" || page.Items[0].ReservedBatch != nil || page.Items[1].OccupancyStatus != "soft_reserved" || page.Items[1].ReservedBatch == nil || page.Items[1].ReservedBatch.ID != 88 || page.Items[2].OccupancyStatus != "none" {
				t.Fatalf("incorrect occupancy projection: %+v", page.Items)
			}
			repo.entries[1].OperatorID++
			other, err := s.OutputCandidates(context.Background(), a, input)
			if err != nil || other.Items[1].OccupancyStatus != "soft_reserved" || other.Items[1].ReservedBatch != nil {
				t.Fatalf("foreign batch identity leaked: %+v %v", other, err)
			}
			if repo.platform != "baidu" || !reflect.DeepEqual(repo.requested, []int64{129, 130, 131}) {
				t.Fatalf("wrong batch: %+v", repo)
			}
			raw, _ := json.Marshal(page)
			var body map[string]any
			_ = json.Unmarshal(raw, &body)
			for _, row := range body["items"].([]any) {
				if _, ok := row.(map[string]any)["task_id"]; ok {
					t.Fatal("occupying task identity leaked")
				}
			}
		})
	}
}
func TestOutputCandidatesFailClosedOnProviderOrOccupancyReadFailure(t *testing.T) {
	s, a, _ := fixture()
	repo := &candidateTasks{memoryTasks: s.Repo.(*memoryTasks)}
	s.Repo = repo
	in := production.ListComposeOutputsInput{Page: 1, PageSize: 10, Platform: "baidu"}
	s.OutputPage = func(context.Context, identity.PublicUser, production.ListComposeOutputsInput) (OutputPage, error) {
		return OutputPage{}, production.ErrComposeOutputForbidden
	}
	if _, err := s.OutputCandidates(context.Background(), a, in); !errors.Is(err, production.ErrComposeOutputForbidden) || repo.called {
		t.Fatalf("production denial bypassed: %v %+v", err, repo)
	}
	s.OutputPage = func(context.Context, identity.PublicUser, production.ListComposeOutputsInput) (OutputPage, error) {
		return OutputPage{Items: []outputmodel.CompositeOutput{{ID: 131}}}, nil
	}
	repo.err = errors.New("database unavailable")
	if page, err := s.OutputCandidates(context.Background(), a, in); !errors.Is(err, repo.err) || len(page.Items) > 0 {
		t.Fatalf("unknown occupancy shown as available: %+v %v", page, err)
	}
}

func TestPublicationOutputNarrowsSeniorCategoryBeforeProductionPagination(t *testing.T) {
	svc, actor, _ := fixture()
	actor.Role = identity.RoleSeniorOperator
	actor.CategoryIDs = []identity.CategoryID{1}
	repo := &candidateTasks{memoryTasks: svc.Repo.(*memoryTasks)}
	svc.Repo = repo
	input := production.ListComposeOutputsInput{Page: 1, PageSize: 1, Platform: "baidu", OutputIDs: []int64{90, 91}}
	svc.OutputPage = func(_ context.Context, _ identity.PublicUser, got production.ListComposeOutputsInput) (OutputPage, error) {
		if !reflect.DeepEqual(got.CategoryIDs, []identity.CategoryID{1}) || !reflect.DeepEqual(got.OutputIDs, input.OutputIDs) {
			return OutputPage{Items: []outputmodel.CompositeOutput{{ID: 90, CategoryID: 2}}, Total: 2, Page: 1, PageSize: 1}, nil
		}
		return OutputPage{Items: []outputmodel.CompositeOutput{{ID: 91, CategoryID: 1}}, Total: 1, Page: 1, PageSize: 1}, nil
	}
	page, err := svc.OutputCandidates(context.Background(), actor, input)
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].CompositeOutputID != 91 {
		t.Fatalf("category not applied before pagination: %+v %v", page, err)
	}
	input.CategoryID = 2
	if _, err = svc.OutputCandidates(context.Background(), actor, input); !errors.Is(err, ErrNotFound) {
		t.Fatalf("explicit unauthorized category: %v", err)
	}
}

func TestOutputCandidatesOnlyAvailableFiltersBeforePagination(t *testing.T) {
	svc, actor, _ := fixture()
	repo := &candidateTasks{
		memoryTasks:    svc.Repo.(*memoryTasks),
		unavailableIDs: []int64{10, 20},
	}
	svc.Repo = repo
	var captured production.ListComposeOutputsInput
	svc.OutputPage = func(_ context.Context, _ identity.PublicUser, got production.ListComposeOutputsInput) (OutputPage, error) {
		captured = got
		return OutputPage{Items: []outputmodel.CompositeOutput{{ID: 30}}, Total: 1, Page: 1, PageSize: 10}, nil
	}
	page, err := svc.OutputCandidates(context.Background(), actor, production.ListComposeOutputsInput{
		Page:           1,
		PageSize:       10,
		Platform:       "baidu",
		OnlyAvailable:  true,
		ExcludeBatchID: 42,
	})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != 30 {
		t.Fatalf("unexpected page: %+v err=%v", page, err)
	}
	if repo.excludeBatchID != 42 || captured.VideoStatus != "ready" || !captured.ExcludeArchived || !reflect.DeepEqual(captured.ExcludeOutputIDs, []int64{10, 20}) {
		t.Fatalf("only_available filters not forwarded: repo=%+v captured=%+v", repo, captured)
	}
	repo.unavailableErr = errors.New("unavailable lookup failed")
	if _, err := svc.OutputCandidates(context.Background(), actor, production.ListComposeOutputsInput{Page: 1, PageSize: 10, Platform: "baidu", OnlyAvailable: true}); !errors.Is(err, repo.unavailableErr) {
		t.Fatalf("expected unavailable error to fail closed, got %v", err)
	}
}
