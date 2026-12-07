package repository_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	repo "github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/service"
	"gorm.io/gorm"
)

func scheduledCompletion(t *testing.T, s repo.ExecutionStore, c *model.Claim, now time.Time) model.Completion {
	t.Helper()
	in := c.Attempt.Input
	report := model.ExecutionReport{AttemptID: c.Attempt.ID, Seq: 1, Stage: model.AttemptStageReady,
		PlatformUID: in.PlatformUID, BitProfileID: in.BitProfileID, VideoSHA256: in.VideoSHA256, CoverSHA256: in.CoverSHA256,
		PortraitCoverSHA256: in.PortraitCoverSHA256, SpaceCoverSHA256: in.SpaceCoverSHA256}
	if _, err := s.Report(c.Task, 9, report, true, now); err != nil {
		t.Fatal(err)
	}
	report.Seq, report.Stage = 2, model.AttemptStageSubmitting
	if ack, err := s.Report(c.Task, 9, report, true, now); err != nil || !ack.AllowSubmit {
		t.Fatalf("submit gate: %+v %v", ack, err)
	}
	raw, err := json.Marshal(model.ExecutionResult{Status: "scheduled", PlatformWorkID: "1882371730190912814",
		Evidence: model.ResultEvidence{PlatformUID: in.PlatformUID, BitProfileID: in.BitProfileID, VideoSHA256: in.VideoSHA256,
			CoverSHA256: in.CoverSHA256, PortraitCoverSHA256: in.PortraitCoverSHA256, SpaceCoverSHA256: in.SpaceCoverSHA256,
			ReceiptID: "1882371730190912814"}})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := model.CompletionHash(3, raw)
	if err != nil {
		t.Fatal(err)
	}
	return model.Completion{AttemptID: c.Attempt.ID, Seq: 3, ResultHash: hash, Result: raw}
}

