package repository_test

import (
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	service "github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	"slices"
	"testing"
	"time"
)

func TestPlanUnstartedBatchActionsMatchIndependentStartGuardWithoutTasks(t *testing.T) {
	// 模拟启动请求等待计划锁期间，计划编辑保存了一个新的原始批次。
	requestedAt := time.Now().UTC().Add(-time.Minute)
	s, p, bs, start, tasks := preparedPlan(t)
	team := identity.TeamID(7)
	owner := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, TeamID: &team, CategoryIDs: []identity.CategoryID{1}}
	svc := service.Service{PlanRepo: s.Store, BatchRepo: s.Store, PlanExecutionRepo: s}
	check := func(b model.Batch) {
		t.Helper()
		if !slices.Contains(b.AllowedActions, "start") || !slices.Contains(b.AllowedActions, "edit") || !slices.Contains(b.AllowedActions, "stop") {
			t.Fatalf("missing owner actions: %v", b.AllowedActions)
		}
	}
	for _, batch := range bs {
		detail, e := svc.GetBatch(owner, batch.ID)
		if e != nil {
			t.Fatal(e)
		}
		check(detail.Batch)
	}
	list, e := svc.ListBatches(owner, service.BatchFilter{Page: 1, PageSize: 10})
	if e != nil {
		t.Fatal(e)
	}
	if len(list.Items) != 2 {
		t.Fatal("configured plan batches not listed")
	}
	for _, b := range list.Items {
		check(b)
	}
	plan, e := svc.GetPlan(owner, p.ID)
	if e != nil {
		t.Fatal(e)
	}
	if slices.Contains(plan.Plan.AllowedActions, "start") || !slices.Contains(plan.Plan.AllowedActions, "execute") {
		t.Fatalf("unexpected plan actions: %v", plan.Plan.AllowedActions)
	}
	for _, b := range plan.Batches {
		check(b.Batch.Batch)
		if !slices.Contains(b.AllowedActions, "start") {
			t.Fatal("plan batch outer actions missing independent start")
		}
	}
	page, e := svc.PlanBatches(owner, p.ID, 1, 10, "", nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, b := range page.Items {
		check(b.Batch.Batch)
	}
	confirmation := start.BatchConfirmations[0]
	in := model.BatchStartInput{RequestKey: "independent-plan-bypass", ExpectedRevision: bs[0].Revision, IncludedRowKeys: confirmation.IncludedRowKeys, ExcludedRowKeys: confirmation.ExcludedRowKeys, AllowShortfall: confirmation.AllowShortfall, ExpectedShortfalls: confirmation.ExpectedShortfalls}
	var n int64
	if e = s.DB.Model(&model.Task{}).Count(&n).Error; e != nil || n != 0 {
		t.Fatalf("readonly projection created tasks: n=%d err=%v", n, e)
	}
	result, e := s.StartBatch(bs[0].ID, 9, in, "independent-start", tasks[bs[0].ID], requestedAt)
	if e != nil || len(result.TaskIDs) != 1 {
		t.Fatalf("independent start failed: %v %v", result, e)
	}
	parent, children, e := s.GetPlan(p.ID)
	if e != nil || parent.Status != "running" || parent.StartedAt == nil || children[1].StartedAt != nil || children[1].PlanFrozenAt != nil {
		t.Fatalf("independent start changed sibling or failed to start the plan: %v", e)
	}
	if parent.StartedAt.Before(children[1].CreatedAt) {
		t.Fatalf("pre-start sibling at %s would be mistaken for a makeup batch (plan start %s)", children[1].CreatedAt, parent.StartedAt)
	}
}
