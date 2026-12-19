package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var artworkSlots = make(chan struct{}, 4)

type ArtworkService struct {
	Output      func(identity.PublicUser, int64) (production.ComposeOutputDetail, error)
	Assets      *Service
	FileService func() (*files.Service, error)
}

func WiredArtwork() *ArtworkService {
	return &ArtworkService{Assets: Wired(), FileService: files.Wired, Output: production.GetComposeOutput}
}

type ArtworkReference struct {
	TemplateID             uint64 `json:"template_id,string"`
	PublishedRevision      uint32 `json:"published_revision"`
	Title                  string `json:"title"`
	BackgroundImageAssetID uint64 `json:"background_image_asset_id,string"`
	BackgroundOutputID     int64  `json:"background_output_id,string"`
	RenderInputHash        string `json:"render_input_hash"`
}

type ArtworkInput struct {
	BackgroundFileID        int64                  `json:"background_file_id,string"`
	PublicationDraftKey     string                 `json:"publication_draft_key,omitempty"`
	PublicationSlot         string                 `json:"publication_slot,omitempty"`
	PublicationCategoryID   int64                  `json:"publication_category_id,string,omitempty"`
	PreviewOnly             bool                   `json:"preview_only,omitempty"`
	ExpectedRenderInputHash string                 `json:"expected_render_input_hash,omitempty"`
	CategoryID              int64                  `json:"-"`
	Platform                string                 `json:"-"`
	SpecWidth               int                    `json:"-"`
	SpecHeight              int                    `json:"-"`
	BackgroundOutputID      int64                  `json:"background_output_id,string"`
	TemplateID              uint64                 `json:"template_id,string"`
	PublishedRevision       uint32                 `json:"expected_published_revision"`
	Title                   string                 `json:"title"`
	BackgroundImageAssetID  uint64                 `json:"background_image_asset_id,string"`
	RowKey                  string                 `json:"row_key"`
	InputRevision           string                 `json:"input_revision"`
	BackgroundCrop          *render.BackgroundCrop `json:"background_crop,omitempty"`
}
type ArtworkSnapshot struct {
	BackgroundOutputID     int64                  `json:"background_output_id,string"`
	TemplateID             uint64                 `json:"template_id,string"`
	PublishedRevision      uint32                 `json:"published_revision"`
	Document               render.Document        `json:"document"`
	Title                  string                 `json:"title"`
	BackgroundImageAssetID uint64                 `json:"background_image_asset_id,string"`
	BackgroundFileID       int64                  `json:"background_file_id,string"`
	RendererVersion        string                 `json:"renderer_version"`
	BackgroundCrop         *render.BackgroundCrop `json:"background_crop,omitempty"`
}
type ArtworkFile struct {
	filemodel.FileView
	ID      int64  `json:"id,string"`
	OwnerID int64  `json:"owner_id,string"`
	TeamID  *int64 `json:"team_id,string"`
}

type Artwork struct {
	PreviewImage    []byte          `json:"preview_image,omitempty"`
	File            ArtworkFile     `json:"file"`
	RenderInputHash string          `json:"render_input_hash"`
	Snapshot        ArtworkSnapshot `json:"snapshot"`
	Preview         bool            `json:"preview"`
	RowKey          string          `json:"row_key"`
	InputRevision   string          `json:"input_revision"`
}

