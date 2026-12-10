package service

import (
	"context"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

type manualClaimTestRepository struct {
	ExecutionRepository
	claim *model.Claim
}

func (r manualClaimTestRepository) ManualClaim(_ uint64, _ int64, _ model.ManualClaimRequest, _ time.Time) (*model.Claim, error) {
	return r.claim, nil
}

func TestManualClaimRecoveryNeverGrantsFiles(t *testing.T) {
	attemptID := uint64(2)
	claim := model.Claim{Task: model.Task{ID: 1, CurrentAttemptID: &attemptID, Status: model.StatusRunning},
		Attempt: model.Attempt{ID: attemptID, Status: model.AttemptStatusRunning, Stage: model.AttemptStageClaimed}, Replayed: true}
	service := ExecutionService{Repo: manualClaimTestRepository{claim: &claim}, Grant: func(context.Context, model.Claim) (FileGrants, error) {
		t.Fatal("recovery issued fresh file grants")
		return FileGrants{}, nil
	}}
	in := model.ManualClaimRequest{ExpectedRevision: 1, RequestKey: "pending-key", RecoveryOnly: true,
		Capacity: model.ExecutionCapacity{AutomaticSlots: 1, WindowSlots: 1}}
	replay, err := service.ManualClaim(context.Background(), 9, 1, in)
	if err != nil || replay == nil || !replay.Replayed || replay.Files != nil {
		t.Fatalf("manual recovery: %+v %v", replay, err)
	}
	service.Repo = manualClaimTestRepository{}
	replay, err = service.ManualClaim(context.Background(), 9, 1, in)
	if err != nil || replay != nil {
		t.Fatalf("absent manual recovery: %+v %v", replay, err)
	}
}
