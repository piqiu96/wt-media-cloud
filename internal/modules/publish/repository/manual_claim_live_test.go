package repository_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
)

func TestLiveUnclaimedQueuedBaiduAppointmentKeepsManualFallback(t *testing.T) {
	s, makeTask := executionStore(t)
	now := time.Now().UTC()
	task := makeTask("manual-appointment", 42, "manual-uid")
	at := now.Add(2 * time.Hour).Truncate(time.Minute)
	if err := s.DB.Model(&task).Updates(map[string]any{
		"scheduled_publish_at": at, "status": model.StatusQueued, "authorized_at": now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if automatic, err := s.ClaimWithCapabilities(9, "old-agent", acceptanceCapacity,
		[]string{"baidu", "bilibili"}, []string{"bilibili"}, now); err != nil || automatic != nil {
		t.Fatalf("older Agent received Baidu appointment: %+v %v", automatic, err)
	}
	pending, err := s.Get(task.ID)
	if err != nil || !pending.ManualPublishReady {
		t.Fatalf("queued appointment missing manual fallback: %+v %v", pending, err)
	}
	request := model.ManualClaimRequest{ExpectedRevision: pending.Revision, RequestKey: "manual-appointment",
		Capacity: acceptanceCapacity}
	claim, err := s.ManualClaim(task.ID, 9, request, now)
	if err != nil || claim == nil || claim.Attempt.Input.AutomaticallySubmits() ||
		claim.Attempt.Input.ScheduledPublishAt == nil || !claim.Attempt.Input.ScheduledPublishAt.Equal(at) {
		t.Fatalf("queued appointment was not safely handed to the operator: %+v %v", claim, err)
	}
}

func TestLiveManualClaimWaitsForAwaitingHumanAttemptToClose(t *testing.T) {
	s, makeTask := executionStore(t)
	now := time.Now().UTC()
	task := makeTask("awaiting-human", 42, "manual-uid")
	if _, err := s.Start(task, task.Revision, 9, now); err != nil {
		t.Fatal(err)
	}
	original, err := s.ClaimWithCapacity(9, "automatic-key", acceptanceCapacity, now)
	if err != nil || original == nil {
		t.Fatalf("claim original attempt: %+v %v", original, err)
	}
	if _, err := s.Report(original.Task, 9, model.ExecutionReport{
		AttemptID: original.Attempt.ID, Seq: 1, Stage: model.AttemptStageAwaitingHuman, SceneParked: true,
	}, true, now); err != nil {
		t.Fatal(err)
	}
	waiting, err := s.Get(task.ID)
	if err != nil || waiting.Status != model.StatusAwaitingHuman || waiting.ManualPublishReady {
		t.Fatalf("parked attempt exposes manual handoff: %+v %v", waiting, err)
	}
	request := model.ManualClaimRequest{ExpectedRevision: waiting.Revision, RequestKey: "manual-after-close", Capacity: acceptanceCapacity}
	if claim, err := s.ManualClaim(task.ID, 9, request, now); claim != nil ||
		(!errors.Is(err, repo.ErrProfileUse) && !errors.Is(err, repo.ErrConflict)) {
		t.Fatalf("manual claim while original window is parked: %+v %v", claim, err)
	}
	input := original.Attempt.Input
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
	if _, err := s.Complete(waiting, 9, model.Completion{
		AttemptID: original.Attempt.ID, Seq: 2, ResultHash: hash, Result: result,
	}, now); err != nil {
		t.Fatal(err)
	}
	failed, err := s.Get(task.ID)
	if err != nil || failed.Status != model.StatusFailed || !failed.ManualPublishReady {
		t.Fatalf("safely closed attempt missing manual fallback: %+v %v", failed, err)
	}
	request.ExpectedRevision = failed.Revision
	claim, err := s.ManualClaim(task.ID, 9, request, now)
	if err != nil || claim == nil || claim.Attempt.ID == original.Attempt.ID || claim.Attempt.Input.AutomaticallySubmits() {
		t.Fatalf("manual claim after safe closure: %+v %v", claim, err)
	}
	beginRecoverySubmission(t, s, claim, now)
}

func TestLiveManualClaimHandoffAndClosure(t *testing.T) {
	s, makeTask := executionStore(t)
	now := time.Now().UTC()
	task := makeTask("manual", 42, "manual-uid")
	pending, err := s.Get(task.ID)
	if err != nil || !pending.ManualPublishReady {
		t.Fatalf("pending task missing manual claim eligibility: %+v %v", pending, err)
	}
	other := makeTask("other", 43, "other-uid")
	sameAccount := makeTask("same-account", 44, "manual-uid")
	if err := s.DB.Model(&sameAccount).UpdateColumn("resource_snapshot_json", `{"profile_id":38}`).Error; err != nil {
		t.Fatal(err)
	}
	request := model.ManualClaimRequest{ExpectedRevision: task.Revision, RequestKey: "manual-key",
		Capacity: model.ExecutionCapacity{AutomaticSlots: 2, WindowSlots: 2}}
	if _, err := s.ManualClaim(task.ID, 10, request, now); !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("foreign owner: %v", err)
	}
	claim, err := s.ManualClaim(task.ID, 9, request, now)
	if err != nil || claim.Attempt.Input.AutomaticallySubmits() || claim.Task.Status != model.StatusRunning {
		t.Fatalf("manual claim: %+v %v", claim, err)
	}
	replay, err := s.ManualClaim(task.ID, 9, request, now)
	if err != nil || !replay.Replayed || replay.Attempt.ID != claim.Attempt.ID {
		t.Fatalf("manual replay: %+v %v", replay, err)
	}
	if _, err = s.Claim(9, request.RequestKey, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("automatic replay of manual claim: %v", err)
	}
	if _, err = s.ManualClaim(other.ID, 9, request, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("cross-task replay: %v", err)
	}
	request.ExpectedRevision++
	if _, err = s.ManualClaim(task.ID, 9, request, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("changed replay revision: %v", err)
	}

	input := claim.Attempt.Input
	report := model.ExecutionReport{AttemptID: claim.Attempt.ID, Seq: 1, Stage: model.AttemptStageReady,
		PlatformUID: input.PlatformUID, BitProfileID: input.BitProfileID, VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256}
	if f, err := s.Report(claim.Task, 9, report, true, now); err != nil || f.StopRequested {
		t.Fatalf("ready with equal immutable input: %+v %v", f, err)
	}
	report.Stage, report.Seq = model.AttemptStageSubmitting, 2
	f, err := s.Report(claim.Task, 9, report, true, now)
	if err != nil || f.StopRequested || f.AllowSubmit || !f.AllowManualHandoff {
		t.Fatalf("manual handoff: %+v %v", f, err)
	}
	f, err = s.Report(claim.Task, 9, report, true, now)
	if err != nil || f.AllowSubmit || f.AllowManualHandoff {
		t.Fatalf("handoff replay: %+v %v", f, err)
	}
	result := model.ExecutionResult{Status: model.StatusUncertain, Evidence: model.ResultEvidence{
		PlatformUID: input.PlatformUID, BitProfileID: input.BitProfileID, VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256}}
	complete := func(result model.ExecutionResult, closed bool) (model.ExecutionFeedback, error) {
		t.Helper()
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		hash, err := model.CompletionHash(3, raw)
		if err != nil {
			t.Fatal(err)
		}
		return s.Complete(claim.Task, 9, model.Completion{AttemptID: claim.Attempt.ID, Seq: 3, ResultHash: hash, Result: raw, SceneClosed: closed}, now)
	}
	receipt := result
	receipt.Status, receipt.PlatformWorkID, receipt.Evidence.ReceiptID = model.StatusReviewing, "123", "123"
	if _, err := complete(receipt, true); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("automatic receipt on manual attempt: %v", err)
	}
	if f, err := complete(result, false); err != nil || f.TaskStatus != model.StatusUncertain {
		t.Fatalf("manual pending result: %+v %v", f, err)
	}

	current, err := s.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !current.ManualAttempt || current.ManualResolveReady || current.FailureCode == nil || *current.FailureCode != model.ManualSubmissionPending {
		t.Fatalf("open manual handoff state: %+v", current)
	}
	resolution := model.ResultResolution{AttemptID: claim.Attempt.ID, ExpectedRevision: current.Revision,
		Conclusion: model.StatusFailed, Evidence: model.VerificationEvidence{PlatformUID: input.PlatformUID,
			Reason: "未发布", Basis: "已核对原账号创作中心与稿件列表", SceneClosed: true, NoPublishableWork: true}}
	if _, err := s.ResolveResult(current, 9, resolution, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("operator assertion without Agent closure: %v", err)
	}
	request.ExpectedRevision, request.RequestKey = other.Revision, "other-key"
	if _, err := s.ManualClaim(other.ID, 9, request, now); !errors.Is(err, repo.ErrProfileUse) {
		t.Fatalf("live Profile reused: %v", err)
	}
	tampered := result
	tampered.Evidence.VideoSHA256 = ""
	if _, err := complete(tampered, true); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("changed closing packet: %v", err)
	}
	if _, err := complete(result, true); err != nil {
		t.Fatalf("closure acknowledgement: %v", err)
	}
	current, err = s.Get(task.ID)
	if err != nil || !current.ManualResolveReady {
		t.Fatalf("closed manual handoff state: %+v %v", current, err)
	}
	if _, err := s.ManualClaim(other.ID, 9, request, now); err != nil {
		t.Fatalf("verified closed Profile remained reserved: %v", err)
	}
	request.ExpectedRevision, request.RequestKey = sameAccount.Revision, "same-account-key"
	if _, err := s.ManualClaim(sameAccount.ID, 9, request, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("unresolved UID reused: %v", err)
	}
	resolution.Conclusion = model.StatusReviewing
	resolution.PlatformSubmissionID = "123"
	resolution.Evidence.Reason, resolution.Evidence.WorkMatched, resolution.Evidence.NoPublishableWork = "平台已受理", true, false
	resolved, err := s.ResolveResult(current, 9, resolution, now)
	if err != nil || resolved.Status != model.StatusReviewing {
		t.Fatalf("manual resolution: %+v %v", resolved, err)
	}
	if _, err := s.ManualClaim(sameAccount.ID, 9, request, now); err != nil {
		t.Fatalf("UID still held after resolve: %v", err)
	}
	check, err := s.ClaimPublicCheck(9, now.Add(time.Second))
	if err != nil || check == nil || check.Attempt.ID != claim.Attempt.ID {
		t.Fatalf("manual verifying claim: %+v %v", check, err)
	}
}