func (s *ArtworkService) RenderDocument(ctx context.Context, a identity.PublicUser, d render.Document, title string, bgID uint64, preview bool, input ArtworkInput) (Artwork, []render.Issue, error) {
	result := Artwork{Preview: preview, RowKey: input.RowKey, InputRevision: input.InputRevision}
	select {
	case artworkSlots <- struct{}{}:
		defer func() { <-artworkSlots }()
	case <-ctx.Done():
		return result, nil, ctx.Err()
	}
	if !utf8.ValidString(title) || strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > 2000 {
		return result, nil, ErrInvalid
	}
	if input.BackgroundCrop != nil && (d.BackgroundMode != "business" || !input.BackgroundCrop.Valid()) {
		return result, nil, fmt.Errorf("%w: 底图裁切位置无效", ErrInvalid)
	}
	fileService, e := s.FileService()
	if e != nil {
		return result, nil, e
	}
	var background image.Image
	input.BackgroundImageAssetID = bgID
	backgroundFileID, bgID, outputID, e := s.backgroundFile(a, d, input)
	if e != nil {
		return result, nil, e
	}
	if backgroundFileID != 0 {
		// backgroundFile already authorized the image asset or production output.
		f, e := fileService.SavedReference(backgroundFileID)
		if e != nil {
			return result, nil, e
		}
		if f.DeletedAt != nil || f.SizeBytes <= 0 || f.SizeBytes > fileService.MaxBytes {
			return result, nil, ErrInvalid
		}
		reader, e := fileService.Objects.Open(ctx, f.ObjectLocation())
		if e != nil {
			return result, nil, e
		}
		data, readErr := io.ReadAll(io.LimitReader(reader, fileService.MaxBytes+1))
		reader.Close()
		if readErr != nil {
			return result, nil, readErr
		}
		if int64(len(data)) != f.SizeBytes {
			return result, nil, fmt.Errorf("底图文件不完整")
		}
		digest := sha256.Sum256(data)
		if hex.EncodeToString(digest[:]) != f.SHA256 {
			return result, nil, fmt.Errorf("底图校验失败，请重新上传")
		}
		info, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || info.Width <= 0 || info.Height <= 0 || int64(info.Width)*int64(info.Height) > 32000000 {
			return result, nil, fmt.Errorf("底图无法读取或尺寸过大")
		}
		background, _, e = image.Decode(bytes.NewReader(data))
		if e != nil {
			return result, nil, e
		}
	}
	result.Snapshot = ArtworkSnapshot{BackgroundOutputID: outputID, TemplateID: input.TemplateID, PublishedRevision: input.PublishedRevision, Document: d, Title: title, BackgroundImageAssetID: bgID, BackgroundFileID: backgroundFileID, RendererVersion: render.Version, BackgroundCrop: input.BackgroundCrop}
	// Resource paths are presentation data, not render input identity.
	result.Snapshot.Document.Image = ""
	result.RenderInputHash = templateHash(result.Snapshot)
	if inHash := input.ExpectedRenderInputHash; inHash != "" && inHash != result.RenderInputHash {
		return result, nil, ErrConflict
	}
	data, issues, e := render.RenderWithBackgroundCrop(ctx, d, title, background, input.BackgroundCrop)
	if e != nil {
		return result, issues, fmt.Errorf("%w: %s", ErrInvalid, e)
	}
	if input.PreviewOnly {
		if len(data) > files.PublicationCoverMaxBytes {
			return result, issues, fmt.Errorf("%w: 封面超过5MB，请换用较小规格的模板", ErrInvalid)
		}
		result.Preview, result.PreviewImage = true, data
		return result, issues, nil
	}
	provenance, _ := json.Marshal(result.Snapshot)
	metadata := filemodel.ImageMetadata{ReferenceFileIDs: artworkReferenceFileIDs(backgroundFileID), RenderInputHash: result.RenderInputHash, RenderVersion: render.Version, RenderInput: provenance, Preview: preview}
	if input.PublicationSlot != "" {
		stored, err := fileService.SavePublicationArtwork(ctx, a, input.PublicationDraftKey, input.PublicationSlot, data, metadata)
		result.File = ArtworkFile{FileView: stored, ID: stored.ID, OwnerID: stored.OwnerID, TeamID: stored.TeamID}
		return result, issues, err
	}
	prefix := "封面"
	if preview {
		prefix = "预览样例"
	}
	stored, e := fileService.UploadGeneratedImage(ctx, a, prefix+"-"+result.RenderInputHash[:16], bytes.NewReader(data), metadata)
	result.File = ArtworkFile{FileView: stored, ID: stored.ID, OwnerID: stored.OwnerID, TeamID: stored.TeamID}
	return result, issues, e
}
func (s *TemplateService) RenderCover(ctx context.Context, a identity.PublicUser, in ArtworkInput) (Artwork, []render.Issue, error) {
	v, e := s.GetCoverTemplate(a, in.TemplateID)
	if e != nil {
		return Artwork{}, nil, e
	}
	if !v.Enabled || v.PublishedRevision == 0 || v.PublishedRevision != in.PublishedRevision {
		return Artwork{}, nil, ErrConflict
	}
	if in.RowKey == "" || len(in.RowKey) > 100 || in.InputRevision == "" || len(in.InputRevision) > 100 {
		return Artwork{}, nil, ErrInvalid
	}
	if in.PublicationSlot != "" || in.PreviewOnly || in.PublicationDraftKey != "" || in.ExpectedRenderInputHash != "" {
		spec, ok := files.PublicationCoverSlot(in.PublicationSlot)
		if !ok || in.PublicationDraftKey == "" || in.PublicationCategoryID <= 0 || !in.PreviewOnly && len(in.ExpectedRenderInputHash) != 64 {
			return Artwork{}, nil, ErrInvalid
		}
		in.CategoryID, in.Platform, in.SpecWidth, in.SpecHeight = in.PublicationCategoryID, spec.Platform, spec.Width, spec.Height
	}
	if in.CategoryID > 0 {
		category := strconv.FormatInt(in.CategoryID, 10)
		if !canUseCategory(a, category) || len(v.CategoryIDs) > 0 && !slices.Contains(v.CategoryIDs, category) ||
			len(v.PlatformCodes) > 0 && !slices.Contains(v.PlatformCodes, in.Platform) {
			return Artwork{}, nil, ErrNotFound
		}
		if in.SpecWidth <= 0 || in.SpecHeight <= 0 || int64(v.CanvasWidth)*int64(in.SpecHeight) != int64(v.CanvasHeight)*int64(in.SpecWidth) {
			return Artwork{}, nil, fmt.Errorf("%w: 模板与所选封面规格不匹配", ErrInvalid)
		}
	}
	var d render.Document
	if json.Unmarshal(v.PublishedConfig, &d) != nil {
		return Artwork{}, nil, ErrInvalid
	}
	return s.Artwork.RenderDocument(ctx, a, d, in.Title, in.BackgroundImageAssetID, false, in)
}
func (s *TemplateService) ValidateCoverTemplate(ctx context.Context, a identity.PublicUser, id uint64, in ValidateTemplateInput) (Artwork, []render.Issue, error) {
	v, e := s.GetCoverTemplate(a, id)
	if e != nil {
		return Artwork{}, nil, e
	}
	if v.Revision != in.ExpectedRevision {
		return Artwork{}, nil, ErrConflict
	}
	var d render.Document
	if in.Document != nil {
		d = *in.Document
	} else {
		data := v.DraftConfig
		if len(data) == 0 {
			data = v.PublishedConfig
		}
		if json.Unmarshal(data, &d) != nil {
			return Artwork{}, nil, ErrInvalid
		}
	}
	if d.Width != v.CanvasWidth || d.Height != v.CanvasHeight {
		return Artwork{}, nil, ErrInvalid
	}
	return s.Artwork.RenderDocument(ctx, a, d, in.Title, in.BackgroundImageAssetID, true, ArtworkInput{TemplateID: id, PublishedRevision: v.PublishedRevision, RowKey: strconv.FormatUint(id, 10), InputRevision: strconv.FormatUint(in.ExpectedRevision, 10)})
}

type ValidateTemplateInput struct {
	ExpectedRevision       uint64           `json:"expected_revision,string"`
	Document               *render.Document `json:"document"`
	Title                  string           `json:"title"`
	BackgroundImageAssetID uint64           `json:"background_image_asset_id,string"`
}

func artworkReferenceFileIDs(id int64) []int64 {
	if id > 0 {
		return []int64{id}
	}
	return nil
}
