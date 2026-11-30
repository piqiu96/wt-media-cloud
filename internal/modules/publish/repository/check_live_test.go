package repository_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	workmodel "github.com/wt-media/wt-media-cloud/internal/modules/work/model"
	"gorm.io/gorm"
)

func reviewingPublication(t *testing.T) (repo.ExecutionStore, model.Claim, model.Task) {
	t.Helper()
	s, c, _ := unresolvedPublication(t)
	return s, c, resolveReviewingPublication(t, s, c)
}

func resolveReviewingPublication(t *testing.T, s repo.ExecutionStore, c model.Claim) model.Task {
	t.Helper()
	v, _ := s.Get(c.Task.ID)
	in := publicResolution(c, v)
	in.Conclusion = model.StatusReviewing
	in.PlatformWorkID = ""
	in.WorkURL = ""
	in.PublishedAt = nil
	in.Evidence.PubliclyAccessible = false
	v, err := s.ResolveResult(v, 9, in, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestLivePublicCheckIsReadOnlyUntilCrediblePublicReport(t *testing.T) {
	s, c, v := reviewingPublication(t)
	before, _ := s.Attempt(v.ID)
	now := time.Now().UTC()
	if err := s.SchedulePublicCheck(now); err != nil {
		t.Fatal(err)
	}
	if claim, err := s.ClaimPublicCheck(10, now); err != nil || claim != nil {
		t.Fatal("foreign check admitted")
	}
	check, err := s.ClaimPublicCheck(9, now)
	if err != nil || check == nil {
		t.Fatalf("claim %+v %v", check, err)
	}
	if check.Generation != 1 || check.ExpectedRevision != v.Revision || check.Attempt.ID != c.Attempt.ID {
		t.Fatal("wrong original check")
	}
	if again, err := s.ClaimPublicCheck(9, now); err != nil || again != nil {
		t.Fatal("immediate duplicate check")
	}
	in := model.PublicCheckReport{Generation: check.Generation, Observation: model.ResultResolution{AttemptID: c.Attempt.ID, ExpectedRevision: check.ExpectedRevision, Conclusion: model.StatusUncertain, Evidence: model.VerificationEvidence{PlatformUID: c.Attempt.Input.PlatformUID, Reason: "暂时不可访问", Basis: "原投稿仍在核验，当前公开页未取得可加载媒体证据，保持审核中"}}}
	ack, err := s.ObservePublication(v, 9, in, now)
	if err != nil || ack.Generation != check.Generation {
		t.Fatalf("observation %+v %v", ack, err)
	}
	current, _ := s.Get(v.ID)
	if current.Status != model.StatusReviewing || current.WorkID != nil || current.PlatformSubmissionID == nil || *current.PlatformSubmissionID != *v.PlatformSubmissionID || current.LastCheckedAt == nil {
		t.Fatal("unavailable became failure or success")
	}
	if _, err = s.ObservePublication(current, 9, in, now); err != nil {
		t.Fatalf("original reply not replayable %v", err)
	}
	again, _ := s.Get(v.ID)
	if again.Revision != current.Revision {
		t.Fatal("duplicate observation changed task")
	}
	changed := in
	changed.Observation.Evidence.Reason = "changed"
	if _, err = s.ObservePublication(current, 9, changed, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatal("observation overwritten")
	}
	after, _ := s.Attempt(v.ID)
	if !reflect.DeepEqual(before, after) || current.AttemptCount != 1 {
		t.Fatal("read check rewrote original attempt")
	}
}
func TestLivePublicCheckGenerationFencesAndPublicWorkIsAtomic(t *testing.T) {
	s, c, v := reviewingPublication(t)
	original, _ := s.Attempt(v.ID)
	now := time.Now().UTC()
	s.SchedulePublicCheck(now)
	first, err := s.ClaimPublicCheck(9, now)
	if err != nil || first == nil {
		t.Fatal(err)
	}
	later, err := s.ClaimPublicCheck(9, now.Add(6*time.Minute))
	if err != nil || later == nil || later.Generation != 2 {
		t.Fatal("read-only check cannot recover next cycle")
	}
	report := model.PublicCheckReport{Generation: first.Generation, Observation: publicResolution(c, v)}
	if _, err = s.ObservePublication(v, 9, report, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatal("stale generation accepted")
	}
	report.Generation = later.Generation
	bad := report
	bad.Observation.Evidence.PubliclyAccessible = false
	if _, err = s.ObservePublication(v, 9, bad, now); err == nil {
		t.Fatal("preview alone became public")
	}
	s.DB.Exec("CREATE TRIGGER check_audit_failure BEFORE INSERT ON audit_logs FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='intentional check audit failure'")
	if _, err = s.ObservePublication(v, 9, report, now); err == nil {
		t.Fatal("audit failure committed")
	}
	current, _ := s.Get(v.ID)
	var count int64
	s.DB.Model(&model.PublicationObservation{}).Count(&count)
	if current.Revision != v.Revision || current.WorkID != nil || count != 0 {
		t.Fatal("partial public observation")
	}
	s.DB.Exec("DROP TRIGGER check_audit_failure")
	if _, err = s.ObservePublication(v, 9, report, now); err != nil {
		t.Fatal(err)
	}
	current, _ = s.Get(v.ID)
	var works []workmodel.Work
	s.DB.Find(&works)
	if current.Status != model.StatusPublished || current.WorkID == nil || len(works) != 1 || !current.PublishedAt.Equal(*report.Observation.PublishedAt) {
		t.Fatal("public work not associated")
	}
	after, _ := s.Attempt(v.ID)
	if !reflect.DeepEqual(original, after) {
		t.Fatal("periodic observation rewrote original result or manual note")
	}
	if _, err = s.ObservePublication(current, 9, report, now); err != nil {
		t.Fatal("lost public observation reply cannot be confirmed")
	}
}

func TestLivePeriodicAndManualPublicResultCannotOverwriteEachOther(t *testing.T) {
	s, c, v := reviewingPublication(t)
	now := time.Now().UTC()
	if err := s.SchedulePublicCheck(now); err != nil {
		t.Fatal(err)
	}
	check, err := s.ClaimPublicCheck(9, now)
	if err != nil || check == nil {
		t.Fatal(err)
	}
	in := publicResolution(c, v)
	report := model.PublicCheckReport{Generation: check.Generation, Observation: in}
	type outcome struct {
		periodic bool
		err      error
	}
	result := make(chan outcome, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := s.ObservePublication(v, 9, report, now)
		result <- outcome{true, err}
	}()
	go func() { defer wg.Done(); _, err := s.ResolveResult(v, 9, in, now); result <- outcome{false, err} }()
	wg.Wait()
	close(result)
	success := 0
	periodicWon := false
	for r := range result {
		if r.err == nil {
			success++
			periodicWon = r.periodic
		} else if !errors.Is(r.err, repo.ErrConflict) {
			t.Fatal(r.err)
		}
	}
	if success != 1 {
		t.Fatalf("successful public transitions=%d", success)
	}
	var works, observations int64
	s.DB.Model(&workmodel.Work{}).Count(&works)
	s.DB.Model(&model.PublicationObservation{}).Count(&observations)
	if works != 1 || (periodicWon && observations != 1) || (!periodicWon && observations != 0) {
		t.Fatal("partial or duplicate public result")
	}
}

func TestLiveNewCheckClaimFencesAnObservationAlreadyBeingValidated(t *testing.T) {
	s, c, v := reviewingPublication(t)
	now := time.Now().UTC()
	s.SchedulePublicCheck(now)
	first, err := s.ClaimPublicCheck(9, now)
	if err != nil || first == nil {
		t.Fatal(err)
	}
	other := s
	entered, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	read := s.ReadInput
	s.ReadInput = func(tx *gorm.DB, task model.Task) (model.ExecutionInput, error) {
		value, err := read(tx, task)
		close(entered)
		<-release
		return value, err
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.ObservePublication(v, 9, model.PublicCheckReport{Generation: first.Generation, Observation: publicResolution(c, v)}, now)
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("observation did not reach validation")
	}
	later, err := other.ClaimPublicCheck(9, now.Add(6*time.Minute))
	if err != nil || later == nil || later.Generation != 2 {
		t.Fatalf("next check %+v %v", later, err)
	}
	close(release)
	if err = <-done; !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("older observation committed after new generation: %v", err)
	}
	current, _ := s.Get(v.ID)
	var count int64
	s.DB.Model(&model.PublicationObservation{}).Count(&count)
	if current.Status != model.StatusReviewing || current.WorkID != nil || count != 0 {
		t.Fatal("stale observation wrote public state")
	}
}

func TestLivePublicCheckStopsAfterThreeMissingReadsAndSurvivesSchedulerRestart(t *testing.T) {
	s, c, v := reviewingPublication(t)
	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		if err := s.SchedulePublicCheck(now); err != nil {
			t.Fatal(err)
		}
		check, err := s.ClaimPublicCheck(9, now)
		if err != nil || check == nil {
			t.Fatalf("check %d: %+v %v", i, check, err)
		}
		in := model.PublicCheckReport{Generation: check.Generation, Observation: model.ResultResolution{AttemptID: c.Attempt.ID, ExpectedRevision: check.ExpectedRevision, Conclusion: model.StatusUncertain, Evidence: model.VerificationEvidence{PlatformUID: c.Attempt.Input.PlatformUID, Reason: "原账号内容列表未找到指定投稿", Basis: "已核对原账号并完成平台列表全部实际分页，没有找到原投稿", SceneClosed: true}}}
		raw, _ := json.Marshal(in)
		var body map[string]any
		json.Unmarshal(raw, &body)
		body["lookup_result"] = "not_found"
		raw, _ = json.Marshal(body)
		json.Unmarshal(raw, &in)
		if _, err = s.ObservePublication(v, 9, in, now); err != nil {
			t.Fatal(err)
		}
		v, _ = s.Get(v.ID)
		if i < 2 {
			if v.NextCheckAt == nil {
				t.Fatal("missing retry")
			}
			delay := v.NextCheckAt.Sub(now)
			lo, hi := 45*time.Second, 75*time.Second
			if i == 1 {
				lo, hi = 150*time.Second, 210*time.Second
			}
			if delay < lo || delay > hi {
				t.Fatalf("retry %d delay %v", i, delay)
			}
			now = *v.NextCheckAt
		}
	}
	if v.Status != model.StatusReviewing || v.WorkID != nil {
		t.Fatal("missing read changed publication")
	}
	if err := s.SchedulePublicCheck(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ClaimPublicCheck(9, now.Add(time.Hour)); err != nil || got != nil {
		t.Fatal("stopped task rescheduled")
	}
}
func TestLivePublicCheckExpiresFromOriginalAcceptance(t *testing.T) {
	s, _, v := reviewingPublication(t)
	now := v.AcceptedAt.Add(24 * time.Hour)
	if err := s.SchedulePublicCheck(now); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ClaimPublicCheck(9, now); err != nil || got != nil {
		t.Fatal("expired task admitted")
	}
	v, _ = s.Get(v.ID)
	if v.Status != model.StatusReviewing || v.LastCheckMessage == nil {
		t.Fatal("expiry changed status or omitted explanation")
	}
	if err := s.SchedulePublicCheck(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ClaimPublicCheck(9, now.Add(time.Hour)); got != nil {
		t.Fatal("restart resurrected expired check")
	}
}

func TestLivePublicCheckUnknownDoesNotConsumeMissingRetriesAndFallbackPersists(t *testing.T) {
	s, c, v := reviewingPublication(t)
	now := time.Now().UTC()
	s.SchedulePublicCheck(now)
	check, err := s.ClaimPublicCheck(9, now)
	if err != nil || check == nil {
		t.Fatal(err)
	}
	if !check.BrowserFallbackAllowed {
		t.Fatal("first fallback not allowed")
	}
	report := model.PublicCheckReport{Generation: check.Generation, BrowserUsed: true, Observation: model.ResultResolution{AttemptID: c.Attempt.ID, ExpectedRevision: check.ExpectedRevision, Conclusion: model.StatusUncertain, Evidence: model.VerificationEvidence{PlatformUID: c.Attempt.Input.PlatformUID, Reason: "网络暂不可用", Basis: "本轮网络请求异常，未完成完整列表查询，不能判定为未找到"}}}
	if _, err = s.ObservePublication(v, 9, report, now); err != nil {
		t.Fatal(err)
	}
	v, _ = s.Get(v.ID)
	if v.CheckNotFoundCount != 0 || v.CheckStoppedAt != nil || v.NextCheckAt == nil {
		t.Fatal("network error counted as missing or stopped")
	}
	next, err := s.ClaimPublicCheck(9, *v.NextCheckAt)
	if err != nil || next == nil || next.BrowserFallbackAllowed {
		t.Fatal("restart restored browser fallback")
	}
}

func TestLiveManualPublicCheckReusesOriginalAttempt(t *testing.T) {
	s, makeTask := executionStore(t)
	v := checkingQueueReviewing(t, s, makeTask("manual-check", 42, "uid-1"), 91)
	original, err := s.Attempt(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	actor := model.CheckActor{UserID: 9, SessionID: "manual-check-session", Current: true}
	if err = s.SchedulePublicCheck(now); err != nil {
		t.Fatal(err)
	}
	claim := func(key string, want model.Task) model.PublicCheckClaim {
		t.Helper()
		data, e := s.ClaimPublicCheckV2(actor, model.CheckClaimInput{RequestKey: key, Capacity: model.ExecutionCapacity{AutomaticSlots: 1, WindowSlots: 1}}, now)
		c, ok := data.(model.PublicCheckClaim)
		if e != nil || !ok || c.Task.ID != want.ID || c.Attempt.ID != *want.CurrentAttemptID || !c.IndependentProfileRead {
			t.Fatalf("original check claim: %+v %v", data, e)
		}
		return c
	}
	first := claim("auto-check-failure", v)
	blocked := model.PublicCheckReport{ReservationID: first.ReservationID, ProfileDisposition: "untouched", LookupResult: "blocked", Generation: first.Generation,
		Observation: model.ResultResolution{AttemptID: first.Attempt.ID, ExpectedRevision: first.ExpectedRevision, Conclusion: model.StatusUncertain,
			Evidence: model.VerificationEvidence{PlatformUID: v.PlatformAccountUID, Reason: "账号窗口已打开", Basis: "核验没有打开窗口，浏览器回退需要可用窗口"}}}
	if _, err = s.ObservePublication(v, 9, blocked, now); err != nil {
		t.Fatal(err)
	}
	failed, err := s.Get(v.ID)
	if err != nil || !failed.CheckRetryAvailable || failed.ManualCheckRequestedAt != nil || failed.CheckStoppedAt == nil {
		t.Fatalf("automatic failure not actionable: %+v %v", failed, err)
	}
	other := makeTask("another-profile", 43, "uid-2")
	other.ResourceSnapshot = json.RawMessage(`{"profile_id":38}`)
	if err = s.DB.Model(&other).UpdateColumn("resource_snapshot_json", other.ResourceSnapshot).Error; err != nil {
		t.Fatal(err)
	}
	other = checkingQueueReviewing(t, s, other, 92)
	now = time.Now().UTC().Truncate(time.Microsecond)
	if err = s.SchedulePublicCheck(now); err != nil {
		t.Fatal(err)
	}
	otherCheck := claim("another-profile-with-one-window-slot", other)
	if _, err = s.ReleasePublicCheck(actor, other.ID, model.PublicCheckRelease{ReleaseOnly: true,
		ReservationID: otherCheck.ReservationID, AttemptID: otherCheck.Attempt.ID, Generation: otherCheck.Generation,
		ProfileDisposition: "untouched"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RequestPublicCheck(v.ID, 10, failed.Revision, now); !errors.Is(err, repo.ErrNotFound) {
		t.Fatal(err)
	}
	pending, err := s.RequestPublicCheck(v.ID, 9, failed.Revision, now)
	if err != nil || pending.Status != model.StatusReviewing || pending.ManualCheckRequestedAt == nil || pending.CheckRetryAvailable {
		t.Fatalf("manual request: %+v %v", pending, err)
	}
	duplicate, err := s.RequestPublicCheck(v.ID, 9, failed.Revision, now)
	if err != nil || duplicate.Revision != pending.Revision {
		t.Fatalf("duplicate scheduled new check: %v", err)
	}
	manual := claim("manual-check-completion", v)
	if !manual.BrowserFallbackAllowed || manual.Generation != first.Generation+1 {
		t.Fatalf("manual scope: %+v", manual)
	}
	if err = s.ReportPublicCheckProgress(actor, v.ID, model.PublicCheckProgress{ReservationID: manual.ReservationID, Generation: manual.Generation, Stage: "api"}); err != nil {
		t.Fatal(err)
	}
	next := model.PublicCheckReport{ReservationID: manual.ReservationID, ProfileDisposition: "untouched", LookupResult: "found", Generation: manual.Generation,
		Observation: model.ResultResolution{AttemptID: manual.Attempt.ID, ExpectedRevision: manual.ExpectedRevision, Conclusion: model.StatusReviewing,
			PlatformSubmissionID: *v.PlatformSubmissionID, Evidence: model.VerificationEvidence{PlatformUID: v.PlatformAccountUID, Reason: "平台审核中", Basis: "按原账号和投稿回执核对平台审核结果", WorkMatched: true}}}
	if _, err = s.ObservePublication(pending, 9, next, now); err != nil {
		t.Fatal(err)
	}
	after, err := s.Get(v.ID)
	if err != nil || after.Status != model.StatusReviewing || after.CheckStoppedAt != nil || after.ManualCheckRequestedAt != nil || after.CheckRetryAvailable || after.NextCheckAt == nil {
		t.Fatalf("automatic polling not restored: %+v %v", after, err)
	}
	attempts, err := s.Attempt(v.ID)
	if err != nil || !reflect.DeepEqual(original, attempts) {
		t.Fatal("manual check changed original publishing attempt")
	}
}

func TestLiveBaiduWindowFreeCheckProjectsPublishedWork(t *testing.T) {
	s, original, task := reviewingPublication(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	if err := s.SchedulePublicCheck(now); err != nil {
		t.Fatal(err)
	}
	actor := model.CheckActor{UserID: 9, SessionID: "window-free-baidu", Current: true}
	data, err := s.ClaimPublicCheckV2(actor, model.CheckClaimInput{RequestKey: "window-free-baidu", Capacity: model.ExecutionCapacity{AutomaticSlots: 1, WindowSlots: 1}}, now)
	claim, ok := data.(model.PublicCheckClaim)
	if err != nil || !ok || !claim.BaiduUntouchedPublication || claim.Attempt.ID != original.Attempt.ID {
		t.Fatalf("missing targeted readback capability: %v", err)
	}
	observation := publicResolution(original, task)
	observation.ExpectedRevision = claim.ExpectedRevision
	observation.Evidence.SceneClosed = false
	report := model.PublicCheckReport{ReservationID: claim.ReservationID, Generation: claim.Generation,
		ProfileDisposition: "untouched", LookupResult: "found", Observation: observation}
	ack, err := s.ObservePublication(task, 9, report, now)
	if err != nil || !ack.Released {
		t.Fatalf("window-free readback was not acknowledged: %v", err)
	}
	actual, err := s.Get(task.ID)
	if err != nil || actual.Status != model.StatusPublished || actual.WorkID == nil || actual.PlatformWorkID == nil ||
		*actual.PlatformWorkID != observation.PlatformWorkID || actual.WorkURL == nil || *actual.WorkURL != observation.WorkURL ||
		actual.PublishedAt == nil || !actual.PublishedAt.Equal(*observation.PublishedAt) {
		t.Fatalf("published work projection missing: %+v %v", actual, err)
	}
	settlement, err := s.OriginalAttempt(task.ID, original.Attempt.ID, 9)
	if err != nil || !settlement.TaskLogCleanupAllowed {
		t.Fatalf("settled task log is not eligible for retention cleanup: %+v %v", settlement, err)
	}
}

func TestLiveAcceptedReceiptCanBeVerifiedWhileItsOriginalWindowIsHeld(t *testing.T) {
	s, makeTask := ownedStore(t)
	v := makeTask(0)
	now := time.Now().UTC().Truncate(time.Microsecond)
	started, err := s.Start(v, 1, 9, now)
	if err != nil {
		t.Fatal(err)
	}
	capacity := model.ExecutionCapacity{AutomaticSlots: 1, WindowSlots: 1}
	c, err := s.ClaimWithCapacity(9, "receipt-first-publish", capacity, now)
	if err != nil || c == nil || c.Task.ID != started.ID {
		t.Fatalf("publish claim: %+v %v", c, err)
	}
	source := c.Attempt.Input
	progress := model.ExecutionReport{AttemptID: c.Attempt.ID, Seq: 1, Stage: model.AttemptStageReady,
		PlatformUID: source.PlatformUID, BitProfileID: source.BitProfileID, VideoSHA256: source.VideoSHA256,
		CoverSHA256: source.CoverSHA256, PortraitCoverSHA256: source.PortraitCoverSHA256}
	if _, err = s.Report(c.Task, 9, progress, true, now); err != nil {
		t.Fatal(err)
	}
	progress.Seq, progress.Stage = 2, model.AttemptStageSubmitting
	if feedback, e := s.Report(c.Task, 9, progress, true, now); e != nil || !feedback.AllowSubmit {
		t.Fatalf("submit permission: %+v %v", feedback, e)
	}
	const receipt = "1882371730190912814"
	result, _ := json.Marshal(model.ExecutionResult{Status: model.StatusReviewing, PlatformWorkID: receipt,
		Evidence: model.ResultEvidence{ReceiptID: receipt, PlatformUID: source.PlatformUID, BitProfileID: source.BitProfileID,
			VideoSHA256: source.VideoSHA256, CoverSHA256: source.CoverSHA256, PortraitCoverSHA256: source.PortraitCoverSHA256}})
	digest, _ := model.CompletionHash(3, result)
	completion := model.Completion{AttemptID: c.Attempt.ID, Seq: 3, ResultHash: digest, Result: result}
	if feedback, e := s.Complete(c.Task, 9, completion, now); e != nil || feedback.TaskStatus != model.StatusReviewing {
		t.Fatalf("receipt was blocked by closure: %+v %v", feedback, e)
	}
	var holder model.ProfileUse
	if err = s.DB.Where("attempt_id=? AND kind='publish'", c.Attempt.ID).Take(&holder).Error; err != nil || holder.ReleasedAt != nil {
		t.Fatalf("receipt released the original scene: %+v %v", holder, err)
	}
	original, err := s.OriginalAttempt(v.ID, c.Attempt.ID, 9)
	if err != nil || original.SceneResolved || original.ResultHash == nil || *original.ResultHash != digest {
		t.Fatalf("read-back conflated receipt and closed scene: %+v %v", original, err)
	}
	actor := model.CheckActor{UserID: 9, SessionID: "receipt-first", Current: true}
	in := model.CheckClaimInput{RequestKey: "receipt-first-api", WindowFreeCheck: true, Capacity: capacity}
	data, err := s.ClaimPublicCheckV2(actor, in, now)
	check, ok := data.(model.PublicCheckClaim)
	if err != nil || !ok || !check.WindowFreeCheck || check.Attempt.ID != c.Attempt.ID {
		t.Fatalf("API check blocked by its own publish scene: %+v %v", data, err)
	}
	browser := model.PublicCheckProgress{ReservationID: check.ReservationID, Generation: check.Generation, Stage: "browser"}
	if err = s.ReportPublicCheckProgress(actor, v.ID, browser); !errors.Is(err, repo.ErrCapacityWait) {
		t.Fatalf("browser fallback bypassed capacity: %v", err)
	}
	observation := publicResolution(*c, check.Task)
	observation.ExpectedRevision, observation.PlatformSubmissionID, observation.Evidence.SceneClosed = check.ExpectedRevision, receipt, false
	report := model.PublicCheckReport{ReservationID: check.ReservationID, Generation: check.Generation,
		ProfileDisposition: "untouched", LookupResult: "found", Observation: observation}
	if ack, e := s.ObservePublication(check.Task, 9, report, now); e != nil || !ack.Released {
		t.Fatalf("API result was blocked by original browser: %+v %v", ack, e)
	}
	actual, err := s.Get(v.ID)
	if err != nil || actual.Status != model.StatusPublished || actual.WorkID == nil {
		t.Fatalf("missing work after API result: %+v %v", actual, err)
	}
	if err = s.DB.Where("id=?", holder.ID).Take(&holder).Error; err != nil || holder.ReleasedAt != nil {
		t.Fatalf("API observation released original publisher: %+v %v", holder, err)
	}
	completion.SceneClosed = true
	for range 2 {
		if feedback, e := s.Complete(actual, 9, completion, now); e != nil || feedback.TaskStatus != model.StatusPublished {
			t.Fatalf("closure replay changed public state: %+v %v", feedback, e)
		}
	}
	original, err = s.OriginalAttempt(v.ID, c.Attempt.ID, 9)
	if err != nil || !original.SceneResolved || original.ResultHash == nil || *original.ResultHash != digest || !original.TaskLogCleanupAllowed {
		t.Fatalf("original closure was not acknowledged: %+v %v", original, err)
	}
}
