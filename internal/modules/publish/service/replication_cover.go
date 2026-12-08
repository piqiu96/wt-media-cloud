package service

import (
	"context"
	"slices"

	"github.com/google/uuid"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	images "github.com/wt-media/wt-media-cloud/internal/modules/image/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	work "github.com/wt-media/wt-media-cloud/internal/modules/work/service"
)

func renderReplicationCovers(ctx context.Context, a identity.PublicUser, in ReplicationBatchInput, row *model.BatchCandidate) error {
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
		if cover.Document.BackgroundMode == "business" {
			input.BackgroundOutputID = row.CompositeOutputID
		}
		minimumUnits := 0
		if in.Platform == "baidu" {
			minWidth, _ := baiduCoverMinimum(spec.Width, spec.Height)
			minimumUnits = minWidth / spec.Width
		}
		fitted := fitReplicationCover(cover.Document, spec.Width, spec.Height, minimumUnits)
		artwork, _, err := artworkService.RenderDocument(ctx, a, fitted, row.CoverTitle, 0, false, input)
		if err != nil {
			return err
		}
		ref := &model.CoverRender{TemplateID: artwork.Snapshot.TemplateID, PublishedRevision: artwork.Snapshot.PublishedRevision,
			Title: artwork.Snapshot.Title, BackgroundImageAssetID: artwork.Snapshot.BackgroundImageAssetID,
			BackgroundOutputID: artwork.Snapshot.BackgroundOutputID, RenderInputHash: artwork.RenderInputHash}
		switch {
		case i == 0:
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
