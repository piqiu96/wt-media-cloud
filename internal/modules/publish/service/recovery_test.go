package service

import (
	"errors"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"strings"
	"testing"
	"time"
)

type recoveryFake struct {
	RecoveryRepository
	task          model.Task
	writes, reads int
	resolved      model.ResultResolution
}

func (f *recoveryFake) Get(uint64) (model.Task, error) { return f.task, nil }
func (f *recoveryFake) ResolveResult(v model.Task, a int64, in model.ResultResolution, n time.Time) (model.Task, error) {
	f.writes++
	f.resolved = in
	return v, nil
}
func (f *recoveryFake) Retry(v model.Task, r uint64, a int64, n time.Time) (model.Task, error) {
	f.writes++
	return v, nil
}
func (f *recoveryFake) OriginalAttempt(task, attempt uint64, user int64) (model.OriginalAttemptState, error) {
	f.reads++
	return model.OriginalAttemptState{AttemptID: attempt}, nil
}
func TestRecoveryRequiresCurrentScopeAndNeverUsesAnOldResultAsAuthorization(t *testing.T) {
	f := &recoveryFake{task: model.Task{ID: 1, OperatorID: 3, CategoryID: 4, TeamID: 1, Platform: "baidu"}}
	s := RecoveryService{Repo: f}
	owner := identity.PublicUser{ID: 3, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{4}}
	in := model.ResultResolution{AttemptID: 2, ExpectedRevision: 3, Conclusion: "uncertain", Evidence: model.VerificationEvidence{PlatformUID: "original", Reason: "等待人工核对", Basis: "平台安全验证尚未完成，保留原尝试待核实"}}
	for _, actor := range []identity.PublicUser{{ID: 99, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: owner.CategoryIDs}, {ID: 3, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}, {ID: 3, Role: identity.RoleOperator, Status: identity.UserStatusDisabled, CategoryIDs: owner.CategoryIDs}} {
		if _, e := s.Resolve(actor, 1, in); !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
		if _, e := s.Retry(actor, 1, 3); !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
	}
	if f.writes != 0 {
		t.Fatal("foreign or disabled user reached write")
	}
	bad := in
	bad.Evidence.Basis = strings.Repeat("据", 2001)
	if _, e := s.Resolve(owner, 1, bad); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := s.Resolve(owner, 1, in); e != nil || f.writes != 1 {
		t.Fatal(e)
	}
	f.task.Platform = "douyin"
	if _, e := s.Retry(owner, 1, 3); !errors.Is(e, ErrClosed) {
		t.Fatal(e)
	}
	f.task.Platform = "baidu"
	if _, e := s.Retry(owner, 1, 0); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := s.Retry(owner, 1, 3); e != nil || f.writes != 2 {
		t.Fatal(e)
	}
	for _, ids := range [][3]uint64{{0, 1, 2}, {3, 0, 2}, {3, 1, 0}} {
		if _, e := s.OriginalAttempt(int64(ids[0]), ids[1], ids[2]); !errors.Is(e, ErrInvalid) {
			t.Fatal(e)
		}
	}
	if _, e := s.OriginalAttempt(3, 1, 2); e != nil || f.reads != 1 || f.writes != 2 {
		t.Fatal("original read changed authorization")
	}
}

