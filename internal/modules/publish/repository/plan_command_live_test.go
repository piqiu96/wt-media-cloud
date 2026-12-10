package repository_test

import (
	"encoding/json"
	"errors"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"strings"
	"testing"
	"time"
)

func TestPlanOriginalCommandNonApplicationRequiresLockedOldRevisionAndNoReceipt(t *testing.T) {
	s, p, bs, in, tasks := preparedPlan(t)
	old := in
	if e := s.DB.Model(&model.Plan{}).Where("id=?", p.ID).Update("revision", p.Revision+1).Error; e != nil {
		t.Fatal(e)
	}
	_, e := s.ProbePlanStart(p.ID, 9, old, "original")
	var proof *repo.PlanCommandNotApplied
	if !errors.As(e, &proof) || proof.CommandApplied || proof.RequestKey != old.RequestKey || proof.ExpectedRevision != old.ExpectedRevision || proof.CurrentRevision != p.Revision+1 {
		t.Fatalf("missing exact proof: %#v %v", proof, e)
	}
	if _, e = s.StartPlan(p.ID, 9, old, "original", tasks[bs[0].ID], time.Now()); !errors.As(e, &proof) {
		t.Fatalf("commit path lost proof %v", e)
	}
	in.ExpectedRevision++
	first, e := s.StartPlan(p.ID, 9, in, "winner", tasks[bs[0].ID], time.Now())
	if e != nil {
		t.Fatal(e)
	}
	if replay, e := s.ProbePlanStart(p.ID, 9, in, "winner"); e != nil || replay == nil || replay.Revision != first.Revision {
		t.Fatalf("receipt not replayed %v %v", replay, e)
	}
	if _, e = s.ProbePlanStart(p.ID, 9, in, "different"); errors.As(e, &proof) || !errors.Is(e, repo.ErrConflict) {
		t.Fatalf("same key changed body must be unknown %v", e)
	}
	old.RequestKey = "other-tab"
	if _, e = s.ProbePlanStart(p.ID, 9, old, "other"); !errors.As(e, &proof) {
		t.Fatalf("different key older request %v", e)
	}
	advance := model.PlanAdvanceInput{RequestKey: "next", ExpectedRevision: first.Revision, CurrentBatchID: bs[0].ID, NextBatchID: bs[1].ID, ExpectedBasisFingerprint: strings.Repeat("a", 64), Decision: "continue", Reason: "继续"}
	if e = s.DB.Model(&model.Plan{}).Where("id=?", p.ID).Update("revision", first.Revision+1).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = s.ProbePlanAdvance(p.ID, 9, advance, "next-digest", false); !errors.As(e, &proof) || proof.Command != "confirm-next" {
		t.Fatalf("old advance no proof %v", e)
	}
	if _, e = s.ProbePlanAdvance(p.ID, 9, advance, "next-digest", true); errors.As(e, &proof) {
		t.Fatalf("automatic must not sign proof %v", e)
	}
	for _, bad := range []string{"null", "{", `{"old":{"Digest":"x","Result":{}}}`} {
		if e = s.DB.Model(&model.Plan{}).Where("id=?", p.ID).Update("handoff_receipts_json", bad).Error; e != nil {
			if bad == "{" {
				continue
			}
			t.Fatal(e)
		}
		if _, e = s.ProbePlanAdvance(p.ID, 9, advance, "next-digest", false); errors.As(e, &proof) {
			t.Fatalf("corrupt map %q signed false", bad)
		}
	}
	if e = s.DB.Model(&model.Plan{}).Where("id=?", p.ID).Update("handoff_receipts_json", nil).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = s.ProbePlanAdvance(p.ID, 9, advance, "next-digest", false); errors.As(e, &proof) {
		t.Fatal("missing map signed false")
	}
}

func TestPlanOriginalAdvanceReceiptAlwaysWinsAndCommitRechecksAfterProbe(t *testing.T) {
	s, p, bs, tasks, now := settledPlan(t, 8, 2)
	state, e := s.PlanProgress(p.ID, now)
	if e != nil {
		t.Fatal(e)
	}
	in := model.PlanAdvanceInput{RequestKey: "next-original", ExpectedRevision: p.Revision, CurrentBatchID: bs[0].ID, NextBatchID: bs[1].ID, ExpectedBasisFingerprint: state.Basis.Fingerprint, Decision: "continue", Reason: "明确继续"}
	if r, e := s.ProbePlanAdvance(p.ID, 9, in, "original-digest", false); e != nil || r != nil {
		t.Fatalf("fresh probe %v %v", r, e)
	}
	result, e := s.AdvancePlan(p.ID, 9, in, "original-digest", tasks[bs[1].ID], false, now)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.ProbePlanAdvance(p.ID, 9, in, "original-digest", false)
	if e != nil || r == nil || r.Revision != result.Revision {
		t.Fatalf("lost replay %v %v", r, e)
	}
	var proof *repo.PlanCommandNotApplied
	if _, e = s.ProbePlanAdvance(p.ID, 9, in, "different", false); errors.As(e, &proof) || !errors.Is(e, repo.ErrConflict) {
		t.Fatalf("changed samekey not unknown %v", e)
	}
	in.RequestKey = "other-tab"
	if _, e = s.AdvancePlan(p.ID, 9, in, "other", nil, false, now); !errors.As(e, &proof) {
		t.Fatalf("advance commit did not check race %v", e)
	}
}

