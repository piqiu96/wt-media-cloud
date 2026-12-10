package model

import (
	"encoding/json"
	"time"
)

type PublicCheckClaim struct {
	WindowFreeCheck           bool    `json:"window_free_check,omitempty"`
	PlatformCoverSupported    bool    `json:"platform_cover_supported,omitempty"`
	BaiduUntouchedPublication bool    `json:"baidu_untouched_publication,omitempty"`
	IndependentProfileRead    bool    `json:"independent_profile_read,omitempty"`
	ReservationID             uint64  `json:"reservation_id,string,omitempty"`
	ReservationState          string  `json:"reservation_state,omitempty"`
	Replayed                  bool    `json:"replayed"`
	BrowserFallbackAllowed    bool    `json:"browser_fallback_allowed"`
	Task                      Task    `json:"task"`
	Attempt                   Attempt `json:"attempt"`
	Generation                uint64  `json:"generation,string"`
	ExpectedRevision          uint64  `json:"expected_revision,string"`
}
type PublicCheckReport struct {
	ReservationID      uint64           `json:"reservation_id,string"`
	ProfileDisposition string           `json:"profile_disposition"`
	BrowserUsed        bool             `json:"browser_used,omitempty"`
	Retryable          *bool            `json:"retryable,omitempty"`
	LookupResult       string           `json:"lookup_result,omitempty"`
	Generation         uint64           `json:"generation,string"`
	Observation        ResultResolution `json:"observation"`
}

func (r PublicCheckReport) Valid() bool {
	return r.ValidFor("baidu")
}

func (r PublicCheckReport) ValidFor(platform string) bool {
	if r.Retryable != nil && r.LookupResult != "blocked" {
		return false
	}
	observation := r.Observation
	if r.ReservationID != 0 {
		if !ValidProfileDisposition(r.ProfileDisposition) {
			return false
		}
		untouched := r.ProfileDisposition == "untouched"
		if r.BrowserUsed && r.ProfileDisposition != "closed" && !untouched {
			return false
		}
		if observation.Evidence.SceneClosed == untouched {
			return false
		}
		// ResultResolution validates the common evidence fields. The check-specific
		// disposition above supplies the scene assertion for this read-only path.
		observation.Evidence.SceneClosed = true
	}
	lookupValid := r.LookupResult == "" || (r.LookupResult == "found" && (observation.Conclusion == StatusReviewing || observation.Conclusion == StatusPublished)) || (r.LookupResult == "not_found" && observation.Conclusion == StatusUncertain && observation.Evidence.SceneClosed && !observation.Evidence.WorkMatched) || (r.LookupResult == "blocked" && observation.Conclusion == StatusUncertain)
	return lookupValid && r.Generation > 0 && observation.ValidFor(platform) && (observation.Conclusion == StatusUncertain || observation.Conclusion == StatusReviewing || observation.Conclusion == StatusPublished)
}

type PublicCheckAcknowledgement struct {
	ReservationID   uint64 `json:"reservation_id,string,omitempty"`
	Released        bool   `json:"released,omitempty"`
	PublicationID   uint64 `json:"publication_id,string"`
	AttemptID       uint64 `json:"attempt_id,string"`
	Generation      uint64 `json:"generation,string"`
	ObservationHash string `json:"observation_hash"`
}
type PublicationObservation struct {
	ID               uint64          `json:"id,string"`
	PublicationID    uint64          `json:"publication_id,string"`
	AttemptID        uint64          `json:"attempt_id,string"`
	ObserverID       int64           `json:"observer_id,string"`
	Generation       uint64          `json:"generation,string"`
	ExpectedRevision uint64          `json:"expected_revision,string"`
	ObservationHash  string          `json:"observation_hash"`
	Observation      json.RawMessage `json:"observation" gorm:"column:observation_json"`
	ObservedAt       time.Time       `json:"observed_at"`
}

func (PublicationObservation) TableName() string { return "publication_observation" }

type CheckActor struct {
	UserID    int64
	SessionID string
	Current   bool
}

type CheckClaimInput struct {
	SupportsScheduledPublish bool              `json:"supports_scheduled_publish,omitempty"`
	WindowFreeCheck          bool              `json:"window_free_check,omitempty"`
	SupportedPlatforms       []string          `json:"supported_platforms,omitempty"`
	RequestKey               string            `json:"request_key"`
	Capacity                 ExecutionCapacity `json:"capacity"`
	SettleUnreceived         bool              `json:"settle_unreceived"`
}

type CancelledCheckClaim struct {
	RequestKey       string `json:"request_key"`
	ReservationState string `json:"reservation_state"`
}

type PublicCheckRelease struct {
	ReleaseOnly        bool   `json:"release_only"`
	ReservationID      uint64 `json:"reservation_id,string"`
	AttemptID          uint64 `json:"attempt_id,string"`
	Generation         uint64 `json:"generation,string"`
	ProfileDisposition string `json:"profile_disposition"`
}

type PublicCheckReleaseAck struct {
	PublicationID    uint64 `json:"publication_id,string"`
	AttemptID        uint64 `json:"attempt_id,string"`
	Generation       uint64 `json:"generation,string"`
	ReservationID    uint64 `json:"reservation_id,string"`
	Released         bool   `json:"released"`
	ObservationHash  string `json:"observation_hash,omitempty"`
	ReservationState string `json:"reservation_state,omitempty"`
	Replayed         bool   `json:"replayed,omitempty"`
}

func ValidProfileDisposition(v string) bool {
	return v == "not_opened" || v == "closed" || v == "untouched"
}

func (r PublicCheckRelease) Valid() bool {
	return r.ReleaseOnly && r.ReservationID > 0 && r.AttemptID > 0 && r.Generation > 0 && ValidProfileDisposition(r.ProfileDisposition)
}

type PublicCheckProgress struct {
	ReservationID uint64 `json:"reservation_id,string"`
	Generation    uint64 `json:"generation,string"`
	Stage         string `json:"stage"`
}