func TestLiveScheduledClaimsHonorPlatformCapability(t *testing.T) {
	at := time.Now().UTC().Add(time.Hour).Truncate(time.Minute)
	s, b, now := testExecutableBatchWithSchedule(t, 2, 1, "pause_on_exception", &at, at.Add(-time.Hour))
	platforms := []string{"baidu", "bilibili"}
	claim, err := s.ClaimWithCapabilities(9, "immediate-only-on-baidu", acceptanceCapacity, platforms, []string{"bilibili"}, now)
	if err != nil || claim == nil || claim.Task.ScheduledPublishAt != nil || claim.Task.Platform != "baidu" {
		t.Fatalf("unsupported scheduled platform must leave immediate work eligible: %+v %v", claim, err)
	}
	var pending model.Task
	if err = s.DB.Where("batch_id=? AND scheduled_publish_at IS NOT NULL", b.ID).First(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if pending.ExecutionGroupNo != nil || pending.CurrentAttemptID != nil {
		t.Fatalf("unsupported scheduled task occupies a group or attempt: %+v", pending)
	}
}

func TestLiveScheduledPublicationRunsImmediately(t *testing.T) {
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Minute)
	s, b, now := testExecutableBatchWithSchedule(t, 3, 1, "pause_on_exception", &at, at.Add(-72*time.Hour))
	s.RecordWork = service.NewExecutionStore(s.DB).RecordWork
	c, err := s.ClaimWithCapabilities(9, "scheduled-now", acceptanceCapacity, nil, []string{"baidu"}, now)
	if err != nil || c == nil {
		t.Fatalf("schedule-capable claim: %+v %v", c, err)
	}
	if claim, err := s.ClaimWithCapacity(9, "scheduled-now", acceptanceCapacity, now); claim != nil || !errors.Is(err, repo.ErrAgentUpgrade) {
		t.Fatalf("legacy replay disclosed a scheduled lease: %+v %v", claim, err)
	}
	if b.Config.Candidates[0].ScheduledPublishAt == nil || !b.Config.Candidates[0].ScheduledPublishAt.Equal(at) ||
		c.Task.ScheduledPublishAt == nil || !c.Task.ScheduledPublishAt.Equal(at) ||
		c.Attempt.Input.ScheduledPublishAt == nil || !c.Attempt.Input.ScheduledPublishAt.Equal(at) {
		t.Fatal("saved appointment did not reach the formal task and its frozen lease input")
	}
	packet := scheduledCompletion(t, s, c, now)
	immediate := packet
	wrongResult, err := model.ParseResult(packet.Result)
	if err != nil {
		t.Fatal(err)
	}
	wrongResult.Status = model.StatusReviewing
	immediate.Result, err = json.Marshal(wrongResult)
	if err != nil {
		t.Fatal(err)
	}
	immediate.ResultHash, err = model.CompletionHash(immediate.Seq, immediate.Result)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(c.Task, 9, immediate, now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("reviewing receipt bypassed the frozen appointment: %v", err)
	}
	ack, err := s.Complete(c.Task, 9, packet, now)
	if err != nil || ack.TaskStatus != model.StatusScheduled || ack.AttemptStatus != model.AttemptStatusCompleted || ack.AllowSubmit {
		t.Fatalf("schedule settlement: %+v %v", ack, err)
	}
	state, err := s.OriginalAttempt(c.Task.ID, c.Attempt.ID, 9)
	if err != nil || state.SceneResolved {
		t.Fatalf("receipt alone released the original scene: %+v %v", state, err)
	}
	packet.SceneClosed = true
	if replay, err := s.Complete(c.Task, 9, packet, now); err != nil || replay.TaskStatus != model.StatusScheduled || replay.ResultHash == nil || *replay.ResultHash != packet.ResultHash {
		t.Fatalf("closure replay: %+v %v", replay, err)
	}
	state, err = s.OriginalAttempt(c.Task.ID, c.Attempt.ID, 9)
	if err != nil || !state.SceneResolved || state.ResolvedStatus != model.StatusScheduled || state.ResultHash == nil || *state.ResultHash != packet.ResultHash {
		t.Fatalf("original scheduled attempt: %+v %v", state, err)
	}
	var activeProfiles int64
	if err := s.DB.Model(&model.ProfileUse{}).Where("attempt_id=? AND released_at IS NULL", c.Attempt.ID).Count(&activeProfiles).Error; err != nil || activeProfiles != 0 {
		t.Fatalf("scheduled scene still owns a profile: %d %v", activeProfiles, err)
	}
	batch, err := s.GetBatch(b.ID)
	if err != nil || batch.Execution.TaskCounts[model.StatusScheduled] != 1 || batch.Execution.PublishedCount != 0 || batch.Execution.Pause != nil {
		t.Fatalf("scheduled batch progress: %+v %v", batch.Execution, err)
	}
	second := acceptanceClaim(t, s, "same-group", now)
	acceptanceReviewing(t, s, second, now)
	third := acceptanceClaim(t, s, "next-group", now.Add(10*time.Second))
	if third.Task.ID == c.Task.ID || third.ExecutionGroupNo == nil || *third.ExecutionGroupNo != 2 {
		t.Fatalf("wrong next group: %+v", third)
	}

	due := at.Add(time.Minute)
	beforeDue := due.Add(-time.Microsecond)
	actor := model.CheckActor{UserID: 9, SessionID: "scheduled-check-session", Current: true}
	request := model.CheckClaimInput{RequestKey: "scheduled-check", Capacity: acceptanceCapacity, WindowFreeCheck: true, SupportsScheduledPublish: true}
	for _, clock := range []time.Time{beforeDue, due} {
		if claim, err := s.ClaimPublicCheckV2(actor, request, clock); err != nil || claim != nil {
			t.Fatalf("claim outside scheduler eligibility: %+v %v", claim, err)
		}
		if err := s.SchedulePublicCheck(clock); err != nil {
			t.Fatal(err)
		}
	}
	if claim, err := s.ClaimPublicCheck(9, due); err != nil || claim != nil {
		t.Fatalf("non-admission verifier received a scheduled task: %+v %v", claim, err)
	}
	for _, old := range []model.CheckClaimInput{
		{RequestKey: "legacy-window-check", Capacity: acceptanceCapacity},
		{RequestKey: "legacy-window-free-check", Capacity: acceptanceCapacity, WindowFreeCheck: true},
	} {
		if claim, err := s.ClaimPublicCheckV2(actor, old, due); err != nil || claim != nil {
			t.Fatalf("old verifier received a scheduled task: %+v %v", claim, err)
		}
	}
	got, err := s.ClaimPublicCheckV2(actor, request, due)
	check, ok := got.(model.PublicCheckClaim)
	if err != nil || !ok || check.Task.ID != c.Task.ID || check.Task.Status != model.StatusScheduled || check.Attempt.ID != c.Attempt.ID || check.Generation != 1 {
		t.Fatalf("first scheduled check: %+v %v", got, err)
	}
	withoutCapability := request
	withoutCapability.SupportsScheduledPublish = false
	if claim, err := s.ClaimPublicCheckV2(actor, withoutCapability, due); claim != nil || !errors.Is(err, repo.ErrAgentUpgrade) {
		t.Fatalf("old verifier replay returned an active scheduled snapshot: %+v %v", claim, err)
	}
	replayed, err := s.ClaimPublicCheckV2(actor, request, due)
	active, ok := replayed.(model.PublicCheckClaim)
	if err != nil || !ok || !active.Replayed || active.ReservationID != check.ReservationID || active.Generation != check.Generation {
		t.Fatalf("compatible verifier did not recover its original reservation: %+v %v", replayed, err)
	}
	observation := publicResolution(*c, check.Task)
	observation.PublishedAt = &at
	result := model.PublicCheckReport{ReservationID: check.ReservationID, Generation: check.Generation, Observation: observation, LookupResult: "found", ProfileDisposition: "untouched"}
	result.Observation.Evidence.SceneClosed = false
	if ack, err := s.ObservePublication(check.Task, 9, result, due); err != nil || !ack.Released {
		t.Fatalf("read-only verification: %+v %v", ack, err)
	}
	verified, err := s.Get(c.Task.ID)
	if err != nil || verified.Status != model.StatusPublished || verified.WorkID == nil || verified.AttemptCount != 1 || verified.AcceptedAt == nil || !verified.AcceptedAt.Equal(now) || verified.PublishedAt == nil || !verified.PublishedAt.Equal(at) {
		t.Fatalf("verified result: %+v %v", verified, err)
	}
	batch, err = s.GetBatch(b.ID)
	if err != nil || batch.Execution.TaskCounts[model.StatusScheduled] != 0 || batch.Execution.PublishedCount != 1 {
		t.Fatalf("public batch progress: %+v %v", batch.Execution, err)
	}
}

