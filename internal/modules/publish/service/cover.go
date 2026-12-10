package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	image "github.com/wt-media/wt-media-cloud/internal/modules/image/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

func baiduCoverMinimum(width, height int) (int, int) {
	var slot string
	switch {
	case width == 16 && height == 9:
		slot = "baidu-landscape"
	case width == 3 && height == 4:
		slot = "baidu-portrait"
	default:
		return 0, 0
	}
	spec, _ := files.PublicationCoverSlot(slot)
	return spec.MinWidth, spec.MinHeight
}

func verifyCoverRender(file filemodel.File, content model.Content, outputID int64) (json.RawMessage, error) {
	var metadata filemodel.ImageMetadata
	if len(file.MetadataJSON) > 0 && json.Unmarshal(file.MetadataJSON, &metadata) != nil {
		return nil, ErrInvalid
	}
	if content.CoverRender == nil {
		if metadata.RenderVersion != "" && metadata.RenderVersion != "output-thumbnail.v1" {
			return nil, ErrInvalid
		}
		return nil, nil
	}
	ref := content.CoverRender
	if ref.BackgroundOutputID != 0 && ref.BackgroundOutputID != outputID {
		return nil, ErrInvalid
	}
	snapshot, err := image.VerifyArtwork(file, image.ArtworkReference{TemplateID: ref.TemplateID, PublishedRevision: ref.PublishedRevision, Title: ref.Title, BackgroundImageAssetID: ref.BackgroundImageAssetID, BackgroundOutputID: ref.BackgroundOutputID, RenderInputHash: ref.RenderInputHash})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	raw, err := json.Marshal(snapshot)
	return raw, err
}

func readCoverFile(ctx context.Context, a identity.PublicUser, id, categoryID int64) (filemodel.File, error) {
	registered, err := image.Wired().AuthorizeImageAssetFile(a, id, "cover", categoryID)
	if err != nil {
		return filemodel.File{}, err
	}
	fs, err := files.Wired()
	if err != nil {
		return filemodel.File{}, err
	}
	if registered {
		return fs.ReadSavedReference(ctx, id)
	}
	f, err := fs.Read(a, id)
	if err != nil {
		return filemodel.File{}, err
	}
	return fs.ResolveToken(ctx, f.ResourceToken)
}

// Dimensions come from decoding on upload/render, never from client claims.
func readCoverSpec(file filemodel.File, width, height int) (filemodel.ImageMetadata, error) {
	var metadata filemodel.ImageMetadata
	if file.Type != "image" || file.SizeBytes <= 0 || file.SizeBytes > files.PublicationCoverMaxBytes || json.Unmarshal(file.MetadataJSON, &metadata) != nil || metadata.Width <= 0 || metadata.Height <= 0 || int64(metadata.Width)*int64(height) != int64(metadata.Height)*int64(width) {
		return metadata, fmt.Errorf("%w: 封面必须为%d:%d且不超过5MB", ErrInvalid, width, height)
	}
	return metadata, nil
}

func (s *Service) preparePortraitCover(ctx context.Context, a identity.PublicUser, content model.Content, categoryID, outputID int64, saved bool) (filemodel.File, json.RawMessage, error) {
	return s.prepareSecondaryCover(ctx, a, platform.Baidu, content, categoryID, outputID, saved)
}

func primaryCoverSpec(p string) (files.CoverSlot, bool) {
	slots, ok := files.PlatformCoverSlots(p)
	if !ok {
		return files.CoverSlot{}, false
	}
	return files.PublicationCoverSlot(slots[0])
}

func secondaryCoverSpec(p string) (files.CoverSlot, bool) {
	slots, ok := files.PlatformCoverSlots(p)
	if !ok {
		return files.CoverSlot{}, false
	}
	return files.PublicationCoverSlot(slots[1])
}

func secondaryCover(p string, c model.Content) (int64, *model.CoverRender, int, int, string, bool) {
	spec, ok := secondaryCoverSpec(p)
	if !ok {
		return 0, nil, 0, 0, "", false
	}
	switch p {
	case platform.Baidu:
		return c.PortraitCoverFileID, c.PortraitCoverRender, spec.Width, spec.Height, "portrait_cover", true
	case platform.Bilibili:
		return c.SpaceCoverFileID, c.SpaceCoverRender, spec.Width, spec.Height, "space_cover", true
	default:
		return 0, nil, 0, 0, "", false
	}
}

func verifyPrimaryCover(p string, f filemodel.File) error {
	spec, ok := primaryCoverSpec(p)
	if !ok {
		return ErrInvalid
	}
	return verifyPlatformCoverSpec(p, f, spec.Width, spec.Height)
}

func verifyPlatformCoverSpec(p string, f filemodel.File, width, height int) error {
	return verifyCoverSpecForExecution(p, f, width, height, true)
}

func verifyCoverSpecForExecution(p string, f filemodel.File, width, height int, checkBaiduMinimum bool) error {
	metadata, err := readCoverSpec(f, width, height)
	if err != nil {
		return err
	}
	switch p {
	case platform.Bilibili:
		if metadata.Format != "png" && metadata.Format != "jpeg" {
			return fmt.Errorf("%w: B站封面仅支持PNG或JPEG", ErrInvalid)
		}
	case platform.Baidu:
		if checkBaiduMinimum {
			minWidth, minHeight := baiduCoverMinimum(width, height)
			if metadata.Width < minWidth || metadata.Height < minHeight {
				return errors.Join(ErrInvalid, &files.CoverDimensionsError{MinWidth: minWidth, MinHeight: minHeight})
			}
		}
	default:
		return ErrInvalid
	}
	return nil
}

func (s *Service) prepareSecondaryCover(ctx context.Context, a identity.PublicUser, p string, content model.Content, categoryID, outputID int64, saved bool) (filemodel.File, json.RawMessage, error) {
	id, ref, width, height, _, ok := secondaryCover(p, content)
	if !ok {
		return filemodel.File{}, nil, ErrInvalid
	}
	var file filemodel.File
	var err error
	if saved && s.SavedFile != nil {
		file, err = s.SavedFile(ctx, id)
	} else {
		file, err = s.File(ctx, a, id, categoryID)
	}
	if err != nil {
		return file, nil, err
	}
	if len(file.SHA256) != 64 || previewCover(file) {
		return file, nil, ErrInvalid
	}
	if err = verifyPlatformCoverSpec(p, file, width, height); err != nil {
		return file, nil, err
	}
	snapshot, err := verifyCoverRender(file, model.Content{CoverRender: ref}, outputID)
	return file, snapshot, err
}

func setSecondaryCoverSnapshot(snapshot map[string]any, p string, file filemodel.File, render json.RawMessage) {
	_, _, _, _, key, ok := secondaryCover(p, model.Content{})
	if !ok {
		return
	}
	snapshot[key+"_render"] = render
	snapshot[key+"_sha256"] = file.SHA256
	snapshot[key+"_name"] = file.Name
	snapshot[key+"_resource_path"] = files.AccessPath(file)
}
