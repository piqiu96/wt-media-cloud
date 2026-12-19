package model

import (
	"encoding/json"
	"fmt"
	"github.com/wt-media/wt-media-cloud/internal/infra/media"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const OutputPublishArchived = "archived"

type ComposeOutputVideo struct {
	Status    string     `json:"status" gorm:"default:unknown"`
	Reason    string     `json:"reason" gorm:"-"`
	CheckedAt *time.Time `json:"checked_at"`
}
type ComposeOutputActions struct {
	Download       bool   `json:"download"`
	Remake         bool   `json:"remake"`
	DownloadReason string `json:"download_reason"`
	RemakeReason   string `json:"remake_reason"`
}

func ComposeOutputName(title, setting string) string {
	shorten := func(s string, n int) string {
		r := []rune(strings.TrimSpace(s))
		if len(r) > n {
			return string(r[:n]) + "…"
		}
		return string(r)
	}
	title = strings.TrimSpace(title)
	setting = strings.TrimSpace(setting)
	if setting == "" {
		return shorten(title, 120)
	}
	if title == "" {
		return ""
	}
	return shorten(title, 120) + "（" + shorten(setting, 120) + "）"
}
func ComposeOutputFileName(name string, id int64, extension string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	clean = strings.Trim(clean, " .-")
	if clean == "" {
		clean = "成片"
	}
	// Reserve bytes for the unique suffix; filesystem limits apply to UTF-8 bytes.
	if extension != ".mp4" {
		extension = ".mp4"
	}
	suffix := fmt.Sprintf("-%d%s", id, extension)
	budget := 255 - len(suffix)
	for len(clean) > budget {
		_, n := utf8.DecodeLastRuneInString(clean)
		clean = clean[:len(clean)-n]
	}

	return fmt.Sprintf("%s-%d%s", clean, id, extension)
}

// SafeComposeSnapshot applies the same read projection as task APIs, without
// altering the execution snapshot retained in the database.
func SafeComposeSnapshot(raw json.RawMessage) json.RawMessage { return safeComposeSnapshot(raw) }

func (output *CompositeOutput) ReadCovers() error {
	var facts struct {
		Aspect          media.Aspect     `json:"aspect"`
		ThumbnailFileID string           `json:"thumbnail_file_id"`
		Candidates      []CoverCandidate `json:"cover_candidates"`
	}
	if len(output.Media) > 0 {
		if err := json.Unmarshal(output.Media, &facts); err != nil {
			return err
		}
	}
	if len(facts.Candidates) == 0 && facts.ThumbnailFileID != "" || len(facts.Candidates) > 0 && facts.ThumbnailFileID != strconv.FormatInt(facts.Candidates[0].FileID, 10) {
		return fmt.Errorf("invalid output thumbnail reference")
	}
	output.Aspect = facts.Aspect
	output.CoverCandidates = facts.Candidates
	return nil
}

type ComposeOutputThumbnail struct {
	FileID       int64  `json:"file_id,string"`
	ResourcePath string `json:"resource_path"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}
