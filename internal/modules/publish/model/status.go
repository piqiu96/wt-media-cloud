package model

// Status belongs to a publication task; other task modules own their statuses.
type Status string

const (
	StatusPending   Status = "pending"
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusUncertain Status = "uncertain"
	StatusReviewing Status = "reviewing"
	StatusScheduled Status = "scheduled"
	StatusFailed    Status = "failed"
	StatusPublished Status = "published"
	StatusCancelled Status = "cancelled"
)

func (s Status) Valid() bool {
	switch s {
	case StatusPending, StatusQueued, StatusRunning, StatusUncertain, StatusReviewing, StatusScheduled, StatusFailed, StatusPublished, StatusCancelled:
		return true
	}
	return false
}

// AttemptStatus describes one execution attempt, independently of task status.
type AttemptStatus string

const (
	AttemptStatusRunning     AttemptStatus = "running"
	AttemptStatusCompleted   AttemptStatus = "completed"
	AttemptStatusInterrupted AttemptStatus = "interrupted"
)

// AttemptStage records progress within an execution attempt.
type AttemptStage string

const (
	AttemptStageClaimed        AttemptStage = "claimed"
	AttemptStagePreparing      AttemptStage = "preparing"
	AttemptStageReady          AttemptStage = "ready"
	AttemptStageSubmitting     AttemptStage = "submitting"
	AttemptStageConnectionLost AttemptStage = "connection_lost"
	AttemptStageFinished       AttemptStage = "finished"
)

func (s Status) AwaitingPublicVerification() bool {
	return s == StatusReviewing || s == StatusScheduled
}
