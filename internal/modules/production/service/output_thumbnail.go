package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"

	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/compose"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
)

type coverWriter func(context.Context, model.ComposeTask, model.Material, int64, string, compose.Output) ([]model.CoverCandidate, error)

func OutputThumbnailWriter(binary string) coverWriter {
	return func(ctx context.Context, task model.ComposeTask, source model.Material, outputID int64, videoSHA256 string, output compose.Output) ([]model.CoverCandidate, error) {
		owner := task.CreatedBy
		if task.OperatorID != nil {
			owner = *task.OperatorID
		}
		actor, found, err := identity.ResolveUser(identity.UserID(owner))
		if err != nil {
			return nil, err
		}
		if !found || actor.Status != identity.UserStatusEnabled {
			return nil, ErrComposeOutputForbidden
		}
		svc, err := files.Wired()
		if err != nil {
			return nil, err
		}
		frames, err := compose.ExtractFrames(ctx, binary, output)
		if err != nil {
			return nil, err
		}
		candidates := make([]model.CoverCandidate, 0, 4)
		save := func(data []byte, origin filemodel.FileOrigin, at int64) error {
			provenance, _ := json.Marshal(map[string]any{"composite_output_id": strconv.FormatInt(outputID, 10), "video_sha256": videoSHA256, "frame_ms": at, "origin": origin.OriginType})
			digest := sha256.Sum256(provenance)
			image, err := svc.UploadGeneratedImage(ctx, actor, fmt.Sprintf("成片%d封面%d", outputID, len(candidates)+1), bytes.NewReader(data), filemodel.ImageMetadata{FileOrigin: origin, RenderInputHash: hex.EncodeToString(digest[:]), RenderVersion: "output-thumbnail.v1", RenderInput: provenance})
			if err != nil {
				return err
			}
			candidates = append(candidates, model.CoverCandidate{FileID: image.ID, Origin: origin.OriginType, FrameMS: at})
			return nil
		}
		if source.OriginalCoverURL != "" {
			if data, err := compose.DownloadMaterialCover(ctx, source.OriginalCoverURL); err == nil {
				_ = save(data, filemodel.FileOrigin{OriginType: "output_material_cover", OriginNote: fmt.Sprintf("素材 #%d", source.ID)}, 0)
			}
		}
		for _, frame := range frames {
			if err := save(frame.PNG, filemodel.FileOrigin{OriginType: "output_auto_frame"}, frame.MS); err != nil {
				return candidates, err
			}
		}
		return candidates, nil
	}
}
func (s *ComposeOutputService) decorateThumbnail(ctx context.Context, o *model.CompositeOutput) error {
	o.Thumbnail = nil
	if err := o.ReadCovers(); err != nil {
		return ErrComposeOutputVerificationFailed
	}
	for index := range o.CoverCandidates {
		candidate := &o.CoverCandidates[index]
		id := candidate.FileID
		if s.thumbnailFile == nil {
			return ErrComposeOutputVerificationFailed
		}
		f, err := s.thumbnailFile(ctx, id)
		if err != nil {
			return fmt.Errorf("%w: thumbnail unavailable", ErrComposeOutputVerificationFailed)
		}
		var meta filemodel.ImageMetadata
		var origin struct {
			OutputID    string `json:"composite_output_id"`
			VideoSHA256 string `json:"video_sha256"`
			FrameMS     int64  `json:"frame_ms"`
		}
		if f.ID != id || f.Type != "image" || f.DeletedAt != nil || json.Unmarshal(f.MetadataJSON, &meta) != nil || meta.RenderVersion != "output-thumbnail.v1" || meta.Preview || meta.Width <= 0 || meta.Height <= 0 || meta.Format != "png" || json.Unmarshal(meta.RenderInput, &origin) != nil || origin.OutputID != strconv.FormatInt(o.ID, 10) || origin.VideoSHA256 != o.SHA256 || origin.FrameMS != candidate.FrameMS || meta.OriginType != candidate.Origin {
			return ErrComposeOutputVerificationFailed
		}
		candidate.ResourcePath = files.AccessPath(f)
		candidate.Width, candidate.Height = meta.Width, meta.Height
		if index == 0 {
			o.Thumbnail = &model.ComposeOutputThumbnail{FileID: id, ResourcePath: candidate.ResourcePath, ThumbnailURL: files.ThumbnailURL(f), Width: meta.Width, Height: meta.Height}
		}
	}
	return nil
}
func RemoveOutputThumbnail(ctx context.Context, task model.ComposeTask, id int64) error {
	owner := task.CreatedBy
	if task.OperatorID != nil {
		owner = *task.OperatorID
	}
	actor, found, err := identity.ResolveUser(identity.UserID(owner))
	if err != nil {
		return err
	}
	if !found {
		return ErrComposeOutputForbidden
	}
	svc, err := files.Wired()
	if err != nil {
		return err
	}
	file, err := svc.Read(actor, id)
	if err != nil {
		return err
	}
	var meta filemodel.ImageMetadata
	if json.Unmarshal(file.MetadataJSON, &meta) != nil || meta.RenderVersion != "output-thumbnail.v1" {
		return ErrComposeOutputInvalid
	}
	return svc.Delete(ctx, actor, id)
}
