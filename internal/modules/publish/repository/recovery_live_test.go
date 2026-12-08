package repository_test

import (
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
)

func unresolvedPublication(t *testing.T) (repo.ExecutionStore, model.Claim, model.Completion) {
	t.Helper()
	s, makeTask := ownedStore(t)
	c, packet := unresolvedPublicationFrom(t, s, makeTask(0))
	return s, c, packet
}

func unresolvedPublicationFrom(t *testing.T, s repo.ExecutionStore, v model.Task) (model.Claim, model.Completion) {
	t.Helper()
	now := time.Now().UTC()
	if _, e := s.Start(v, 1, 9, now); e != nil {
		t.Fatal(e)
	}
	c, e := s.Claim(9, "original", now)
	if e != nil || c == nil {
		t.Fatalf("%+v %v", c, e)
	}
	raw := json.RawMessage(`{"status":"uncertain","error_code":"LOST_RESPONSE","evidence":{"scene_closed":false}}`)
	hash, e := model.CompletionHash(1, raw)
	if e != nil {
		t.Fatal(e)
	}
	packet := model.Completion{AttemptID: c.Attempt.ID, Seq: 1, ResultHash: hash, Result: raw}
	if _, e = s.Complete(c.Task, 9, packet, now); e != nil {
		t.Fatal(e)
	}
	return *c, packet
}
func resolution(c model.Claim, v model.Task) model.ResultResolution {
	return model.ResultResolution{AttemptID: c.Attempt.ID, ExpectedRevision: v.Revision, Conclusion: "failed", Evidence: model.VerificationEvidence{PlatformUID: c.Attempt.Input.PlatformUID, Reason: "执行在上传前失败", Basis: "已检查原账号稿件及本机原尝试，确认没有可继续发布稿件，原执行进程与浏览器已经结束", SceneClosed: true, NoPublishableWork: true}}
}
func TestLiveFailedEditRequiresNoPlatformReceipt(t *testing.T) {
	s, makeTask := ownedStore(t)
	now := time.Now().UTC()
	pending := makeTask(0)
	if _, err := s.Start(pending, pending.Revision, 9, now); err != nil {
		t.Fatal(err)
	}
	claim, err := s.Claim(9, "automatic-safe-failure", now)
	if err != nil || claim == nil {
		t.Fatalf("claim: %+v %v", claim, err)
	}
	failOriginalAttempt(t, s, claim, now)
	failed, err := s.Get(claim.Task.ID)
	if err != nil || !failed.CanEditFailed {
		t.Fatalf("automatically verified failure: %+v %v", failed, err)
	}
	if err := s.DB.Model(&model.Task{}).Where("id=?", failed.ID).Update("platform_submission_id", "test-receipt").Error; err != nil {
		t.Fatal(err)
	}
	read, err := s.Get(failed.ID)
	if err != nil || read.CanEditFailed {
		t.Fatalf("receipt did not block edit: %+v %v", read, err)
	}
	if _, err := s.Edit(failed, failed.Revision); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("stale read did not block edit after receipt recorded: %v", err)
	}
}

func TestLiveFailedEditPreservesHistoryAndRetryUsesNewContent(t *testing.T) {
	s, claim, original := unresolvedPublication(t)
	current, err := s.Get(claim.Task.ID)
	if err != nil {
		t.Fatal(err)
	}
	changed := current
	changed.Content.Description = "修改后的内容"
	if _, err := s.Edit(changed, current.Revision); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("uncertain task edit: %v", err)
	}
	now := time.Now().UTC()
	if _, err := s.ResolveResult(current, 9, resolution(claim, current), now); err != nil {
		t.Fatal(err)
	}
	failed, err := s.Get(current.ID)
	if err != nil {
		t.Fatal(err)
	}
	owner := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{1}}
	rows, total, err := s.List(repo.Filter{Actor: owner, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(rows) != 1 || !rows[0].CanEditFailed || !failed.CanEditFailed {
		t.Fatalf("failed edit availability: list=%+v detail=%+v err=%v", rows, failed, err)
	}
	changed = failed
	changed.Content.Description = "修改后的内容"
	later := now.Add(time.Hour)
	changed.NotBefore = &later
	edited, err := s.Edit(changed, failed.Revision)
	if err != nil || edited.Status != model.StatusFailed || edited.Revision != failed.Revision+1 || edited.NotBefore != nil ||
		edited.CurrentAttemptID == nil || *edited.CurrentAttemptID != claim.Attempt.ID || edited.AttemptCount != 1 {
		t.Fatalf("saved failed task: %+v %v", edited, err)
	}
	if _, err := s.Edit(changed, failed.Revision); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("stale failed task edit: %v", err)
	}
	history, err := s.Attempt(edited.ID)
	if err != nil || len(history) != 1 || history[0].ResultHash == nil || *history[0].ResultHash != original.ResultHash ||
		history[0].Input.Content.Description != claim.Attempt.Input.Content.Description {
		t.Fatalf("original attempt changed: %+v %v", history, err)
	}
	if _, err := s.Retry(edited, edited.Revision, 9, now); err != nil {
		t.Fatal(err)
	}
	next, err := s.Claim(9, "edited-retry", now)
	if err != nil || next == nil || next.Attempt.AttemptNo != 2 || next.Attempt.Input.Content.Description != changed.Content.Description {
		t.Fatalf("retry did not freeze edited content: %+v %v", next, err)
	}
}

