package model

import (
	"time"

	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

type Counts struct {
	View     *uint64 `json:"view"`
	Like     *uint64 `json:"like"`
	Favorite *uint64 `json:"favorite"`
	Coin     *uint64 `json:"coin"`
	Reply    *uint64 `json:"reply"`
	Danmaku  *uint64 `json:"danmaku"`
}

const (
	PlatformBilibili = platform.Bilibili
	PlatformBaidu    = platform.Baidu

	// IEEE-754 Number.MAX_SAFE_INTEGER (2^53 - 1).
	maxSafeMetricCount = 1<<53 - 1
)

func MetricsSource(p string) string {
	switch p {
	case PlatformBaidu:
		return "baidu_creator_backend"
	case PlatformBilibili:
		return "bilibili_creator_backend"
	default:
		return ""
	}
}

func SupportsMetrics(p string) bool {
	return platform.IsPublishable(p)
}

func (v Counts) Valid(p string) bool {
	if v.View == nil {
		return false
	}
	var requireAll bool
	switch p {
	case PlatformBaidu:
		requireAll = false
	case PlatformBilibili:
		requireAll = true
	default:
		return false
	}
	for _, n := range []*uint64{v.View, v.Like, v.Favorite, v.Coin, v.Reply, v.Danmaku} {
		if n == nil && requireAll || n != nil && *n > maxSafeMetricCount {
			return false
		}
	}
	return true
}

type ViewDeltas struct {
	DeltaView1h  *uint64 `json:"delta_view_1h" gorm:"column:delta_view_1h"`
	DeltaView6h  *uint64 `json:"delta_view_6h" gorm:"column:delta_view_6h"`
	DeltaView24h *uint64 `json:"delta_view_24h" gorm:"column:delta_view_24h"`
}

type Metrics struct {
	ViewDeltas         `gorm:"embedded"`
	AutoCollectStopped bool   `json:"auto_collect_stopped"`
	WorkID             uint64 `json:"-" gorm:"primaryKey"`
	Counts             `gorm:"embedded"`
	CollectedAt        *time.Time `json:"collected_at"`
	LastAttemptAt      *time.Time `json:"last_attempt_at"`
	Status             string     `json:"status"`
	LastError          string     `json:"last_error"`
	Source             string     `json:"source"`
	NextAttemptAt      time.Time  `json:"-"`
	Failures           uint       `json:"-"`
	LeaseToken         string     `json:"-"`
	LeaseUntil         *time.Time `json:"-"`
}

func (Metrics) TableName() string { return "work_metric" }

type MetricSnapshot struct {
	ID          uint64
	WorkID      uint64
	Counts      `gorm:"embedded"`
	CollectedAt time.Time
}

func (MetricSnapshot) TableName() string { return "work_metric_snapshot" }

type TrendPoint struct {
	CollectedAt time.Time `json:"collected_at"`
	ViewDeltas  `gorm:"embedded"`
}

type RefreshResult struct {
	QueuedWorkIDs      []string `json:"queued_work_ids"`
	SkippedWorkIDs     []string `json:"skipped_work_ids"`
	QueuedAccountIDs   []string `json:"queued_account_ids,omitempty"`
	CooldownAccountIDs []string `json:"cooldown_account_ids,omitempty"`
	PausedAccountIDs   []string `json:"paused_account_ids,omitempty"`
}

type AccountWorkRef struct {
	WorkID               uint64 `json:"work_id,string"`
	PlatformWorkID       string `json:"platform_work_id"`
	PlatformSubmissionID string `json:"platform_submission_id,omitempty"`
	Title                string `json:"title,omitempty"`
}

type AccountMetricsClaim struct {
	Mode                 string           `json:"mode"` // "account_page" | "direct_work"
	MediaAccountID       uint64           `json:"media_account_id,string"`
	Platform             string           `json:"platform"`
	PlatformAccountUID   string           `json:"platform_account_uid"`
	ProfileID            string           `json:"profile_id,omitempty"`
	BitProfileID         string           `json:"bit_profile_id"`
	BitMainUserID        string           `json:"bit_main_user_id"`
	LeaseToken           string           `json:"lease_token"`
	WorkID               uint64           `json:"work_id,string,omitempty"`
	PlatformWorkID       string           `json:"platform_work_id,omitempty"`
	PlatformSubmissionID string           `json:"platform_submission_id,omitempty"`
	Works                []AccountWorkRef `json:"works,omitempty"`
	RequestedWorkIDs     []string         `json:"requested_work_ids,omitempty"`
}

type AccountMetricItem struct {
	WorkID         uint64  `json:"work_id,string"`
	PlatformWorkID string  `json:"platform_work_id"`
	Counts         *Counts `json:"counts,omitempty"`
	Error          string  `json:"error,omitempty"`
}

type AccountMetricsReport struct {
	LeaseToken   string              `json:"lease_token"`
	Items        []AccountMetricItem `json:"items"`
	Error        string              `json:"error,omitempty"`
	ErrorMessage string              `json:"error_message,omitempty"`
}

type MetricsClaim struct {
	PlatformSubmissionID string `json:"platform_submission_id,omitempty"`
	BitMainUserID        string `json:"bit_main_user_id,omitempty"`
	Platform             string `json:"platform"`
	MediaAccountID       string `json:"media_account_id,omitempty"`
	ProfileID            string `json:"profile_id,omitempty"`
	BitProfileID         string `json:"bit_profile_id,omitempty"`
	WorkID               uint64 `json:"work_id,string"`
	PlatformWorkID       string `json:"platform_work_id"`
	PlatformAccountUID   string `json:"platform_account_uid"`
	LeaseToken           string `json:"lease_token"`
}
type MetricsReport struct {
	LeaseToken         string  `json:"lease_token"`
	PlatformWorkID     string  `json:"platform_work_id"`
	PlatformAccountUID string  `json:"platform_account_uid"`
	Counts             *Counts `json:"counts"`
	Error              string  `json:"error"`
}
