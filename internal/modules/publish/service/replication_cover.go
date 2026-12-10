package service

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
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
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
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
	reader, err := fileService.Objects.Open(ctx, f.ObjectLocation())
	if err != nil {
		return err
	}
	raw, readErr := io.ReadAll(io.LimitReader(reader, fileService.MaxBytes+1))
	reader.Close()
	if readErr != nil {
		return readErr
	}
	if int64(len(raw)) > fileService.MaxBytes {
		return files.ErrTooLarge
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("%w: 成片封面无法解码", ErrInvalid)
	}
	slots, ok := files.PlatformCoverSlots(in.Platform)
	if !ok {
		return ErrInvalid
	}
	draftKey, err := uuid.NewRandom()
	if err != nil {
		return err
	}
	for i, slot := range slots {
		spec, _ := files.PublicationCoverSlot(slot)
		encoded, err := encodeCenterCroppedCoverJPEG(src, spec)
		if err != nil {
			return err
		}
		saved, err := fileService.SavePublicationCrop(ctx, a, draftKey.String(), slot, bytes.NewReader(encoded))
		if err != nil {
			return err
		}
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

func encodeCenterCroppedCoverJPEG(src image.Image, spec files.CoverSlot) ([]byte, error) {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || spec.Width <= 0 || spec.Height <= 0 {
		return nil, ErrInvalid
	}
	cropW, cropH := sw, sh
	if int64(sw)*int64(spec.Height) > int64(sh)*int64(spec.Width) {
		cropW = sh * spec.Width / spec.Height
	} else if int64(sw)*int64(spec.Height) < int64(sh)*int64(spec.Width) {
		cropH = sw * spec.Height / spec.Width
	}
	cropW = max(1, cropW)
	cropH = max(1, cropH)
	x0 := b.Min.X + (sw-cropW)/2
	y0 := b.Min.Y + (sh-cropH)/2
	srcRect := image.Rect(x0, y0, x0+cropW, y0+cropH)

	minUnits := 1
	if spec.MinWidth > 0 {
		minUnits = max(minUnits, (spec.MinWidth+spec.Width-1)/spec.Width)
	}
	if spec.MinHeight > 0 {
		minUnits = max(minUnits, (spec.MinHeight+spec.Height-1)/spec.Height)
	}
	maxUnits := min(files.PublicationCoverMaxEdge/spec.Width, files.PublicationCoverMaxEdge/spec.Height)
	units := cropW / spec.Width
	if units < minUnits {
		units = minUnits
	}
	if units > maxUnits {
		units = maxUnits
	}
	dstW, dstH := units*spec.Width, units*spec.Height
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, srcRect, xdraw.Over, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 90}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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