func TestLiveResultResolutionAndRetryKeepOriginalAttemptAndOccupancy(t *testing.T) {
	s, c, original := unresolvedPublication(t)
	v, _ := s.Get(c.Task.ID)
	now := time.Now().UTC()
	in := resolution(c, v)
	bad := in
	bad.Evidence.PlatformUID = "foreign"
	if _, e := s.ResolveResult(v, 9, bad, now); !errors.Is(e, repo.ErrConflict) {
		t.Fatalf("foreign UID accepted: %v", e)
	}
	if _, e := s.Retry(v, v.Revision, 9, now); !errors.Is(e, repo.ErrConflict) {
		t.Fatalf("unknown retry accepted: %v", e)
	}
	failed, e := s.ResolveResult(v, 9, in, now)
	if e != nil || failed.Status != "failed" {
		t.Fatalf("%+v %v", failed, e)
	}
	attempts, _ := s.Attempt(v.ID)
	if attempts[0].ResultHash == nil || *attempts[0].ResultHash != original.ResultHash || attempts[0].ResultStatus == nil || *attempts[0].ResultStatus != "uncertain" || attempts[0].ResolvedAt == nil {
		t.Fatalf("original result rewritten: %+v", attempts[0])
	}
	var wg sync.WaitGroup
	out := make(chan error, 2)
	for n := 0; n < 2; n++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := s.Retry(failed, failed.Revision, 9, now); out <- e }()
	}
	wg.Wait()
	close(out)
	success := 0
	for e := range out {
		if e == nil {
			success++
		} else if !errors.Is(e, repo.ErrConflict) {
			t.Fatal(e)
		}
	}
	if success != 1 {
		t.Fatalf("retry count=%d", success)
	}
	queued, _ := s.Get(v.ID)
	if queued.Status != "queued" || queued.AttemptCount != 1 || queued.CurrentAttemptID != nil {
		t.Fatalf("%+v", queued)
	}
	next, e := s.Claim(9, "retry", now)
	if e != nil || next == nil || next.Task.ID != v.ID || next.Attempt.ID == c.Attempt.ID || next.Attempt.AttemptNo != 2 {
		t.Fatalf("%+v %v", next, e)
	}
	old, e := s.OriginalAttempt(v.ID, c.Attempt.ID, 9)
	if e != nil || !old.SceneResolved || old.ResolvedStatus != "failed" || old.ResultHash == nil || *old.ResultHash != original.ResultHash {
		t.Fatalf("old acknowledgement lost: %+v %v", old, e)
	}
	if _, e := s.OriginalAttempt(v.ID, c.Attempt.ID, 10); !errors.Is(e, repo.ErrNotFound) {
		t.Fatalf("foreign owner can read: %v", e)
	}
	if _, e := s.Complete(next.Task, 9, original, now); e == nil {
		t.Fatal("historical report drove current task")
	}
	again, _ := s.Get(v.ID)
	if again.CurrentAttemptID == nil || *again.CurrentAttemptID != next.Attempt.ID || again.Status != "running" {
		t.Fatalf("late result changed current: %+v", again)
	}
	beginRecoverySubmission(t, s, next, now)
}
func TestLiveResolvedFailureStillRechecksResourcesAndStopBeforeRetry(t *testing.T) {
	s, c, _ := unresolvedPublication(t)
	v, _ := s.Get(c.Task.ID)
	now := time.Now().UTC()
	v, e := s.ResolveResult(v, 9, resolution(c, v), now)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.DB.Exec("UPDATE composite_outputs SET sha256=? WHERE id=?", "bad-digest", v.CompositeOutputID).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = s.Retry(v, v.Revision, 9, now); !errors.Is(e, repo.ErrConflict) {
		t.Fatalf("changed output accepted: %v", e)
	}
	current, _ := s.Get(v.ID)
	if current.Status != "failed" || current.Revision != v.Revision {
		t.Fatal("failed retry mutated task")
	}
	if e = s.DB.Exec("UPDATE publication_task SET cancel_requested_at=NOW(6) WHERE id=?", v.ID).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = s.Retry(v, v.Revision, 9, now); !errors.Is(e, repo.ErrConflict) {
		t.Fatalf("stopped retry accepted: %v", e)
	}
}

func TestLiveResolutionAuditFailureRollsBackAndUncertainKeepsHold(t *testing.T) {
	s, c, original := unresolvedPublication(t)
	v, _ := s.Get(c.Task.ID)
	now := time.Now().UTC()
	in := resolution(c, v)
	in.Conclusion = "uncertain"
	in.Evidence.SceneClosed = false
	in.Evidence.NoPublishableWork = false
	waiting, e := s.ResolveResult(v, 9, in, now)
	if e != nil || waiting.Status != "uncertain" || waiting.Revision != v.Revision+1 {
		t.Fatalf("%+v %v", waiting, e)
	}
	old, e := s.OriginalAttempt(v.ID, c.Attempt.ID, 9)
	if e != nil || old.SceneResolved || old.ResolvedStatus != "" {
		t.Fatalf("unknown scene was released: %+v %v", old, e)
	}
	if _, e = s.Retry(waiting, waiting.Revision, 9, now); !errors.Is(e, repo.ErrConflict) {
		t.Fatalf("unknown scene retried: %v", e)
	}
	if e = s.DB.Exec("DROP TABLE audit_logs").Error; e != nil {
		t.Fatal(e)
	}
	if _, e = s.ResolveResult(waiting, 9, resolution(c, waiting), now); e == nil {
		t.Fatal("audit failure ignored")
	}
	after, _ := s.Get(v.ID)
	attempts, _ := s.Attempt(v.ID)
	if after.Status != "uncertain" || after.Revision != waiting.Revision || attempts[0].ResolvedAt != nil || attempts[0].ResultHash == nil || *attempts[0].ResultHash != original.ResultHash {
		t.Fatalf("failed audit changed original state: %+v %+v", after, attempts)
	}
}