func TestLiveManualReceiptAfterClosure(t *testing.T) {
	s, makeTask := executionStore(t)
	now := time.Now().UTC().Truncate(time.Second)
	task := makeTask("manual-receipt", 42, "manual-receipt-uid")
	claim, err := s.ManualClaim(task.ID, 9, model.ManualClaimRequest{
		ExpectedRevision: task.Revision, RequestKey: "manual-receipt", Capacity: acceptanceCapacity,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	in := claim.Attempt.Input
	report := model.ExecutionReport{AttemptID: claim.Attempt.ID, Seq: 1, Stage: model.AttemptStageReady,
		PlatformUID: in.PlatformUID, BitProfileID: in.BitProfileID, VideoSHA256: in.VideoSHA256, CoverSHA256: in.CoverSHA256}
	if _, err := s.Report(claim.Task, 9, report, true, now); err != nil {
		t.Fatal(err)
	}
	report.Stage, report.Seq = model.AttemptStageSubmitting, 2
	if f, err := s.Report(claim.Task, 9, report, true, now); err != nil || !f.AllowManualHandoff || f.AllowSubmit {
		t.Fatalf("handoff: %+v %v", f, err)
	}
	raw, _ := json.Marshal(model.ExecutionResult{Status: model.StatusUncertain, ErrorCode: model.ManualSubmissionPending,
		Evidence: model.ResultEvidence{PlatformUID: in.PlatformUID, BitProfileID: in.BitProfileID, VideoSHA256: in.VideoSHA256, CoverSHA256: in.CoverSHA256}})
	hash, _ := model.CompletionHash(3, raw)
	packet := model.Completion{AttemptID: claim.Attempt.ID, Seq: 3, ResultHash: hash, Result: raw}
	if _, err := s.Complete(claim.Task, 9, packet, now); err != nil {
		t.Fatal(err)
	}
	at := now.Add(2 * time.Hour).Truncate(time.Minute)
	packet.ManualReceipt = &model.ManualReceipt{ID: "123456", ScheduledUnix: at.Unix()}
	if _, err := s.Complete(claim.Task, 9, packet, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("receipt while original window is open: %v", err)
	}
	closeOnly := packet
	closeOnly.ManualReceipt, closeOnly.SceneClosed = nil, true
	if _, err := s.Complete(claim.Task, 9, closeOnly, now); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		f, err := s.Complete(claim.Task, 9, packet, now)
		if err != nil || f.TaskStatus != model.StatusScheduled || f.ManualReceiptID != "123456" || f.ResultHash == nil || *f.ResultHash != hash {
			t.Fatalf("receipt replay %d: %+v %v", i, f, err)
		}
	}
	packet.ManualReceipt.ID = "123457"
	if _, err := s.Complete(claim.Task, 9, packet, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("different receipt: %v", err)
	}
	stored, err := s.Get(task.ID)
	if err != nil || stored.ScheduledPublishAt == nil || !stored.ScheduledPublishAt.Equal(at) || stored.PlatformSubmissionID == nil || *stored.PlatformSubmissionID != "123456" {
		t.Fatalf("actual appointment: %+v %v", stored, err)
	}
	original, err := s.OriginalAttempt(task.ID, claim.Attempt.ID, 9)
	if err != nil || !original.SceneResolved || original.ResolvedStatus != model.StatusScheduled {
		t.Fatalf("original attempt recovery: %+v %v", original, err)
	}
	due := at.Add(time.Minute)
	if err := s.SchedulePublicCheck(due); err != nil {
		t.Fatal(err)
	}
	got, err := s.ClaimPublicCheckV2(model.CheckActor{UserID: 9, SessionID: "manual-receipt-check", Current: true},
		model.CheckClaimInput{RequestKey: "manual-receipt-check", Capacity: acceptanceCapacity, WindowFreeCheck: true, SupportsScheduledPublish: true}, due)
	if check, ok := got.(model.PublicCheckClaim); err != nil || !ok || check.Attempt.ID != claim.Attempt.ID {
		t.Fatalf("actual appointment eligible for verification: %+v %v", got, err)
	}
}

func TestLiveManualClaimRecoveryBeforeWindowOpens(t *testing.T) {
	s, makeTask := executionStore(t)
	now := time.Now().UTC()
	task := makeTask("lost-response", 42, "lost-uid")
	request := model.ManualClaimRequest{ExpectedRevision: task.Revision, RequestKey: "lost-manual-key", RecoveryOnly: true,
		Capacity: model.ExecutionCapacity{AutomaticSlots: 1, WindowSlots: 1}}
	if claim, err := s.ManualClaim(task.ID, 9, request, now); err != nil || claim != nil {
		t.Fatalf("recovery lookup created an attempt: %+v %v", claim, err)
	}
	request.RecoveryOnly = false
	first, err := s.ManualClaim(task.ID, 9, request, now)
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(91 * time.Second)
	if err := s.InterruptStale(later); err != nil {
		t.Fatal(err)
	}
	request.RecoveryOnly = true
	original, err := s.ManualClaim(task.ID, 9, request, later)
	if err != nil || original == nil || !original.Replayed || original.Attempt.ID != first.Attempt.ID ||
		original.Attempt.Status != model.AttemptStatusInterrupted || original.Attempt.SubmitStartedAt != nil {
		t.Fatalf("lost claim recovery: %+v %v", original, err)
	}
	input := original.Attempt.Input
	raw, err := json.Marshal(model.ExecutionResult{Status: model.StatusFailed, ErrorCode: "MANUAL_SCENE_NOT_OPENED",
		Evidence: model.ResultEvidence{SceneClosed: true, NotSubmitted: true, PlatformUID: input.PlatformUID,
			BitProfileID: input.BitProfileID, VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256}})
	if err != nil {
		t.Fatal(err)
	}
	seq := original.Attempt.ReportSeq + 1
	hash, err := model.CompletionHash(seq, raw)
	if err != nil {
		t.Fatal(err)
	}
	packet := model.Completion{AttemptID: original.Attempt.ID, Seq: seq, Result: raw, ResultHash: hash}
	f, err := s.Complete(original.Task, 9, packet, later)
	if err != nil || f.TaskStatus != model.StatusFailed {
		t.Fatalf("safe interrupted settlement: %+v %v", f, err)
	}
	state, err := s.OriginalAttempt(task.ID, original.Attempt.ID, 9)
	if err != nil || !state.SceneResolved || state.ResolvedStatus != model.StatusFailed {
		t.Fatalf("original attempt disposition: %+v %v", state, err)
	}
	other := makeTask("capacity-after-recovery", 43, "other-uid")
	request = model.ManualClaimRequest{ExpectedRevision: other.Revision, RequestKey: "fresh-claim", Capacity: request.Capacity}
	if _, err := s.ManualClaim(other.ID, 9, request, later); err != nil {
		t.Fatalf("stale attempt leaked window capacity: %v", err)
	}
}

func TestLiveManualClaimRecoveryAfterLostHandoffReply(t *testing.T) {
	s, makeTask := executionStore(t)
	now := time.Now().UTC()
	task := makeTask("lost-handoff", 42, "manual-uid")
	claim, err := s.ManualClaim(task.ID, 9, model.ManualClaimRequest{ExpectedRevision: task.Revision, RequestKey: "lost-handoff-key",
		Capacity: model.ExecutionCapacity{AutomaticSlots: 1, WindowSlots: 1}}, now)
	if err != nil {
		t.Fatal(err)
	}
	input := claim.Attempt.Input
	report := model.ExecutionReport{AttemptID: claim.Attempt.ID, Seq: 1, Stage: model.AttemptStageReady,
		PlatformUID: input.PlatformUID, BitProfileID: input.BitProfileID, VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256}
	if _, err := s.Report(claim.Task, 9, report, true, now); err != nil {
		t.Fatal(err)
	}
	report.Stage, report.Seq = model.AttemptStageSubmitting, 2
	if _, err := s.Report(claim.Task, 9, report, true, now); err != nil {
		t.Fatal(err)
	}
	now = now.Add(91 * time.Second)
	if err := s.InterruptStale(now); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(model.ExecutionResult{Status: model.StatusUncertain, Evidence: model.ResultEvidence{
		PlatformUID: input.PlatformUID, BitProfileID: input.BitProfileID, VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256}})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := model.CompletionHash(3, raw)
	if err != nil {
		t.Fatal(err)
	}
	packet := model.Completion{AttemptID: claim.Attempt.ID, Seq: 3, Result: raw, ResultHash: hash, SceneClosed: true}
	f, err := s.Complete(claim.Task, 9, packet, now)
	if err != nil || f.TaskStatus != model.StatusUncertain {
		t.Fatalf("first uncertain completion with verified closure: %+v %v", f, err)
	}
	current, err := s.Get(task.ID)
	if err != nil || !current.ManualResolveReady {
		t.Fatalf("closed handoff awaiting resolution: %+v %v", current, err)
	}
	if err := repo.ProfileExecutionBusy(s.DB, "37"); err != nil {
		t.Fatalf("closed handoff still holds Profile: %v", err)
	}
}

func TestLiveManualClaimUnknownOpenCanConfirmClosureAfterExpiry(t *testing.T) {
	s, makeTask := executionStore(t)
	now := time.Now().UTC()
	task := makeTask("unknown-open", 42, "manual-uid")
	claim, err := s.ManualClaim(task.ID, 9, model.ManualClaimRequest{ExpectedRevision: task.Revision, RequestKey: "unknown-open-key",
		Capacity: model.ExecutionCapacity{AutomaticSlots: 1, WindowSlots: 1}}, now)
	if err != nil {
		t.Fatal(err)
	}
	input := claim.Attempt.Input
	now = now.Add(91 * time.Second)
	if err := s.InterruptStale(now); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(model.ExecutionResult{Status: model.StatusUncertain, ErrorCode: "MANUAL_PROFILE_OPEN_UNKNOWN",
		Evidence: model.ResultEvidence{PlatformUID: input.PlatformUID, BitProfileID: input.BitProfileID,
			VideoSHA256: input.VideoSHA256, CoverSHA256: input.CoverSHA256}})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := model.CompletionHash(1, raw)
	if err != nil {
		t.Fatal(err)
	}
	packet := model.Completion{AttemptID: claim.Attempt.ID, Seq: 1, Result: raw, ResultHash: hash}
	if f, err := s.Complete(claim.Task, 9, packet, now); err != nil || f.TaskStatus != model.StatusUncertain {
		t.Fatalf("unknown opening observation after expiry: %+v %v", f, err)
	}
	if err := repo.ProfileExecutionBusy(s.DB, "37"); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("unverified scene lost its Profile lock: %v", err)
	}
	packet.SceneClosed = true
	if _, err := s.Complete(claim.Task, 9, packet, now); err != nil {
		t.Fatalf("exact closure replay after expiry: %v", err)
	}
	current, err := s.Get(task.ID)
	if err != nil || current.Status != model.StatusUncertain || !current.ManualResolveReady {
		t.Fatalf("closed original scene awaiting verification: %+v %v", current, err)
	}
	if err := repo.ProfileExecutionBusy(s.DB, "37"); err != nil {
		t.Fatalf("verified closure still holds Profile: %v", err)
	}
}

