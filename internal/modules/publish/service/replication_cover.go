package service

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	images "github.com/wt-media/wt-media-cloud/internal/modules/image/service"
	production "github.com/wt-media/wt-media-cloud/internal/modules/production/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

func renderReplicationCovers(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, row *model.BatchCandidate) error {
	if in.effectiveCoverMode() == "direct" {
		return renderReplicationDirectCovers(ctx, a, in, row)
	}
	cover, err := work.ReadReplicationCoverTemplate(a, in.CoverTemplateID, in.CategoryID, in.Platform)
	if err != nil {
		return err
	}
	// 独立草稿键防止并发生成覆盖另一请求已引用的封面文件。
	draftKey, err := uuid.NewRandom()
	if err != nil {
		return err
	}
	artworkService := images.WiredArtwork()
	for i, slot := range cover.Slots {
		spec, _ := files.PublicationCoverSlot(slot)
		input := images.ArtworkInput{PublicationDraftKey: draftKey.String(), PublicationSlot: slot, CategoryID: in.CategoryID,
			Platform: in.Platform, TemplateID: cover.ID, PublishedRevision: cover.PublishedRevision,
			Title: row.CoverTitle, RowKey: row.RowKey, InputRevision: row.InputRevision}
		var bgAssetID uint64
		if cover.Document.BackgroundMode == "business" {
			if in.BackgroundImageAssetID > 0 {
				bgAssetID = in.BackgroundImageAssetID
			} else {
				input.BackgroundOutputID = row.CompositeOutputID
			}
		}
		minimumUnits := 0
		if in.Platform == platform.Baidu {
			minWidth, _ := baiduCoverMinimum(spec.Width, spec.Height)
			minimumUnits = minWidth / spec.Width
		}
		fitted := fitReplicationCover(cover.Document, spec.Width, spec.Height, minimumUnits)
		artwork, _, err := artworkService.RenderDocument(ctx, a, fitted, row.CoverTitle, bgAssetID, false, input)
		if err != nil {
			return err
		}
		ref := &model.CoverRender{TemplateID: artwork.Snapshot.TemplateID, PublishedRevision: artwork.Snapshot.PublishedRevision,
			Title: artwork.Snapshot.Title, BackgroundImageAssetID: artwork.Snapshot.BackgroundImageAssetID,
			BackgroundOutputID: artwork.Snapshot.BackgroundOutputID, RenderInputHash: artwork.RenderInputHash}
		if err := assignReplicationCover(in.Platform, i, artwork.File.ID, ref, &row.Content); err != nil {
			return err
		}
	}
	return nil
}

func renderReplicationDirectCovers(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, row *model.BatchCandidate) error {
	output, err := production.GetComposeOutput(a, row.CompositeOutputID)
	if err != nil {
		return err
	}
	if output.Output.Thumbnail == nil || output.Output.Thumbnail.FileID <= 0 {
		return fmt.Errorf("%w: 成片没有可用自带封面", ErrInvalid)
	}
	fileService, err := files.Wired()
	if err != nil {
		return err
	}
	f, err := fileService.ReadSavedReference(ctx, output.Output.Thumbnail.FileID)
	if err != nil {
		return err
	}
	slots, ok := files.PlatformCoverSlots(in.Platform)
	if !ok {
		return ErrInvalid
	}
	center := render.BackgroundCrop{X: .5, Y: .5}
	results, err := fileService.MaterializePublicationCrops(ctx, a, []files.PublicationCrop{{Source: f, Slot: slots[0], BackgroundCrop: center}, {Source: f, Slot: slots[1], BackgroundCrop: center}})
	if err != nil {
		return err
	}
	for i, saved := range results {
		if err := assignReplicationCover(in.Platform, i, saved.ID, nil, &row.Content); err != nil {
			return err
		}
	}
	return nil
}

func assignReplicationCover(p string, slotIndex int, fileID int64, ref *model.CoverRender, content *model.Content) error {
	if slotIndex == 0 {
		content.CoverFileID, content.CoverRender = fileID, ref
		return nil
	}
	switch p {
	case platform.Bilibili:
		content.SpaceCoverFileID, content.SpaceCoverRender = fileID, ref
	case platform.Baidu:
		content.PortraitCoverFileID, content.PortraitCoverRender = fileID, ref
	default:
		return ErrInvalid
	}
	return nil
}

func fitReplicationCover(doc render.Document, widthRatio, heightRatio, minimumUnits int) render.Document {
	if doc.Width*heightRatio == doc.Height*widthRatio && doc.Width >= minimumUnits*widthRatio {
		return doc
	}
	units := max(minimumUnits, (doc.Width+widthRatio-1)/widthRatio, (doc.Height+heightRatio-1)/heightRatio)
	// 让选中模板的全部图层保持在安全区内，并沿用渲染器的画布尺寸上限。
	units = min(units, render.MaxCanvasDimension/max(widthRatio, heightRatio))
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