func TestLiveVerificationPreservesMaximumAllowedEvidence(t *testing.T) {
	s, c, _ := unresolvedPublication(t)
	v, _ := s.Get(c.Task.ID)
	in := resolution(c, v)
	in.Evidence.Reason = strings.Repeat("因", 200)
	in.Evidence.Basis = strings.Repeat("💡", 2000)
	if !in.Valid() {
		t.Fatal("contract-valid maximum evidence rejected")
	}
	failed, e := s.ResolveResult(v, 9, in, time.Now().UTC())
	if e != nil || failed.Status != "failed" {
		t.Fatalf("valid evidence did not persist: %v", e)
	}
	attempts, e := s.Attempt(v.ID)
	if e != nil || attempts[0].ResolutionNote == nil {
		t.Fatal(e)
	}
	var saved model.ResultResolution
	if e = json.Unmarshal([]byte(*attempts[0].ResolutionNote), &saved); e != nil || saved != in {
		t.Fatalf("verification evidence truncated: %v", e)
	}
}

// Same-scene verification serializes at its original Profile fence before task
// updates. Exactly one old revision may commit task, attempt and audit.
func TestLiveConcurrentResolutionUsesVersions(t *testing.T) {
	s, c, _ := unresolvedPublication(t)
	v, _ := s.Get(c.Task.ID)
	in := resolution(c, v)
	reached := make(chan struct{}, 2)
	release := make(chan struct{})
	if err := s.DB.Callback().Update().Before("gorm:update").Register("test:resolve-versions", func(tx *gorm.DB) {
		if tx.Statement.Table == "publication_task" {
			reached <- struct{}{}
			<-release
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer s.DB.Callback().Update().Remove("test:resolve-versions")
	result := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := s.ResolveResult(v, 9, in, time.Now().UTC()); result <- err }()
	}
	select {
	case <-reached:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("first resolver did not reach task update")
	}
	select {
	case <-reached:
		close(release)
		t.Fatal("same Profile resolver bypassed the original-scene fence")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	successes := 0
	for i := 0; i < 2; i++ {
		if err := <-result; err == nil {
			successes++
		} else if !errors.Is(err, repo.ErrConflict) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatalf("committed resolutions=%d", successes)
	}
	history, err := s.Attempt(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if history[0].ResolvedAt == nil || history[0].ResultHash == nil {
		t.Fatal("original result or resolution lost")
	}
}

func TestLiveUnconfirmedAutomaticResolutionKeepsOriginalSceneAndProfile(t *testing.T) {
	for _, conclusion := range []model.Status{model.StatusFailed, model.StatusReviewing, model.StatusPublished} {
		t.Run(string(conclusion), func(t *testing.T) {
			s, c, original := unresolvedPublication(t)
			v, err := s.Get(c.Task.ID)
			if err != nil {
				t.Fatal(err)
			}
			in := publicResolution(c, v)
			in.Conclusion = conclusion
			in.Evidence = model.VerificationEvidence{PlatformUID: c.Attempt.Input.PlatformUID}
			if conclusion != model.StatusPublished {
				in.PlatformWorkID, in.WorkURL, in.PublishedAt = "", "", nil
			}
			if conclusion == model.StatusFailed {
				in.PlatformSubmissionID = ""
			}
			if _, err := s.ResolveResult(v, 9, in, time.Now().UTC()); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("unconfirmed %s accepted: %v", conclusion, err)
			}
			after, err := s.Get(v.ID)
			if err != nil || after.Revision != v.Revision || after.Status != model.StatusUncertain || after.WorkID != nil {
				t.Fatalf("unconfirmed resolution changed task: status=%s revision=%d %v", after.Status, after.Revision, err)
			}
			state, err := s.OriginalAttempt(v.ID, c.Attempt.ID, 9)
			if err != nil || state.SceneResolved || state.ResultHash == nil || *state.ResultHash != original.ResultHash {
				t.Fatalf("original scene or result changed: %+v %v", state, err)
			}
			if err := repo.ProfileExecutionBusy(s.DB, strconv.FormatUint(c.Attempt.ProfileID, 10)); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("unconfirmed resolution released the Profile: %v", err)
			}
			if _, err := s.Retry(after, after.Revision, 9, time.Now().UTC()); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("unconfirmed resolution allowed retry: %v", err)
			}
		})
	}
}