func TestLiveScheduledReceiptRequiresFrozenAppointment(t *testing.T) {
	s, _, now := testExecutableBatch(t, 1, 1, "auto_continue")
	c := acceptanceClaim(t, s, "immediate", now)
	if _, err := s.Complete(c.Task, 9, scheduledCompletion(t, s, c, now), now); !errors.Is(err, repo.ErrConflict) {
		t.Fatalf("scheduled receipt for an immediate task: %v", err)
	}
	v, err := s.Get(c.Task.ID)
	if err != nil || v.Status != model.StatusRunning || v.AcceptedAt != nil || v.WorkID != nil {
		t.Fatalf("rejected receipt changed task: %+v %v", v, err)
	}
}

func TestLiveLegacyClaimSkipsScheduledRowsWithoutBlockingImmediateBatchWork(t *testing.T) {
	at := time.Now().UTC().Add(time.Hour).Truncate(time.Minute)
	s, b, now := testExecutableBatchWithSchedule(t, 2, 1, "auto_continue", &at, at.Add(-time.Hour))
	legacy, err := s.ClaimWithCapacity(9, "legacy-without-capability", acceptanceCapacity, now)
	if err != nil || legacy == nil || legacy.Task.TaskOrder != 1 || legacy.Attempt.Input.ScheduledPublishAt != nil {
		t.Fatalf("legacy Agent did not skip scheduled row: %+v %v", legacy, err)
	}
	batch, err := s.GetBatch(b.ID)
	if err != nil || batch.Execution.TaskCounts[model.StatusPending] != 1 || len(batch.Execution.TaskIDs) != 1 {
		t.Fatalf("legacy claim assigned an unsupported row to its group: %+v %v", batch.Execution, err)
	}
}

