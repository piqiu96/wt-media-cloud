package service

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	_ "image/gif"
	"image/jpeg"
	"io"
	"math"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
	"golang.org/x/image/draw"
	"golang.org/x/sync/errgroup"
)

type PublicationCrop struct {
	Source model.File
	Slot   string
	render.BackgroundCrop
}

func (request PublicationCrop) Validate() (bool, error) {
	spec, ok := PublicationCoverSlot(request.Slot)
	source := request.Source
	var info model.ImageMetadata
	if !ok || !request.Valid() || source.ID <= 0 || source.Type != "image" || source.SizeBytes <= 0 || json.Unmarshal(source.MetadataJSON, &info) != nil || info.Preview || (info.RenderVersion != "" && info.RenderVersion != "output-thumbnail.v1") {
		return false, ErrInvalid
	}
	units := min(info.Width/spec.Width, info.Height/spec.Height)
	if units < 1 {
		return false, ErrInvalid
	}
	if units*spec.Width < spec.MinWidth || units*spec.Height < spec.MinHeight {
		return false, &CoverDimensionsError{spec.MinWidth, spec.MinHeight}
	}
	return info.Width == units*spec.Width && info.Height == units*spec.Height && source.SizeBytes <= PublicationCoverMaxBytes && (spec.Platform != platform.Bilibili || info.Format == "jpeg" || info.Format == "png"), nil
}

func (svc *Service) MaterializePublicationCrop(ctx context.Context, actor identity.PublicUser, source model.File, slot string, crop render.BackgroundCrop) (model.File, error) {
	results, err := svc.MaterializePublicationCrops(ctx, actor, []PublicationCrop{{source, slot, crop}})
	if err != nil {
		return model.File{}, err
	}
	return results[0], nil
}

func (svc *Service) MaterializePublicationCrops(ctx context.Context, actor identity.PublicUser, requests []PublicationCrop) ([]model.File, error) {
	if _, err := scope(actor); err != nil {
		return nil, err
	}
	results := make([]model.File, len(requests))
	groups := make(map[int64][]int)
	for index, request := range requests {
		direct, err := request.Validate()
		if err != nil {
			return nil, err
		}
		if direct {
			results[index] = request.Source
			continue
		}
		groups[request.Source.ID] = append(groups[request.Source.ID], index)
	}
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(4)
	for _, indices := range groups {
		group.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			source := requests[indices[0]].Source
			reader, err := svc.Objects.Open(ctx, source.ObjectLocation())
			if err != nil {
				return err
			}
			decoded, _, err := image.Decode(io.LimitReader(reader, svc.MaxBytes))
			reader.Close()
			if err != nil {
				return ErrInvalid
			}
			var info model.ImageMetadata
			if json.Unmarshal(source.MetadataJSON, &info) != nil || decoded.Bounds().Dx() != info.Width || decoded.Bounds().Dy() != info.Height {
				return ErrInvalid
			}
			for _, index := range indices {
				if err := ctx.Err(); err != nil {
					return err
				}
				request := requests[index]
				spec, _ := PublicationCoverSlot(request.Slot)
				data, err := encodePublicationCrop(decoded, spec, request.BackgroundCrop)
				if err != nil {
					return err
				}
				results[index], err = svc.storeCrop(ctx, actor, spec, data)
				if err != nil {
					return err
				}
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	return results, nil
}

func encodePublicationCrop(src image.Image, spec CoverSlot, crop render.BackgroundCrop) ([]byte, error) {
	bounds := src.Bounds()
	units := min(bounds.Dx()/spec.Width, bounds.Dy()/spec.Height)
	width, height := units*spec.Width, units*spec.Height
	offset := image.Pt(int(math.Round(float64(bounds.Dx()-width)*crop.X)), int(math.Round(float64(bounds.Dy()-height)*crop.Y)))
	region := image.Rect(0, 0, width, height).Add(bounds.Min).Add(offset)
	units = min(units, PublicationCoverMaxEdge/max(spec.Width, spec.Height))
	dst := image.NewRGBA(image.Rect(0, 0, units*spec.Width, units*spec.Height))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	if region.Size() == dst.Bounds().Size() {
		draw.Draw(dst, dst.Bounds(), src, region.Min, draw.Over)
	} else {
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, region, draw.Over, nil)
	}
	var buf bytes.Buffer
	for _, quality := range []int{92, 88, 82, 75} {
		buf.Reset()
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
			return nil, err
		}
		if buf.Len() <= PublicationCoverMaxBytes {
			return buf.Bytes(), nil
		}
	}
	return nil, ErrTooLarge
}