func TestLiveOriginalAttemptRejectsLegacyFailureWithoutVerificationEvidence(t *testing.T) {
	s, c, original := unresolvedPublication(t)
	v, err := s.Get(c.Task.ID)
	if err != nil {
		t.Fatal(err)
	}
	in := resolution(c, v)
	in.Evidence.Reason, in.Evidence.Basis = "", ""
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := s.DB.Model(&model.Attempt{}).Where("id=?", c.Attempt.ID).UpdateColumns(map[string]any{
		"resolved_at": now, "resolved_by": 9, "resolution_note": string(raw),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Model(&model.Task{}).Where("id=?", v.ID).UpdateColumn("status", model.StatusFailed).Error; err != nil {
		t.Fatal(err)
	}
	state, err := s.OriginalAttempt(v.ID, c.Attempt.ID, 9)
	if err != nil || state.SceneResolved || state.TaskLogCleanupAllowed || state.ResultHash == nil || *state.ResultHash != original.ResultHash {
		t.Fatalf("unverified legacy note acknowledged original scene: %+v %v", state, err)
	}
	v, err = s.Get(v.ID)
	if err != nil || v.CanEditFailed {
		t.Fatalf("unverified legacy note enabled edit: %+v %v", v, err)
	}
	if _, err := s.Retry(v, v.Revision, 9, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("unverified legacy note enabled retry: %v", err)
	}
}

func TestLivePostSubmitFailureClaimsCannotReleaseOriginalOccupancy(t *testing.T) {
	for _, status := range []model.Status{model.StatusReviewing, model.StatusUncertain} {
		t.Run(string(status), func(t *testing.T) {
			s, makeTask := ownedStore(t)
			v := makeTask(0)
			now := time.Now().UTC()
			if _, err := s.Start(v, v.Revision, 9, now); err != nil {
				t.Fatal(err)
			}
			c, err := s.Claim(9, "post-submit", now)
			if err != nil || c == nil {
				t.Fatalf("claim: %+v %v", c, err)
			}
			if status == model.StatusReviewing {
				acceptanceReviewing(t, s, c, now)
			} else {
				beginRecoverySubmission(t, s, c, now)
				raw := json.RawMessage(`{"status":"uncertain","error_code":"LOST_RESPONSE","evidence":{}}`)
				hash, err := model.CompletionHash(3, raw)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = s.Complete(c.Task, 9, model.Completion{AttemptID: c.Attempt.ID, Seq: 3, ResultHash: hash, Result: raw}, now); err != nil {
					t.Fatal(err)
				}
			}
			v, err = s.Get(v.ID)
			if err != nil || v.Status != status {
				t.Fatalf("post-submit fixture status=%s %v", v.Status, err)
			}
			in := resolution(*c, v)
			if _, err = s.ResolveResult(v, 9, in, now); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("client failure assertion after %s accepted: %v", status, err)
			}
			after, err := s.Get(v.ID)
			if err != nil || after.Revision != v.Revision || after.Status != status {
				t.Fatalf("rejected assertion changed result: %s revision=%d %v", after.Status, after.Revision, err)
			}
			// Replay a legacy failure note produced by an older server.
			raw, err := json.Marshal(in)
			if err != nil {
				t.Fatal(err)
			}
			if err = s.DB.Model(&model.Attempt{}).Where("id=?", c.Attempt.ID).UpdateColumns(map[string]any{
				"resolved_at": now, "resolved_by": 9, "resolution_note": string(raw),
			}).Error; err != nil {
				t.Fatal(err)
			}
			if err = s.DB.Model(&model.Task{}).Where("id=?", v.ID).UpdateColumn("status", model.StatusFailed).Error; err != nil {
				t.Fatal(err)
			}
			v, err = s.Get(v.ID)
			if err != nil || v.CanEditFailed || v.ManualPublishReady {
				t.Fatalf("legacy failure advertised unsafe actions: edit=%v manual=%v %v", v.CanEditFailed, v.ManualPublishReady, err)
			}
			if _, err = s.Retry(v, v.Revision, 9, now); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("legacy failure allowed retry: %v", err)
			}
			if _, err = s.Abandon(v, 9, model.Abandonment{AttemptID: c.Attempt.ID, ExpectedRevision: v.Revision, Evidence: in.Evidence}, now); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("legacy failure allowed abandonment: %v", err)
			}
			if _, err = s.Create(task("duplicate-after-submit", v.CompositeOutputID, 1)); !errors.Is(err, repo.ErrOccupied) {
				t.Fatalf("original output occupancy was lost: %v", err)
			}
		})
	}
}

