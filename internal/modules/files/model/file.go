package model

import (
	"encoding/json"
	"github.com/wt-media/wt-media-cloud/internal/infra/media"
	"net/url"
	"strings"
	"time"
)

type FileOrigin struct {
	OriginType string `json:"origin_type,omitempty"`
	OriginNote string `json:"origin_note,omitempty"`
}

type VideoMetadata struct {
	FileOrigin
	Duration float64 `json:"duration"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Format   string  `json:"format"`
}
type ImageMetadata struct {
	FileOrigin
	ReferenceFileIDs []int64         `json:"-"` // Trusted in-process reference locks, never accepted from upload metadata.
	Width            int             `json:"width"`
	Height           int             `json:"height"`
	Format           string          `json:"format"`
	Source           string          `json:"source"`
	RenderInputHash  string          `json:"render_input_hash,omitempty"`
	RenderVersion    string          `json:"render_version,omitempty"`
	RenderInput      json.RawMessage `json:"render_input,omitempty"`
	Preview          bool            `json:"preview,omitempty"`
}

type File struct {
	VideoAsset       bool    `gorm:"-"`
	ReferenceFileIDs []int64 `gorm:"-"`
	// Ready writes metadata atomically with successful upload finalization.
	MetadataJSON           json.RawMessage `gorm:"type:json;->"`
	ID                     int64
	OwnerID                int64
	TeamID                 *int64
	Name                   string
	Extension              string
	Type                   string
	ContentType            string
	BucketKey              string
	ObjectKey              string
	ThumbnailKey           *string
	PublicationCoverSlot   *string
	OriginalRemovalPending bool
	ReclaimedObjectKey     *string
	SizeBytes              int64
	SHA256                 string
	ResourceToken          string
	UploadedAt             *time.Time
	CreatedAt              time.Time
	UpdatedAt              time.Time
	OwnerName              string `gorm:"->"`
	TeamName               string `gorm:"->"`
	DeletedAt              *time.Time
}

// ObjectLocation preserves legacy references until the location backfill runs.
func (f File) ObjectLocation() string {
	if f.BucketKey == "" || f.ObjectKey == "" {
		return ""
	}
	return (&url.URL{Scheme: "s3", Host: f.BucketKey, Path: "/" + f.ObjectKey}).String()
}

// IsGenerated reports whether the file was system-generated (cover crop,
// rendered artwork, or output thumbnail) rather than directly uploaded by a user.
func (f File) IsGenerated() bool {
	if f.ReclaimedObjectKey != nil {
		return strings.HasPrefix(*f.ReclaimedObjectKey, GeneratedPrefix)
	}
	return f.BucketKey != "" && strings.HasPrefix(f.ObjectKey, GeneratedPrefix)
}

func (File) TableName() string { return "operations_files" }

type Scope struct {
	All             bool
	OwnerID, TeamID int64
}

func (file File) VideoAspect() media.Aspect {
	if file.Type != "video" {
		return ""
	}
	var metadata VideoMetadata
	if json.Unmarshal(file.MetadataJSON, &metadata) != nil {
		return ""
	}
	return media.ClassifyAspect(metadata.Width, metadata.Height)
}

type FileView struct {
	Aspect            media.Aspect    `json:"aspect,omitempty"`
	Metadata          json.RawMessage `json:"metadata,omitempty"`
	ID                int64           `json:"id"`
	Name              string          `json:"name"`
	Filename          string          `json:"filename"`
	Type              string          `json:"type"`
	ContentType       string          `json:"content_type"`
	SizeBytes         int64           `json:"size_bytes"`
	SHA256            string          `json:"sha256"`
	OwnerID           int64           `json:"owner_id"`
	OwnerName         string          `json:"owner_name"`
	TeamID            *int64          `json:"team_id"`
	TeamName          string          `json:"team_name"`
	CreatedAt         time.Time       `json:"created_at"`
	PublicURL         string          `json:"public_url"`
	ThumbnailURL      string          `json:"thumbnail_url,omitempty"`
	ResourcePath      string          `json:"resource_path"`
	DeletedAt         *time.Time      `json:"deleted_at"`
	OriginalReclaimed bool            `json:"original_reclaimed,omitempty"`
}