func (f *recoveryFake) Cancel(v model.Task, in model.Cancellation, actor int64, now time.Time) (model.Task, error) {
	f.writes++
	return v, nil
}
func (f *recoveryFake) Abandon(v model.Task, actor int64, in model.Abandonment, now time.Time) (model.Task, error) {
	f.writes++
	return v, nil
}
func TestTerminationRechecksCurrentPermissionAndInput(t *testing.T) {
	f := &recoveryFake{task: model.Task{ID: 1, OperatorID: 3, CategoryID: 4, TeamID: 1, Platform: "baidu"}}
	s := RecoveryService{Repo: f}
	owner := identity.PublicUser{ID: 3, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{4}}
	in := model.Abandonment{AttemptID: 2, ExpectedRevision: 3, Evidence: model.VerificationEvidence{PlatformUID: "original", Reason: "原资源无法恢复", Basis: "已检查原账号和旧进程，没有可继续发布稿件，原现场已结束", SceneClosed: true, NoPublishableWork: true}}
	for _, actor := range []identity.PublicUser{{ID: 99, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: owner.CategoryIDs}, {ID: 3, Role: identity.RoleOperator, Status: identity.UserStatusDisabled, CategoryIDs: owner.CategoryIDs}, {ID: 3, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}} {
		if _, err := s.Cancel(actor, 1, model.Cancellation{ExpectedRevision: 3, Reason: "停止当前安排"}); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := s.Abandon(actor, 1, in); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	if f.writes != 0 {
		t.Fatal("unauthorized mutation")
	}
	if _, err := s.Cancel(owner, 1, model.Cancellation{Reason: "停止当前安排"}); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	invalid := in
	invalid.Evidence.SceneClosed = false
	if _, err := s.Abandon(owner, 1, invalid); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := s.Cancel(owner, 1, model.Cancellation{ExpectedRevision: 3, Reason: "停止当前安排"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Abandon(owner, 1, in); err != nil {
		t.Fatal(err)
	}
	if f.writes != 2 {
		t.Fatalf("writes=%d", f.writes)
	}
}

func TestManualResolutionAcceptsMinimalInputsAndPreservesOriginalReceipt(t *testing.T) {
	const baiduWork = "https://mbd.baidu.com/newspage/data/videolanding?nid=sv_7000395122085014122"
	const baiduReceipt = "https://baijiahao.baidu.com/builder/preview/s?id=1882371730190912814"
	const biliWork = "https://www.bilibili.com/video/av117590282275872"
	at := time.Now().Add(-time.Minute)
	owner := identity.PublicUser{ID: 3, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{4}}
	for _, test := range []struct {
		name, platform, existingReceipt, workURL, targetURL, inputReceipt, inputWorkID string
		conclusion                                                                     model.Status
		verified                                                                       bool
		receipt, workID, canonical                                                     string
		invalid                                                                        bool
	}{
		{name: "Baidu with captured receipt", platform: "baidu", existingReceipt: "1882371730190912814", workURL: baiduWork + "&share=1", conclusion: model.StatusPublished, receipt: "1882371730190912814", workID: "7000395122085014122", canonical: baiduWork},
		{name: "Baidu historical attempt", platform: "baidu", workURL: baiduWork, conclusion: model.StatusPublished, workID: "7000395122085014122", canonical: baiduWork},
		{name: "Bilibili BV", platform: "bilibili", workURL: "https://www.bilibili.com/video/BV135WM6uE4A/?spm_id_from=1", conclusion: model.StatusPublished, receipt: "117590282275872", workID: "117590282275872", canonical: biliWork},
		{name: "Bilibili av", platform: "bilibili", workURL: biliWork, conclusion: model.StatusPublished, receipt: "117590282275872", workID: "117590282275872", canonical: biliWork},
		{name: "Review via link", platform: "baidu", targetURL: baiduReceipt + "&share=1", conclusion: model.StatusReviewing, verified: true, receipt: "1882371730190912814", canonical: baiduReceipt},
		{name: "Review via receipt", platform: "baidu", inputReceipt: "1882371730190912814", conclusion: model.StatusReviewing, verified: true, receipt: "1882371730190912814"},
		{name: "Failed input delegates evidence lookup", platform: "baidu", conclusion: model.StatusFailed},
		{name: "Minimal review delegates matching receipt and closure checks", platform: "baidu", inputReceipt: "1882371730190912814", conclusion: model.StatusReviewing, receipt: "1882371730190912814"},
		{name: "Review requires one input", platform: "baidu", conclusion: model.StatusReviewing, invalid: true},
		{name: "Reject preview as work", platform: "baidu", workURL: baiduReceipt, conclusion: model.StatusPublished, invalid: true},
		{name: "Reject duplicate nid", platform: "baidu", workURL: baiduWork + "&nid=sv_1", conclusion: model.StatusPublished, invalid: true},
		{name: "Reject foreign host", platform: "bilibili", workURL: "https://www.bilibili.com.example/video/BV135WM6uE4A", conclusion: model.StatusPublished, invalid: true},
		{name: "Reject different captured receipt", platform: "baidu", existingReceipt: "2", inputReceipt: "1", workURL: baiduWork, conclusion: model.StatusPublished, invalid: true},
		{name: "Reject conflicting work ID", platform: "baidu", inputWorkID: "1", workURL: baiduWork, conclusion: model.StatusPublished, invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := &recoveryFake{task: model.Task{ID: 1, OperatorID: 3, CategoryID: 4, TeamID: 1, Platform: test.platform, PlatformAccountUID: "original"}}
			if test.existingReceipt != "" {
				f.task.PlatformSubmissionID = &test.existingReceipt
			}
			s := RecoveryService{Repo: f}
			in := model.ResultResolution{AttemptID: 2, ExpectedRevision: 3, Conclusion: test.conclusion, WorkURL: test.workURL, TargetURL: test.targetURL, PlatformSubmissionID: test.inputReceipt, PlatformWorkID: test.inputWorkID, Evidence: model.VerificationEvidence{PlatformUID: "original"}}
			if test.conclusion == model.StatusPublished {
				in.PublishedAt = &at
			}
			if test.verified {
				in.Evidence = model.VerificationEvidence{PlatformUID: "original", Reason: "核实原稿", Basis: "已在原发布账号后台核实原稿件状态", SceneClosed: true, WorkMatched: true}
			}
			_, err := s.Resolve(owner, 1, in)
			if test.invalid {
				if !errors.Is(err, ErrInvalid) || f.writes != 0 {
					t.Fatalf("invalid resolution reached write: %v", err)
				}
				return
			}
			got := f.resolved
			if err != nil || f.writes != 1 || got.PlatformSubmissionID != test.receipt || got.PlatformWorkID != test.workID || (test.conclusion == model.StatusPublished && got.WorkURL != test.canonical) || (test.conclusion == model.StatusReviewing && got.TargetURL != test.canonical) {
				t.Fatalf("unexpected resolution: %+v, error: %v", got, err)
			}
		})
	}
}