func TestLiveLegacyRetryWithDetachedAttemptCannotBeClaimed(t *testing.T) {
	for _, history := range []string{"accepted", "published", "submission-permitted", "result-unknown"} {
		t.Run(history, func(t *testing.T) {
			s, makeTask := executionStore(t)
			now := time.Now().UTC()
			v := makeTask("legacy-retry", 42, "legacy-uid")
			if _, err := s.Start(v, v.Revision, 9, now); err != nil {
				t.Fatal(err)
			}
			c, err := s.Claim(9, "original", now)
			if err != nil || c == nil {
				t.Fatalf("original claim: %v", err)
			}
			if history == "accepted" || history == "published" {
				acceptanceReviewing(t, s, c, now)
				status := model.StatusReviewing
				if history == "published" {
					status = model.StatusPublished
				}
				// Verify the historical result is sufficient even if the old
				// permit time and the task's mirrored receipt are missing.
				if err := s.DB.Model(&c.Attempt).UpdateColumns(map[string]any{"result_status": status, "submit_started_at": nil}).Error; err != nil {
					t.Fatal(err)
				}
			} else {
				seq := uint64(1)
				if history == "submission-permitted" {
					beginRecoverySubmission(t, s, c, now)
					seq = 3
				}
				raw := json.RawMessage(`{"status":"uncertain","error_code":"LOST_RESPONSE","evidence":{}}`)
				hash, err := model.CompletionHash(seq, raw)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = s.Complete(c.Task, 9, model.Completion{AttemptID: c.Attempt.ID, Seq: seq, ResultHash: hash, Result: raw}, now); err != nil {
					t.Fatal(err)
				}
			}
			in := resolution(*c, c.Task)
			if history == "result-unknown" {
				in.Evidence.Reason, in.Evidence.Basis = "", ""
			}
			raw, err := json.Marshal(in)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Model(&c.Attempt).UpdateColumns(map[string]any{"resolved_at": now, "resolved_by": 9, "resolution_note": string(raw)}).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Model(&model.ProfileUse{}).Where("attempt_id=?", c.Attempt.ID).Update("released_at", now).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.DB.Model(&v).UpdateColumns(map[string]any{
				"status": model.StatusQueued, "current_attempt_id": nil, "accepted_at": nil, "platform_submission_id": nil,
			}).Error; err != nil {
				t.Fatal(err)
			}
			if next, err := s.Claim(9, "legacy-automatic-retry", now); err != nil || next != nil {
				t.Fatalf("automatic claim reopened legacy retry: %+v %v", next, err)
			}
			for _, status := range []model.Status{model.StatusPending, model.StatusQueued} {
				at := now.Add(2 * time.Hour).Truncate(time.Minute)
				if err := s.DB.Model(&v).UpdateColumns(map[string]any{"status": status, "scheduled_publish_at": at}).Error; err != nil {
					t.Fatal(err)
				}
				current, err := s.Get(v.ID)
				if err != nil {
					t.Fatal(err)
				}
				req := model.ManualClaimRequest{ExpectedRevision: current.Revision, RequestKey: "legacy-manual-" + string(status), Capacity: acceptanceCapacity}
				if next, err := s.ManualClaim(v.ID, 9, req, now); !errors.Is(err, repo.ErrConflict) || next != nil {
					t.Fatalf("manual claim reopened legacy %s retry: %+v %v", status, next, err)
				}
			}
			attempts, err := s.Attempt(v.ID)
			if err != nil || len(attempts) != 1 || attempts[0].ID != c.Attempt.ID {
				t.Fatalf("blocked claims changed original history: %+v %v", attempts, err)
			}
			var activeUses int64
			if err := s.DB.Model(&model.ProfileUse{}).Where("publication_id=? AND released_at IS NULL", v.ID).Count(&activeUses).Error; err != nil || activeUses != 0 {
				t.Fatalf("blocked claims left active reservations: %d %v", activeUses, err)
			}
			if _, err := s.Create(task("duplicate-legacy-retry", v.CompositeOutputID, 1)); !errors.Is(err, repo.ErrOccupied) {
				t.Fatalf("legacy retry lost same-platform occupancy: %v", err)
			}
			other := makeTask("unrelated-task", 43, "legacy-uid")
			if _, err := s.Start(other, other.Revision, 9, now); err != nil {
				t.Fatal(err)
			}
			next, err := s.ClaimWithCapabilities(9, "claim-past-legacy-retry", acceptanceCapacity, []string{"baidu"}, []string{"baidu"}, now)
			if err != nil || next == nil || next.Task.ID != other.ID {
				t.Fatalf("blocked retry hid the unrelated queued task: %+v %v", next, err)
			}
		})
	}
}

func TestLiveLegacyPreclaimedRetryCannotReceiveSubmissionPermission(t *testing.T) {
	for _, manual := range []bool{false, true} {
		name := "automatic"
		if manual {
			name = "manual"
		}
		t.Run(name, func(t *testing.T) {
			s, first, _ := unresolvedPublication(t)
			now := time.Now().UTC()
			v, err := s.Get(first.Task.ID)
			if err != nil {
				t.Fatal(err)
			}
			failed, err := s.ResolveResult(v, 9, resolution(first, v), now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Retry(failed, failed.Revision, 9, now); err != nil {
				t.Fatal(err)
			}
			second, err := s.Claim(9, "safe-intervening-retry", now)
			if err != nil || second == nil {
				t.Fatalf("safe retry claim: %+v %v", second, err)
			}
			failOriginalAttempt(t, s, second, now)
			failed, err = s.Get(v.ID)
			if err != nil {
				t.Fatal(err)
			}
			var last *model.Claim
			if manual {
				last, err = s.ManualClaim(v.ID, 9, model.ManualClaimRequest{ExpectedRevision: failed.Revision, RequestKey: "preclaimed-manual",
					Capacity: acceptanceCapacity}, now)
			} else {
				if _, err := s.Retry(failed, failed.Revision, 9, now); err != nil {
					t.Fatal(err)
				}
				last, err = s.Claim(9, "preclaimed-automatic", now)
			}
			if err != nil || last == nil || last.Attempt.AttemptNo != 3 {
				t.Fatalf("fixture did not claim the third attempt: %+v %v", last, err)
			}
			input := last.Attempt.Input
			report := model.ExecutionReport{AttemptID: last.Attempt.ID, Seq: 1, Stage: model.AttemptStageReady, PlatformUID: input.PlatformUID,
				BitProfileID: input.BitProfileID, VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256,
				PortraitCoverSHA256: input.PortraitCoverSHA256, SpaceCoverSHA256: input.SpaceCoverSHA256}
			if _, err := s.Report(last.Task, 9, report, true, now); err != nil {
				t.Fatal(err)
			}
			// Simulate the older server having treated a permitted first attempt
			// as safe before granting the two later claims.
			if err := s.DB.Model(&first.Attempt).UpdateColumn("submit_started_at", now).Error; err != nil {
				t.Fatal(err)
			}
			report.Seq, report.Stage = 2, model.AttemptStageSubmitting
			ack, err := s.Report(last.Task, 9, report, true, now)
			if !errors.Is(err, repo.ErrConflict) || ack.AllowSubmit || ack.AllowManualHandoff {
				t.Fatalf("unsafe older history permitted submission or handoff: %+v %v", ack, err)
			}
			attempts, err := s.Attempt(v.ID)
			if err != nil || len(attempts) != 3 || attempts[2].Stage != model.AttemptStageReady || attempts[2].SubmitStartedAt != nil {
				t.Fatalf("denied report changed the submission gate: %+v %v", attempts, err)
			}
			result, err := json.Marshal(model.ExecutionResult{Status: model.StatusFailed, ErrorCode: "UNSUBMITTED_TEST",
				Evidence: model.ResultEvidence{SceneClosed: true, NotSubmitted: true, PlatformUID: input.PlatformUID,
					BitProfileID: input.BitProfileID, VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256,
					PortraitCoverSHA256: input.PortraitCoverSHA256, SpaceCoverSHA256: input.SpaceCoverSHA256}})
			if err != nil {
				t.Fatal(err)
			}
			hash, err := model.CompletionHash(2, result)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Complete(last.Task, 9, model.Completion{AttemptID: last.Attempt.ID, Seq: 2, ResultHash: hash, Result: result}, now); err != nil {
				t.Fatal(err)
			}
			failed, err = s.Get(v.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Retry(failed, failed.Revision, 9, now); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("safe close of latest attempt reopened earlier unsafe submission: %v", err)
			}
			in := resolution(*last, failed)
			if _, err := s.Abandon(failed, 9, model.Abandonment{AttemptID: last.Attempt.ID, ExpectedRevision: failed.Revision, Evidence: in.Evidence}, now); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("safe close of latest attempt released earlier unsafe submission: %v", err)
			}
			if _, err := s.Create(task("duplicate-preclaimed-retry", v.CompositeOutputID, 1)); !errors.Is(err, repo.ErrOccupied) {
				t.Fatalf("preclaimed retry lost same-platform occupancy: %v", err)
			}
		})
	}
}

