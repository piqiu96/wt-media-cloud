package model

import (
	"time"

	"github.com/wt-media/wt-media-cloud/internal/shared/syncstate"
)

const (
	StatusNormal            = "normal"
	StatusSuspectedAbnormal = "suspected_abnormal"
	StatusUnavailable       = "unavailable"
	TagViral                = "viral"
	TagHighPotential        = "high_potential"
	TagWatch                = "watch"
	TagSourceAuto           = "auto"
	TagSourceManual         = "manual"
)

type Tag struct {
	Tag    string `json:"tag"`
	Source string `json:"source"`
}

type Work struct {
	PlatformSubmissionID string    `json:"-"`
	WorkStatus           string    `json:"work_status" gorm:"default:normal"`
	Tags                 []Tag     `json:"tags" gorm:"column:tags_json;serializer:json;default:(-)"`
	CommentCount         uint32    `json:"comment_count"`
	UnreadCommentCount   uint32    `json:"unread_comment_count"`
	HasPinnedComment     bool                  `json:"has_pinned_comment"`
	PinnedCommentSummary string                `json:"pinned_comment_summary"`
	LastCommentedAt      *time.Time            `json:"last_commented_at,omitempty"`
	PlatformCoverURL     string                `json:"platform_cover_url,omitempty"`
	Metrics              *Metrics              `json:"metrics" gorm:"foreignKey:WorkID;references:ID"`
	MetricsSync          *syncstate.StatusView `json:"metrics_sync,omitempty" gorm:"-"`
	AccountName          string    `json:"account_name"`
	CoverResourcePath    string    `json:"cover_resource_path"`
	CoverThumbnailURL    string    `json:"cover_thumbnail_url,omitempty" gorm:"-"`
	ID                   uint64    `json:"id,string"`
	Platform             string    `json:"platform"`
	PlatformWorkID       string    `json:"platform_work_id"`
	WorkURL              string    `json:"work_url"`
	PlatformAccountUID   string    `json:"platform_account_uid"`
	MediaAccountID       uint64    `json:"media_account_id,string"`
	OperatorID           int64     `json:"operator_id,string"`
	TeamID               int64     `json:"team_id,string"`
	CategoryID           int64     `json:"category_id,string"`
	PublicationID        uint64    `json:"publication_id,string"`
	AttemptID            uint64    `json:"attempt_id,string"`
	CompositeOutputID    int64     `json:"composite_output_id,string"`
	Title                string    `json:"title"`
	CoverFileID          int64     `json:"cover_file_id,string"`
	VideoSHA256          string    `json:"-"`
	PublishedAt          time.Time `json:"published_at"`
	FirstObservedAt      time.Time `json:"first_observed_at"`
}

func (Work) TableName() string { return "work" }
