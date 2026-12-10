package repository

import (
	"testing"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func TestManualClaimStatusRejectsAwaitingHuman(t *testing.T) {
	if manualClaimStatus(model.Task{Status: model.StatusAwaitingHuman}) {
		t.Fatal("awaiting-human task must resume its original attempt")
	}
}