func beginRecoverySubmission(t *testing.T, s repo.ExecutionStore, c *model.Claim, now time.Time) {
	t.Helper()
	in := c.Attempt.Input
	report := model.ExecutionReport{AttemptID: c.Attempt.ID, Seq: 1, Stage: model.AttemptStageReady, PlatformUID: in.PlatformUID,
		BitProfileID: in.BitProfileID, VideoSHA256: in.VideoSHA256, CoverSHA256: in.CoverSHA256,
		PortraitCoverSHA256: in.PortraitCoverSHA256, SpaceCoverSHA256: in.SpaceCoverSHA256}
	if _, err := s.Report(c.Task, 9, report, true, now); err != nil {
		t.Fatal(err)
	}
	report.Seq, report.Stage = 2, model.AttemptStageSubmitting
	ack, err := s.Report(c.Task, 9, report, true, now)
	if err != nil || ack.AllowSubmit != in.AutomaticallySubmits() || ack.AllowManualHandoff == in.AutomaticallySubmits() {
		t.Fatalf("submit gate: %+v %v", ack, err)
	}
}

func TestLiveClosedManualCanSupplementFirstReviewReceipt(t *testing.T) {
	s, makeTask := ownedStore(t)
	now := time.Now().UTC()
	v := makeTask(0)
	c, err := s.ManualClaim(v.ID, 9, model.ManualClaimRequest{ExpectedRevision: v.Revision, RequestKey: "first-review-receipt", Capacity: acceptanceCapacity}, now)
	if err != nil {
		t.Fatal(err)
	}
	beginRecoverySubmission(t, s, c, now)
	input := c.Attempt.Input
	raw, err := json.Marshal(model.ExecutionResult{Status: model.StatusUncertain, Evidence: model.ResultEvidence{
		PlatformUID: input.PlatformUID, BitProfileID: input.BitProfileID, VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256,
		PortraitCoverSHA256: input.PortraitCoverSHA256, SpaceCoverSHA256: input.SpaceCoverSHA256}})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := model.CompletionHash(3, raw)
	if err != nil {
		t.Fatal(err)
	}
	packet := model.Completion{AttemptID: c.Attempt.ID, Seq: 3, ResultHash: hash, Result: raw}
	if _, err = s.Complete(c.Task, 9, packet, now); err != nil {
		t.Fatal(err)
	}
	v, err = s.Get(v.ID)
	if err != nil || v.Status != model.StatusUncertain || v.PlatformSubmissionID != nil {
		t.Fatalf("manual handoff status=%s receipt=%v %v", v.Status, v.PlatformSubmissionID, err)
	}
	owner := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{1}}
	recovery := service.RecoveryService{Repo: s}
	in := model.ResultResolution{AttemptID: c.Attempt.ID, ExpectedRevision: v.Revision, Conclusion: model.StatusReviewing,
		TargetURL: "https://baijiahao.baidu.com/builder/preview/s?id=123456", Evidence: model.VerificationEvidence{PlatformUID: input.PlatformUID}}
	if _, err = recovery.Resolve(owner, v.ID, in); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("open scene accepted first receipt: %v", err)
	}
	packet.SceneClosed = true
	if _, err = s.Complete(c.Task, 9, packet, now); err != nil {
		t.Fatal(err)
	}
	saved, err := recovery.Resolve(owner, v.ID, in)
	if err != nil || saved.Status != model.StatusReviewing || saved.PlatformSubmissionID == nil || *saved.PlatformSubmissionID != "123456" ||
		saved.CurrentAttemptID == nil || *saved.CurrentAttemptID != c.Attempt.ID || saved.AttemptCount != 1 {
		t.Fatalf("first receipt did not attach to the original closed attempt: %s %v", saved.Status, err)
	}
	failed := resolution(*c, saved)
	if _, err = recovery.Resolve(owner, v.ID, failed); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("closed scene alone allowed post-handoff failure: %v", err)
	}
	checkAt := time.Now().UTC().Add(time.Second)
	check, err := s.ClaimPublicCheck(9, checkAt)
	if err != nil || check == nil || check.Attempt.ID != c.Attempt.ID || *check.Task.PlatformSubmissionID != "123456" {
		t.Fatalf("verification did not target the new original receipt: %+v %v", check, err)
	}
	in.ExpectedRevision = saved.Revision
	in.TargetURL = "https://baijiahao.baidu.com/builder/preview/s?id=123457"
	if _, err = recovery.Resolve(owner, v.ID, in); !errors.Is(err, service.ErrInvalid) {
		t.Fatalf("second receipt overwrote original: %v", err)
	}
	state, err := s.OriginalAttempt(v.ID, c.Attempt.ID, 9)
	if err != nil || !state.SceneResolved || state.ResolvedStatus != model.StatusReviewing || state.ResultHash == nil || *state.ResultHash != hash {
		t.Fatalf("original result did not replay unchanged: %+v %v", state, err)
	}
	if _, err = s.Create(task("duplicate-review-supplement", v.CompositeOutputID, 1)); !errors.Is(err, repo.ErrOccupied) {
		t.Fatalf("original output occupancy was lost: %v", err)
	}
}