func TestLiveManualClaimSerializesTheExactTask(t *testing.T) {
	s, makeTask := executionStore(t)
	task := makeTask("manual-race", 42, "manual-uid")
	now := time.Now().UTC()
	capacity := model.ExecutionCapacity{AutomaticSlots: 3, WindowSlots: 3}
	type result struct {
		claim *model.Claim
		err   error
	}
	results := make(chan result, 6)
	var workers sync.WaitGroup
	for i := range cap(results) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			claim, err := s.ManualClaim(task.ID, 9, model.ManualClaimRequest{ExpectedRevision: task.Revision,
				RequestKey: fmt.Sprintf("manual-race-%d", i%2), Capacity: capacity}, now)
			results <- result{claim, err}
		}()
	}
	workers.Wait()
	close(results)
	first, attempts := 0, map[uint64]bool{}
	for result := range results {
		if result.err != nil {
			if !errors.Is(result.err, repo.ErrConflict) && !errors.Is(result.err, repo.ErrProfileUse) {
				t.Fatalf("unexpected losing claim error: %v", result.err)
			}
			continue
		}
		if !result.claim.Replayed {
			first++
		}
		attempts[result.claim.Attempt.ID] = true
	}
	if first != 1 || len(attempts) != 1 {
		t.Fatalf("expected one committed attempt, created=%d ids=%v", first, attempts)
	}
	rows, err := s.Attempt(task.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored attempts: %+v %v", rows, err)
	}
}
