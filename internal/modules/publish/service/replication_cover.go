package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/google/uuid"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	images "github.com/wt-media/wt-media-cloud/internal/modules/image/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func renderReplicationCovers(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, row *model.BatchCandidate) error {
	templates := images.WiredTemplate()
	template, err := templates.GetCoverTemplate(a, in.CoverTemplateID)
	if err != nil {
		return err
	}
	if !template.Enabled || template.PublishedRevision == 0 {
		return images.ErrConflict
	}
	if len(template.CategoryIDs) > 0 && !slices.Contains(template.CategoryIDs, strconv.FormatInt(in.CategoryID, 10)) ||
		len(template.PlatformCodes) > 0 && !slices.Contains(template.PlatformCodes, in.Platform) {
		return images.ErrNotFound
	}
	var doc render.Document
	if err := json.Unmarshal(template.PublishedConfig, &doc); err != nil || doc.Width != template.CanvasWidth || doc.Height != template.CanvasHeight {
		return images.ErrInvalid
	}
	if err := render.ValidateDraft(doc); err != nil {
		return err
	}
	primary, secondary := "baidu-landscape", "baidu-portrait"
	if in.Platform == "bilibili" {
		primary, secondary = "bilibili-feed", "bilibili-space"
	}
	primarySpec, _ := files.PublicationCoverSlot(primary)
	secondarySpec, _ := files.PublicationCoverSlot(secondary)
	if doc.Width*primarySpec.Height != doc.Height*primarySpec.Width && doc.Width*secondarySpec.Height != doc.Height*secondarySpec.Width {
		return fmt.Errorf("%w: 模板与所选平台封面规格不匹配", ErrInvalid)
	}
	// 独立草稿键防止并发生成覆盖另一请求已引用的封面文件。
	draftKey, err := uuid.NewRandom()
	if err != nil {
		return err
	}
	for _, slot := range []string{primary, secondary} {
		spec, _ := files.PublicationCoverSlot(slot)
		input := images.ArtworkInput{PublicationDraftKey: draftKey.String(), PublicationSlot: slot, CategoryID: in.CategoryID,
			Platform: in.Platform, TemplateID: template.ID, PublishedRevision: template.PublishedRevision,
			Title: row.CoverTitle, RowKey: row.RowKey, InputRevision: row.InputRevision}
		if doc.BackgroundMode == "business" {
			input.BackgroundOutputID = row.CompositeOutputID
		}
		minimumUnits := 0
		if in.Platform == "baidu" {
			minWidth, _ := baiduCoverMinimum(spec.Width, spec.Height)
			minimumUnits = minWidth / spec.Width
		}
		fitted := fitReplicationCover(doc, spec.Width, spec.Height, minimumUnits)
		artwork, _, err := templates.Artwork.RenderDocument(ctx, a, fitted, row.CoverTitle, 0, false, input)
		if err != nil {
			return err
		}
		ref := &model.CoverRender{TemplateID: artwork.Snapshot.TemplateID, PublishedRevision: artwork.Snapshot.PublishedRevision,
			Title: artwork.Snapshot.Title, BackgroundImageAssetID: artwork.Snapshot.BackgroundImageAssetID,
			BackgroundOutputID: artwork.Snapshot.BackgroundOutputID, RenderInputHash: artwork.RenderInputHash}
		switch {
		case slot == primary:
			row.Content.CoverFileID, row.Content.CoverRender = artwork.File.ID, ref
		case in.Platform == "bilibili":
			row.Content.SpaceCoverFileID, row.Content.SpaceCoverRender = artwork.File.ID, ref
		default:
			row.Content.PortraitCoverFileID, row.Content.PortraitCoverRender = artwork.File.ID, ref
		}
	}
	return nil
}

func fitReplicationCover(doc render.Document, widthRatio, heightRatio, minimumUnits int) render.Document {
	if doc.Width*heightRatio == doc.Height*widthRatio && doc.Width >= minimumUnits*widthRatio {
		return doc
	}
	units := max(minimumUnits, (doc.Width+widthRatio-1)/widthRatio, (doc.Height+heightRatio-1)/heightRatio)
	// 让选中模板的全部图层保持在安全区内，并沿用渲染器的画布尺寸上限。
	units = min(units, 4096/max(widthRatio, heightRatio))
	width, height := units*widthRatio, units*heightRatio
	scale := min(1, float64(width)/float64(doc.Width), float64(height)/float64(doc.Height))
	xOffset := (float64(width) - float64(doc.Width)*scale) / 2
	yOffset := (float64(height) - float64(doc.Height)*scale) / 2
	doc.Width, doc.Height = width, height
	doc.Safe *= scale
	doc.Layers = slices.Clone(doc.Layers)
	for i := range doc.Layers {
		layer := &doc.Layers[i]
		layer.X = layer.X*scale + xOffset
		layer.Y = layer.Y*scale + yOffset
		layer.W *= scale
		layer.H *= scale
		layer.FontSize = max(8, layer.FontSize*scale)
		layer.MinFont = max(8, layer.MinFont*scale)
		layer.Stroke *= scale
		layer.Spacing *= scale
	}
	return doc
}
