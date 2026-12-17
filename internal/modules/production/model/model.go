// Package model owns the persisted facts for Cloud content production.
package model

import (
	"github.com/wt-media/wt-media-cloud/internal/infra/media"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/shared/identity"
)

type VideoStatus string

const (
	VideoNotDownloaded VideoStatus = "not_downloaded"
	VideoDownloading   VideoStatus = "downloading"
	VideoReady         VideoStatus = "ready"
	VideoFailed        VideoStatus = "failed"
)

type MaterialUsageStatus string

const (
	MaterialUsageActive  MaterialUsageStatus = "active"
	MaterialUsageRemoved MaterialUsageStatus = "removed"
)

// MaterialStatus is the library's own lifecycle, deliberately not VideoStatus:
// §7.2 of the frontend interaction standard forbids collapsing the two (a
// material may be paused and downloadable at once). Nothing writes Paused or
// Delisted yet, so every row reads Available — the rows' real state, not a
// placeholder for a missing column.
type MaterialStatus string

const (
	MaterialAvailable MaterialStatus = "available"
	MaterialPaused    MaterialStatus = "paused"
	MaterialDelisted  MaterialStatus = "delisted"
)

// My usage is a projection over successful outputs, not a stored state: it
// exists only for the current viewer and only while their own output row does.
const (
	MaterialMyUsageUsed   = "used"
	MaterialMyUsageUnused = "unused"
)

// MaterialOperatorUse is one known operator's successful-output count on a
// material. It is returned only to seniors and admins; ordinary operators get
// the counts without names.
type MaterialOperatorUse struct {
	ID          int64  `json:"id"`
	Name        string `json:"name,omitempty"`
	OutputCount int64  `json:"output_count"`
}

// MaterialUsageSummary is the team-scoped use fact of one material. OutputCount
// counts every successful output; OperatorCount counts only known operators, so
// historical rows with no operator still add to the former and not the latter.
type MaterialUsageSummary struct {
	OutputCount   int64                 `json:"output_count"`
	OperatorCount int64                 `json:"operator_count"`
	Operators     []MaterialOperatorUse `json:"operators,omitempty"`
}

// Material is the production projection of an M3 source material. It contains
// a Cloud-owned readiness projection, never a user-local file location.
type ComposeMaterialState struct {
	MaterialID     int64      `json:"material_id"`
	SuccessCount   int        `json:"success_count"`
	ActiveCount    int        `json:"active_count"`
	FailedCount    int        `json:"failed_count"`
	CancelledCount int        `json:"cancelled_count"`
	LastTaskAt     *time.Time `json:"last_task_at"`
}

type Material struct {
	Aspect          media.Aspect          `json:"aspect"`
	MetricPresence  map[string]bool       `json:"metric_presence,omitempty"`
	Selectable      *bool                 `json:"selectable,omitempty"`
	SelectionReason string                `json:"selection_reason,omitempty"`
	StrategyHistory *ComposeMaterialState `json:"strategy_history,omitempty"`
	ID              int64                 `json:"id"`
	TeamID          identity.TeamID       `json:"team_id"`
	CategoryID      *identity.CategoryID  `json:"category_id,omitempty"`
	SourceContentID int64                 `json:"source_content_id"`
	// PlatformContentID is the provider's own id for this video, carried so the
	// worker can ask the provider for the source by the id it knows. It is not
	// SourceContentID: that is this database's row id in `source_contents`, and a
	// provider asked for it answers that no such video exists. Hidden from JSON
	// because it is worker plumbing, not part of the material the UI reads.
	PlatformContentID string `json:"platform_content_id,omitempty"`
	Title             string `json:"title"`
	SourceURL         string `json:"source_url"`
	Platform          string `json:"platform"`
	AuthorName        string `json:"author_name,omitempty"`
	// CoverURL and AuthorHomeURL are the source row's own links, joined in by
	// the projection at read time rather than copied when the material was
	// materialized: the source row is the one fact, and a copy would be a second
	// one free to drift. The two lists identify a material by its cover, and the
	// detail drawer links to the author's home page (CHG-20260930-069).
	CoverURL          string `json:"cover_url,omitempty"`
	OriginalCoverURL  string `json:"-"`
	CoverThumbnailKey string `json:"-"`
	AuthorHomeURL     string `json:"author_home_url,omitempty"`
	// The source row's content-pool statistics, joined in at read time like the
	// links above: crawl-time decision data for the detail drawer (CHG-20260930-069).
	ViewCount        int64          `json:"view_count"`
	LikeCount        int64          `json:"like_count"`
	FavoriteCount    int64          `json:"favorite_count"`
	CommentCount     int64          `json:"comment_count"`
	ShareCount       int64          `json:"share_count"`
	MetricsUpdatedAt *time.Time     `json:"metrics_updated_at,omitempty"`
	PublishedAt      *time.Time     `json:"published_at,omitempty"`
	Status           MaterialStatus `json:"status"`
	VideoStatus      VideoStatus    `json:"video_status"`
	// UsageStatus and AddedAt are the viewing user's own relation, not a fact
	// about the material: two operators read the same row and may see different
	// values. Absent means no relation at all; `removed` is an existing relation
	// the user gave up, which counts as not joined on the library page.
	UsageStatus MaterialUsageStatus `json:"usage_status,omitempty"`
	AddedAt     *time.Time          `json:"added_at,omitempty"`
	// MyUsage answers whether this viewer is the operator of at least one
	// successful output. Usage is the team-scoped summary both the counts and
	// the names come from; names are only filled for seniors and admins.
	MyUsage string                `json:"my_usage,omitempty"`
	Usage   *MaterialUsageSummary `json:"usage,omitempty"`
	// CreatedBy is who put this material into the library — the operator who
	// converted the source, or the task's creator for an auto-materialized one.
	// It is a fact about the material, not about the viewer, so every role sees
	// it; the name is resolved from the user directory at read time and stays
	// empty when that user is gone, which the page renders as a dash rather than
	// inventing a person.
	CreatedBy       identity.UserID `json:"created_by"`
	CreatedByName   string          `json:"created_by_name,omitempty"`
	SourceObjectKey string          `json:"-"`
	VideoSizeBytes  *int64          `json:"video_size_bytes,omitempty"`
	VideoSHA256     string          `json:"video_sha256,omitempty"`
	VideoMedia      map[string]any  `json:"media_summary,omitempty"`
	VideoError      string          `json:"last_error,omitempty"`
	VideoPreparedAt *time.Time      `json:"video_prepared_at,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// MaterialUsage is the sole durable relationship behind “My Materials”.
// Removal retains the same record for traceability and later restoration.
type MaterialUsage struct {
	ID         int64               `json:"id"`
	TeamID     identity.TeamID     `json:"team_id"`
	MaterialID int64               `json:"material_id"`
	UserID     identity.UserID     `json:"user_id"`
	Status     MaterialUsageStatus `json:"status"`
	// DownloadStatus is the *user's* download lifecycle on this material, derived
	// from the newest user_download task ("" = never downloaded), as opposed to
	// the material's cloud-side video_status which lives on `Material`. It is not
	// a stored column; ListMyMaterials fills it per actor. omitempty keeps rows
	// without any download byte-identical to the pre-feature response.
	DownloadStatus string     `json:"download_status,omitempty"`
	RemovedAt      *time.Time `json:"removed_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	Material       *Material  `json:"material,omitempty"`
}