func TestLiveScheduledFailureRequiresOwnerDeadlineAndStoredPlatformRejection(t *testing.T) {
	s, makeTask := executionStore(t)
	at := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Minute)
	now := at.Add(-48 * time.Hour)
	task := makeTask("scheduled-rejection", 42, "12345")
	content := model.Content{Title: "预约作品", CoverFileID: 1, SpaceCoverFileID: 2, Confirmed: true,
		Bilibili: &model.BilibiliContent{PartitionID: 1008, PartitionName: "游戏", Tags: []string{"游戏"}, Visibility: "public"}}
	rawContent, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Model(&task).UpdateColumns(map[string]any{"platform": "bilibili", "scheduled_publish_at": at, "content_json": string(rawContent)}).Error; err != nil {
		t.Fatal(err)
	}
	task, err = s.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Start(task, task.Revision, 9, now); err != nil {
		t.Fatal(err)
	}
	c, err := s.ClaimWithCapabilities(9, "scheduled-failure", acceptanceCapacity, []string{"bilibili"}, []string{"bilibili"}, now)
	if err != nil || c == nil {
		t.Fatalf("schedule-capable claim: %+v %v", c, err)
	}
	packet := scheduledCompletion(t, s, c, now)
	if _, err = s.Complete(c.Task, 9, packet, now); err != nil {
		t.Fatal(err)
	}
	v, err := s.Get(c.Task.ID)
	if err != nil || v.Status != model.StatusScheduled {
		t.Fatalf("schedule was not accepted: %+v %v", v, err)
	}
	owner := identity.PublicUser{ID: 9, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{1}}
	svc := service.Service{Repo: s}
	open, err := svc.Get(owner, v.ID)
	if err != nil || open.AllowedActions == nil || slices.Contains(*open.AllowedActions, "resolve") {
		t.Errorf("scheduled task with open original scene projected resolve: %+v %v", open.AllowedActions, err)
	}
	cutoff := at.Add(model.PublicCheckLifetime)
	assertion := resolution(*c, v)
	if _, err = s.ResolveResult(v, 9, assertion, cutoff); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("open original scene accepted after deadline: %v", err)
	}
	packet.SceneClosed = true
	if _, err = s.Complete(c.Task, 9, packet, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ResolveResult(v, 9, assertion, cutoff); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("client assertion substituted for stored platform evidence: %v", err)
	}

	checkAt := at.Add(time.Minute)
	checkActor := model.CheckActor{UserID: 9, SessionID: "scheduled-recovery", Current: true}
	var lastReport model.PublicCheckReport
	for _, result := range []struct {
		lookup, reason, basis string
		retryable             *bool
	}{
		{lookup: "not_found", reason: "原账号暂未找到指定稿件", basis: "原账号登录已验证，B 站单稿详情返回未找到该投稿 ID"},
		{lookup: "blocked", reason: "原稿件未通过，请到 B 站创作中心核对", basis: "B 站单稿详情 aid=1882371730190912814，mid=12345，state=-2，no_public=0，ptime=缺失", retryable: new(bool)},
	} {
		if err = s.SchedulePublicCheck(checkAt); err != nil {
			t.Fatal(err)
		}
		got, err := s.ClaimPublicCheckV2(checkActor, model.CheckClaimInput{RequestKey: result.lookup, Capacity: acceptanceCapacity,
			WindowFreeCheck: true, SupportsScheduledPublish: true, SupportedPlatforms: []string{"bilibili"}}, checkAt)
		claim, ok := got.(model.PublicCheckClaim)
		if err != nil || !ok {
			t.Fatalf("scheduled check claim: %+v %v", got, err)
		}
		report := model.PublicCheckReport{ReservationID: claim.ReservationID, Generation: claim.Generation,
			ProfileDisposition: "untouched", LookupResult: result.lookup, Retryable: result.retryable,
			Observation: model.ResultResolution{AttemptID: c.Attempt.ID, ExpectedRevision: claim.ExpectedRevision, Conclusion: model.StatusUncertain,
				Evidence: model.VerificationEvidence{PlatformUID: "12345", Reason: result.reason, Basis: result.basis}}}
		lastReport = report
		if ack, err := s.ObservePublication(claim.Task, 9, report, checkAt); err != nil || !ack.Released {
			t.Fatalf("scheduled check report: %+v %v", ack, err)
		}
		v, err = s.Get(v.ID)
		if err != nil {
			t.Fatal(err)
		}
		if result.lookup == "not_found" {
			assertion.ExpectedRevision = v.Revision
			if _, err = s.ResolveResult(v, 9, assertion, cutoff); !errors.Is(err, repo.ErrConflict) {
				t.Fatalf("not_found check allowed failed settlement: %v", err)
			}
			checkAt = *v.NextCheckAt
		}
	}
	in := model.ResultResolution{AttemptID: c.Attempt.ID, ExpectedRevision: v.Revision, Conclusion: model.StatusFailed,
		Evidence: model.VerificationEvidence{PlatformUID: "12345", Basis: "可选备注"}}
	if _, err = s.ResolveResult(v, 9, in, cutoff.Add(-time.Microsecond)); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("early failure accepted: %v", err)
	}
	if _, err = s.ResolveResult(v, 99, in, cutoff); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("manager failure accepted: %v", err)
	}
	s.PlanClock = func() time.Time { return cutoff }
	recovery := service.RecoveryService{Repo: s}
	before, beforeErr := svc.Get(owner, v.ID)
	if beforeErr != nil || before.AllowedActions == nil || !slices.Contains(*before.AllowedActions, "resolve") {
		t.Errorf("standalone scheduled task did not expose resolve: %+v %v", before.AllowedActions, beforeErr)
	}
	rows, count, listErr := svc.List(owner, repo.Filter{Page: 1, PageSize: 10})
	if listErr != nil || count != 1 || len(rows) != 1 || rows[0].AllowedActions == nil || !slices.Contains(*rows[0].AllowedActions, "resolve") {
		t.Errorf("standalone task list did not expose scheduled resolve: count=%d %v", count, listErr)
	}
	failed, err := recovery.Resolve(owner, v.ID, in)
	if err != nil || failed.Status != model.StatusFailed || failed.Revision != v.Revision+1 || failed.NextCheckAt != nil || failed.CheckStoppedAt == nil ||
		failed.PlatformSubmissionID == nil || *failed.PlatformSubmissionID != "1882371730190912814" {
		t.Fatalf("stored platform rejection did not settle: status=%s revision=%d %v", failed.Status, failed.Revision, err)
	}
	if _, err = s.ResolveResult(v, 9, in, cutoff); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("stale settlement replay accepted: %v", err)
	}
	if ack, err := s.ObservePublication(failed, 9, lastReport, cutoff); err != nil || !ack.Released {
		t.Fatalf("stored observation replay after settlement: %+v %v", ack, err)
	}
	if replay, err := s.Complete(c.Task, 9, packet, cutoff); err != nil || replay.TaskStatus != model.StatusFailed || replay.ResultHash == nil || *replay.ResultHash != packet.ResultHash {
		t.Fatalf("replayed original receipt changed settlement: %+v %v", replay, err)
	}
	state, err := s.OriginalAttempt(v.ID, c.Attempt.ID, 9)
	if err != nil || !state.SceneResolved || state.ResolvedStatus != model.StatusScheduled || state.ResultHash == nil || *state.ResultHash != packet.ResultHash {
		t.Fatalf("original schedule receipt changed: %+v %v", state, err)
	}
	var audited int64
	if err = s.DB.Table("audit_logs").Where(`action='publication.resolve' AND target_id=?
		AND JSON_EXTRACT(summary_json, '$.observation_id') IS NOT NULL
		AND JSON_UNQUOTE(JSON_EXTRACT(summary_json, '$.operator_note'))=?`, strconv.FormatUint(v.ID, 10), in.Evidence.Basis).Count(&audited).Error; err != nil || audited != 1 {
		t.Fatalf("settlement did not preserve the machine observation and operator note in audit: %d %v", audited, err)
	}
	projected, projectionErr := svc.Get(owner, failed.ID)
	if projectionErr != nil || projected.ManualPublishReady || projected.CanEditFailed {
		t.Errorf("accepted scheduled failure is editable or eligible for manual publish: %+v %v", projected, projectionErr)
	}
	assertNoActions := func(source string, task model.Task) {
		t.Helper()
		raw, err := json.Marshal(task)
		if err != nil {
			t.Fatal(err)
		}
		var response struct {
			AllowedActions json.RawMessage `json:"allowed_actions"`
		}
		if err := json.Unmarshal(raw, &response); err != nil {
			t.Fatal(err)
		}
		if string(response.AllowedActions) != "[]" {
			t.Errorf("%s allowed_actions = %q, want []", source, response.AllowedActions)
		}
	}
	assertNoActions("standalone detail", projected)
	rows, count, listErr = svc.List(owner, repo.Filter{Page: 1, PageSize: 10})
	if listErr != nil || count != 1 || len(rows) != 1 || rows[0].ID != failed.ID {
		t.Fatalf("standalone task list after settlement: count=%d %v", count, listErr)
	}
	assertNoActions("standalone list", rows[0])
	if _, err = recovery.Copy(owner, failed.ID, failed.Revision); !errors.Is(err, service.ErrConflict) {
		t.Errorf("accepted scheduled failure copy: got %v, want conflict", err)
	}
	abandon := model.Abandonment{AttemptID: c.Attempt.ID, ExpectedRevision: failed.Revision, Evidence: assertion.Evidence}
	if _, err = s.Abandon(failed, 9, abandon, cutoff); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("accepted receipt released output by abandonment: %v", err)
	}
	if _, err = s.Retry(failed, failed.Revision, 9, cutoff); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("accepted receipt allowed another automated submission: %v", err)
	}
	if _, err = s.ManualClaim(failed.ID, 9, model.ManualClaimRequest{ExpectedRevision: failed.Revision, RequestKey: "duplicate-manual",
		Capacity: acceptanceCapacity}, cutoff); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("accepted receipt allowed another manual submission: %v", err)
	}
}