func TestLiveLegacyClaimRechecksScheduleInsideTransaction(t *testing.T) {
	s, makeTask := executionStore(t)
	v := makeTask("schedule-race", 42, "fixture-uid")
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := s.Start(v, v.Revision, 9, now); err != nil {
		t.Fatal(err)
	}
	at := now.Add(time.Hour).Truncate(time.Minute)
	readInput := s.ReadInput
	changed := false
	s.ReadInput = func(tx *gorm.DB, candidate model.Task) (model.ExecutionInput, error) {
		if !changed {
			changed = true
			if err := s.DB.Model(&model.Task{}).Where("id=?", candidate.ID).UpdateColumn("scheduled_publish_at", at).Error; err != nil {
				return model.ExecutionInput{}, err
			}
		}
		return readInput(tx, candidate)
	}
	if claim, err := s.ClaimWithCapacity(9, "schedule-race-claim", acceptanceCapacity, now); err != nil || claim != nil || !changed {
		t.Fatalf("legacy claim used a stale immediate-publish candidate: %+v %v", claim, err)
	}
	current, err := s.Get(v.ID)
	if err != nil || current.Status != model.StatusQueued || current.CurrentAttemptID != nil || current.ScheduledPublishAt == nil || !current.ScheduledPublishAt.Equal(at) {
		t.Fatalf("task was modified by the stale claim: %+v %v", current, err)
	}
}

func TestLiveScheduledPublicCheckSettlesUnreceivedWithoutCapability(t *testing.T) {
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Minute)
	s, _, now := testExecutableBatchWithSchedule(t, 1, 1, "auto_continue", &at, at.Add(-time.Hour))
	publish, err := s.ClaimWithCapabilities(9, "schedule-for-recovery", acceptanceCapacity, nil, []string{"baidu"}, now)
	if err != nil || publish == nil {
		t.Fatalf("publishing claim: %+v %v", publish, err)
	}
	completion := scheduledCompletion(t, s, publish, now)
	completion.SceneClosed = true
	if _, err = s.Complete(publish.Task, 9, completion, now); err != nil {
		t.Fatal(err)
	}
	due := at.Add(time.Minute)
	if err := s.SchedulePublicCheck(due); err != nil {
		t.Fatal(err)
	}
	actor := model.CheckActor{UserID: 9, SessionID: "original-check-session", Current: true}
	request := model.CheckClaimInput{RequestKey: "scheduled-lost-response", Capacity: acceptanceCapacity, WindowFreeCheck: true, SupportsScheduledPublish: true}
	got, err := s.ClaimPublicCheckV2(actor, request, due)
	claim, ok := got.(model.PublicCheckClaim)
	if err != nil || !ok || claim.Task.ID != publish.Task.ID || claim.ReservationID == 0 {
		t.Fatalf("scheduled check: %+v %v", got, err)
	}
	actor.Current = false
	settled, err := s.ClaimPublicCheckV2(actor, model.CheckClaimInput{RequestKey: request.RequestKey, SettleUnreceived: true}, due)
	ack, ok := settled.(model.PublicCheckReleaseAck)
	if err != nil || !ok || !ack.Released || ack.ReservationID != claim.ReservationID || ack.Generation != claim.Generation {
		t.Fatalf("original ReportSafe settlement: %+v %v", settled, err)
	}
	actor.Current = true
	request.SupportsScheduledPublish = false
	replayed, err := s.ClaimPublicCheckV2(actor, request, due)
	released, ok := replayed.(model.PublicCheckReleaseAck)
	if err != nil || !ok || released != ack {
		t.Fatalf("released acknowledgement replay: %+v %v", replayed, err)
	}
}