func TestPlanOriginalCommandProbeWaitsForParentThenProvesLosingRevision(t *testing.T) {
	s, p, _, in, _ := preparedPlan(t)
	tx := s.DB.Begin()
	defer tx.Rollback()
	if e := tx.Exec("SELECT id FROM publication_plan WHERE id=? FOR UPDATE", p.ID).Error; e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { _, e := s.ProbePlanStart(p.ID, 9, in, "digest"); done <- e }()
	select {
	case e := <-done:
		t.Fatalf("probe did not wait %v", e)
	case <-time.After(50 * time.Millisecond):
	}
	if e := tx.Model(&model.Plan{}).Where("id=?", p.ID).Update("revision", p.Revision+1).Error; e != nil {
		t.Fatal(e)
	}
	if e := tx.Commit().Error; e != nil {
		t.Fatal(e)
	}
	select {
	case e := <-done:
		var proof *repo.PlanCommandNotApplied
		if !errors.As(e, &proof) || proof.CurrentRevision != p.Revision+1 {
			t.Fatalf("stale lock snapshot %v", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("probe hung")
	}
}

func TestPlanOriginalCorruptStartReceiptCannotReplayOrProveAnotherKey(t *testing.T) {
	s, p, bs, in, tasks := preparedPlan(t)
	if _, e := s.StartPlan(p.ID, 9, in, "original", tasks[bs[0].ID], time.Now()); e != nil {
		t.Fatal(e)
	}
	p, _, e := s.GetPlan(p.ID)
	if e != nil {
		t.Fatal(e)
	}
	var fields map[string]json.RawMessage
	if e = json.Unmarshal(p.StartReceipt, &fields); e != nil {
		t.Fatal(e)
	}
	delete(fields, "batch_confirmations")
	partial, _ := json.Marshal(fields)
	for _, raw := range []string{`{}`, string(partial)} {
		if e = s.DB.Model(&model.Plan{}).Where("id=?", p.ID).Update("start_receipt_json", raw).Error; e != nil {
			t.Fatal(e)
		}
		for _, key := range []string{in.RequestKey, "other-tab"} {
			old := in
			old.RequestKey = key
			var proof *repo.PlanCommandNotApplied
			if r, e := s.ProbePlanStart(p.ID, 9, old, "original"); r != nil || errors.As(e, &proof) || !errors.Is(e, repo.ErrConflict) {
				t.Fatalf("corrupt receipt gave success/proof %v %v", r, e)
			}
		}
	}
}

func TestPlanOriginalReceiptConfirmationDefaultsNeverHideStorageDamage(t *testing.T) {
	s, p, bs, in, tasks := preparedPlan(t)
	if _, e := s.StartPlan(p.ID, 9, in, "original", tasks[bs[0].ID], time.Now()); e != nil {
		t.Fatal(e)
	}
	p, _, e := s.GetPlan(p.ID)
	if e != nil {
		t.Fatal(e)
	}
	original := append(json.RawMessage(nil), p.StartReceipt...)
	mutations := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing false", func(c map[string]any) { delete(c, "allow_shortfall") }},
		{"null false", func(c map[string]any) { c["allow_shortfall"] = nil }},
		{"wrong false type", func(c map[string]any) { c["allow_shortfall"] = "false" }},
		{"missing zero", func(c map[string]any) { delete(c["expected_shortfalls"].([]any)[0].(map[string]any), "shortfall") }},
		{"null zero", func(c map[string]any) { c["expected_shortfalls"].([]any)[0].(map[string]any)["shortfall"] = nil }},
		{"wrong zero type", func(c map[string]any) { c["expected_shortfalls"].([]any)[0].(map[string]any)["shortfall"] = "0" }},
		{"bad batch id", func(c map[string]any) { c["batch_id"] = "0" + c["batch_id"].(string) }},
		{"bad expected revision", func(c map[string]any) { c["expected_revision"] = "01" }},
		{"bad category id", func(c map[string]any) { c["expected_shortfalls"].([]any)[0].(map[string]any)["category_id"] = "01" }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			var decoded map[string]any
			if e := json.Unmarshal(original, &decoded); e != nil {
				t.Fatal(e)
			}
			tc.mutate(decoded["batch_confirmations"].([]any)[0].(map[string]any))
			damaged, _ := json.Marshal(decoded)
			if e := s.DB.Model(&model.Plan{}).Where("id=?", p.ID).Update("start_receipt_json", damaged).Error; e != nil {
				t.Fatal(e)
			}
			for _, key := range []string{in.RequestKey, "other-tab"} {
				old := in
				old.RequestKey = key
				var proof *repo.PlanCommandNotApplied
				if replay, e := s.ProbePlanStart(p.ID, 9, old, "original"); replay != nil || errors.As(e, &proof) || !errors.Is(e, repo.ErrConflict) {
					t.Fatalf("damaged receipt accepted key=%s replay=%v error=%v", key, replay, e)
				}
			}
		})
	}
	if e := s.DB.Model(&model.Plan{}).Where("id=?", p.ID).Update("start_receipt_json", original).Error; e != nil {
		t.Fatal(e)
	}
	if replay, e := s.ProbePlanStart(p.ID, 9, in, "original"); e != nil || replay == nil || replay.BatchConfirmations[0].AllowShortfall || replay.BatchConfirmations[0].ExpectedShortfalls[0].Shortfall != 0 {
		t.Fatalf("complete false/zero no longer replays %v %v", replay, e)
	}
}
