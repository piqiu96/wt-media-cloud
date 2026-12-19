package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"
)

type CoverCrop struct {
	SourceFileID int64   `json:"source_file_id,string"`
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
}

func (crop *CoverCrop) UnmarshalJSON(data []byte) error {
	var input struct {
		SourceFileID int64    `json:"source_file_id,string"`
		X            *float64 `json:"x"`
		Y            *float64 `json:"y"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return err
	}
	if input.X == nil || input.Y == nil || input.SourceFileID <= 0 {
		return errors.New("incomplete cover crop")
	}
	*crop = CoverCrop{SourceFileID: input.SourceFileID, X: *input.X, Y: *input.Y}
	return nil
}

type CoverRender struct {
	TemplateID             uint64 `json:"template_id,string"`
	PublishedRevision      uint32 `json:"published_revision"`
	Title                  string `json:"title"`
	BackgroundImageAssetID uint64 `json:"background_image_asset_id,string"`
	BackgroundOutputID     int64  `json:"background_output_id,string"`
	RenderInputHash        string `json:"render_input_hash"`
}

type Content struct {
	CoverCrop           *CoverCrop       `json:"cover_crop,omitempty"`
	PortraitCoverCrop   *CoverCrop       `json:"portrait_cover_crop,omitempty"`
	SpaceCoverCrop      *CoverCrop       `json:"space_cover_crop,omitempty"`
	PortraitCoverFileID int64            `json:"portrait_cover_file_id,string"`
	PortraitCoverRender *CoverRender     `json:"portrait_cover_render,omitempty"`
	CoverRender         *CoverRender     `json:"cover_render,omitempty"`
	Description         string           `json:"description"`
	CoverFileID         int64            `json:"cover_file_id,string"`
	Topics              string           `json:"topics"`
	Declaration         string           `json:"declaration"`
	Confirmed           bool             `json:"confirmed"`
	Title               string           `json:"title,omitempty"`
	Bilibili            *BilibiliContent `json:"bilibili,omitempty"`
	SpaceCoverFileID    int64            `json:"space_cover_file_id,string,omitempty"`
	SpaceCoverRender    *CoverRender     `json:"space_cover_render,omitempty"`
}

type BilibiliContent struct {
	PartitionID    int64    `json:"partition_id"`
	PartitionName  string   `json:"partition_name"`
	Tags           []string `json:"tags"`
	RightsReserved bool     `json:"rights_reserved"`
	Source         string   `json:"source,omitempty"`
	Statement      string   `json:"statement"`
	Visibility     string   `json:"visibility"`
}

func (c Content) PublicationTitle(platform string) string {
	if platform == "bilibili" {
		return c.Title
	}
	return c.Description
}

type Task struct {
	LatestManualVerification *LatestManualVerification `json:"latest_manual_verification" gorm:"column:latest_manual_verification_json;serializer:json"`
	VerificationRequired     bool                      `json:"verification_required" gorm:"-"`

	BatchID              *uint64             `json:"batch_id,string"`
	TaskOrder            uint32              `json:"task_order"`
	RowKey               *string             `json:"row_key,omitempty"`
	ExecutionGroupNo     *uint32             `json:"execution_group_no"`
	ExecutionStage       *AttemptStage       `json:"execution_stage" gorm:"->;-:migration"`
	BlockCode            string              `json:"block_code,omitempty" gorm:"-"`
	ExecutionBlock       *TaskExecutionBlock `json:"execution_block,omitempty" gorm:"-"`
	AllowedActions       *[]string           `json:"allowed_actions,omitempty" gorm:"-"`
	DisabledReasons      map[string]string   `json:"disabled_reasons,omitempty" gorm:"-"`
	SuggestedWorkURL     string              `json:"suggested_work_url,omitempty" gorm:"-"`
	PreviewURL           string              `json:"preview_url,omitempty" gorm:"-"`
	ManualPublishReady   bool                `json:"-" gorm:"-"`
	ManualAttempt        bool                `json:"-" gorm:"-"`
	ManualResolveReady   bool                `json:"-" gorm:"-"`
	CheckBrowserUsedAt   *time.Time          `json:"-"`
	CheckNotFoundCount   uint32              `json:"-"`
	CheckStoppedAt       *time.Time          `json:"-"`
	NextCheckAt          *time.Time          `json:"-"`
	CheckGeneration      uint64              `json:"-"`
	LastCheckedAt        *time.Time          `json:"last_checked_at"`
	LastCheckMessage     *string             `json:"last_check_message"`
	CanEditFailed        bool                `json:"can_edit_failed" gorm:"-"`
	CanCancel            bool                `json:"can_cancel" gorm:"->;-:migration"`
	CancelRequestedAt    *time.Time          `json:"cancel_requested_at"`
	AcceptedAt           *time.Time          `json:"accepted_at"`
	PublishedAt          *time.Time          `json:"published_at"`
	PlatformSubmissionID *string             `json:"platform_submission_id"`
	TargetURL            *string             `json:"target_url"`
	WorkID               *uint64             `json:"work_id,string"`
	PlatformWorkID       *string             `json:"platform_work_id"`
	WorkURL              *string             `json:"work_url"`
	FailureCode          *string             `json:"failure_code"`
	FailureMessage       *string             `json:"failure_message"`

	CheckRetryAvailable    bool       `json:"check_retry_available"`
	ManualCheckRequestedAt *time.Time `json:"manual_check_requested_at"`
	LastManualCheckAt      *time.Time `json:"last_manual_check_at,omitempty"`

	ScheduledResolveReady bool `json:"-" gorm:"-"`
	FailedAttemptUnsafe   bool `json:"-" gorm:"-"`

	AuditActor         int64           `json:"-" gorm:"-"`
	ID                 uint64          `json:"id,string"`
	TeamID             int64           `json:"team_id,string"`
	OperatorID         int64           `json:"operator_id,string"`
	Platform           string          `json:"platform"`
	CategoryID         int64           `json:"category_id,string"`
	MediaAccountID     uint64          `json:"media_account_id,string"`
	CompositeOutputID  int64           `json:"composite_output_id,string"`
	PlatformAccountUID string          `json:"platform_account_uid"`
	CoverFileID        int64           `json:"-"`
	ResourceSnapshot   json.RawMessage `json:"resources" gorm:"column:resource_snapshot_json"`
	Content            Content         `json:"content" gorm:"column:content_json;serializer:json"`
	Status             Status          `json:"status"`
	CurrentAttemptID   *uint64         `json:"current_attempt_id,string"`
	AttemptCount       uint32          `json:"attempt_count"`
	ScheduledPublishAt *time.Time      `json:"scheduled_publish_at" gorm:"default:null"`
	NotBefore          *time.Time      `json:"not_before"`
	AuthorizedAt       *time.Time      `json:"authorized_at"`
	Revision           uint64          `json:"revision,string"`
	CreatedBy          int64           `json:"created_by,string"`
	RequestKey         string          `json:"request_key"`
	RequestHash        string          `json:"-"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

type TaskExecutionBlock struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (Task) TableName() string { return "publication_task" }
