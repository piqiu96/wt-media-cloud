package model

import "time"

const (
	ReplicationPending           = "pending"
	ReplicationMaterialPreparing = "material_preparing"
	ReplicationMaterialFailed    = "material_failed"
	ReplicationComposing         = "composing"
	ReplicationComposePartial    = "compose_partial"
	ReplicationPublishReady      = "publish_ready"
	ReplicationPublishing        = "publishing"
	ReplicationCompleted         = "completed"
	ReplicationPartialCompleted  = "partial_completed"
	ReplicationFailed            = "failed"
	ReplicationCancelled         = "cancelled"
)

func ReplicationTransition(status, action string) (string, bool) {
	var next string
	switch action {
	case "start":
		if status == ReplicationPending {
			next = ReplicationMaterialPreparing
		}
	case "retry-material", "upload-material":
		if status == ReplicationMaterialFailed {
			next = ReplicationMaterialPreparing
		}
	case "retry-compose", "degrade-to-publish":
		if status == ReplicationComposePartial {
			next = ReplicationComposing
		}
	case "publish":
		if status == ReplicationPublishReady {
			next = ReplicationPublishReady
		}
	case "cancel":
		if status == ReplicationPending || status == ReplicationMaterialPreparing || status == ReplicationMaterialFailed || status == ReplicationComposePartial {
			next = ReplicationCancelled
		}
	}
	return next, next != ""
}

func ReplicationTerminalStatus(target, published uint) string {
	if published == 0 {
		return ReplicationFailed
	}
	if published >= target {
		return ReplicationCompleted
	}
	return ReplicationPartialCompleted
}

func ValidReplicationStatus(status string) bool {
	switch status {
	case ReplicationPending, ReplicationMaterialPreparing, ReplicationMaterialFailed, ReplicationComposing, ReplicationComposePartial,
		ReplicationPublishReady, ReplicationPublishing, ReplicationCompleted, ReplicationPartialCompleted, ReplicationFailed, ReplicationCancelled:
		return true
	}
	return false
}

const (
	ReplicationCoverDirect   = "direct"
	ReplicationCoverTemplate = "template"
)

type ReplicationPreset struct {
	CopywritingStyleID     string `json:"copywriting_style_id"`
	CoverMode              string `json:"cover_mode,omitempty"`
	CoverTemplateID        uint64 `json:"cover_template_id,string,omitempty"`
	BackgroundImageAssetID uint64 `json:"background_image_asset_id,string,omitempty"`
}

func (p ReplicationPreset) EffectiveCoverMode() string {
	switch p.CoverMode {
	case ReplicationCoverDirect:
		return ReplicationCoverDirect
	case ReplicationCoverTemplate:
		return ReplicationCoverTemplate
	default:
		if p.CoverTemplateID > 0 {
			return ReplicationCoverTemplate
		}
		return ReplicationCoverDirect
	}
}

type ReplicationTask struct {
	ID                       uint64            `json:"id,string"`
	TeamID                   int64             `json:"team_id,string"`
	OperatorID               int64             `json:"operator_id,string"`
	CategoryID               int64             `json:"category_id,string"`
	Name                     string            `json:"name"`
	Mode                     string            `json:"mode"`
	SourceWorkID             *uint64           `json:"source_work_id,string,omitempty"`
	SourceURL                string            `json:"source_url"`
	ReferenceTitle           string            `json:"reference_title"`
	Platform                 string            `gorm:"column:target_platform" json:"platform"`
	ComposeStrategyID        int64             `json:"compose_strategy_id,string"`
	TargetCount              uint              `json:"target_count"`
	ContentPreset            ReplicationPreset `gorm:"column:content_preset_json;serializer:json" json:"content_preset"`
	MaterialID               *int64            `json:"material_id,string,omitempty"`
	ComposeBatchID           *int64            `json:"compose_batch_id,string,omitempty"`
	PublicationBatchRevision *uint64           `json:"-"`
	PublicationBatchID       *uint64           `json:"publication_batch_id,string,omitempty"`
	UploadedFileID           *int64            `json:"uploaded_file_id,string,omitempty"`
	Status                   string            `json:"status"`
	HasException             bool              `json:"has_exception"`
	ComposedCount            uint              `json:"composed_count"`
	PublishedCount           uint              `json:"published_count"`
	Revision                 uint64            `json:"revision,string"`
	RequestKey               string            `json:"-"`
	RequestHash              string            `json:"-"`
	Operation                string            `json:"-"`
	OperationToken           *string           `json:"-"`
	OperationUntil           *time.Time        `json:"-"`
	OperationItemID          *uint64           `json:"-"`
	Degraded                 bool              `json:"-"`
	ErrorMessage             string            `json:"error_message"`
	CreatedAt                time.Time         `json:"created_at"`
	UpdatedAt                time.Time         `json:"updated_at"`
	Items                    []ReplicationItem `gorm:"-" json:"items,omitempty"`
}

func (ReplicationTask) TableName() string { return "work_replication_task" }

type ReplicationItem struct {
	ID                 uint64  `json:"id,string"`
	ReplicationTaskID  uint64  `json:"-"`
	ItemOrder          uint    `json:"item_order"`
	MediaAccountID     uint64  `json:"media_account_id,string"`
	PlatformAccountUID string  `json:"-"`
	ComposeTaskID      *int64  `json:"compose_task_id,string,omitempty"`
	CompositeOutputID  *int64  `json:"composite_output_id,string,omitempty"`
	PublicationTaskID  *uint64 `json:"publication_task_id,string,omitempty"`
	WorkID             *uint64 `json:"work_id,string,omitempty"`
	Status             string  `json:"status"`
	Title              string  `json:"title"`
	CoverFileID        *int64  `json:"-"`
	CoverURL           string  `gorm:"-" json:"cover_url"`
	CoverVersion       string  `gorm:"-" json:"cover_version,omitempty"`
	VideoURL           string  `json:"video_url"`
	ErrorMessage       string  `json:"error_message"`
	PreparedCandidate  *string `json:"-"`
	CandidateFileIDs   []int64 `gorm:"-" json:"-"`
}

func (ReplicationItem) TableName() string { return "work_replication_item" }
