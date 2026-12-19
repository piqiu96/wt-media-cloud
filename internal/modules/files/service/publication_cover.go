package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"regexp"
	"time"

	"github.com/cloudwego/hertz/pkg/common/hlog"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

const (
	PublicationCoverMaxBytes = 5 << 20
	PublicationCoverMaxEdge  = 1920
)

var coverDraftKey = regexp.MustCompile(`^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type CoverDimensionsError struct {
	MinWidth, MinHeight int
}

func (e *CoverDimensionsError) Error() string {
	return fmt.Sprintf("请选择至少 %d×%d 像素的百家号封面", e.MinWidth, e.MinHeight)
}

func (e *CoverDimensionsError) Unwrap() error { return ErrInvalid }

type publicationCoverStore interface {
	SavePublicationCover(context.Context, model.File, string, model.ImageMetadata, func(model.File) (model.File, error)) (model.File, repository.ReplacedObject, error)
	RemoveReplacedObject(context.Context, repository.ReplacedObject, func() error) error
}

type CoverSlot struct {
	Platform            string
	Label               string
	Width, Height       int
	MinWidth, MinHeight int
}

// PlatformCoverSlots returns the primary and secondary cover slot keys for a platform.
func PlatformCoverSlots(p string) ([2]string, bool) {
	switch p {
	case platform.Baidu:
		return [2]string{"baidu-landscape", "baidu-portrait"}, true
	case platform.Bilibili:
		return [2]string{"bilibili-feed", "bilibili-space"}, true
	default:
		return [2]string{}, false
	}
}

func PublicationCoverSlot(slot string) (CoverSlot, bool) {
	switch slot {
	case "baidu-landscape":
		return CoverSlot{platform.Baidu, "百度横版 16:9", 16, 9, 720, 405}, true
	case "baidu-portrait":
		return CoverSlot{platform.Baidu, "百度竖版 3:4", 3, 4, 414, 552}, true
	case "bilibili-feed":
		return CoverSlot{Platform: platform.Bilibili, Label: "B站首页推荐 4:3", Width: 4, Height: 3}, true
	case "bilibili-space":
		return CoverSlot{Platform: platform.Bilibili, Label: "B站个人空间 16:9", Width: 16, Height: 9}, true
	default:
		return CoverSlot{}, false
	}
}

// SavePublicationArtwork accepts only provider-rendered PNG bytes and provenance.
func (s *Service) SavePublicationArtwork(ctx context.Context, actor identity.PublicUser, draftKey, slot string, data []byte, metadata model.ImageMetadata) (model.FileView, error) {
	if metadata.RenderInputHash == "" || metadata.RenderVersion == "" || !json.Valid(metadata.RenderInput) || metadata.Preview {
		return model.FileView{}, ErrInvalid
	}
	metadata.Format, metadata.Source, metadata.OriginType = "png", "render", "publication_template"
	return s.savePublicationCover(ctx, actor, draftKey, slot, data, metadata)
}

func (s *Service) savePublicationCover(ctx context.Context, actor identity.PublicUser, draftKey, slot string, data []byte, metadata model.ImageMetadata) (model.FileView, error) {
	if _, err := scope(actor); err != nil {
		return model.FileView{}, err
	}
	if !coverDraftKey.MatchString(draftKey) {
		return model.FileView{}, ErrInvalid
	}
	spec, ok := PublicationCoverSlot(slot)
	if !ok {
		return model.FileView{}, ErrInvalid
	}
	if len(data) > PublicationCoverMaxBytes {
		return model.FileView{}, ErrTooLarge
	}
	info, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || info.Width <= 0 || info.Height <= 0 || info.Width*spec.Height != info.Height*spec.Width {
		return model.FileView{}, ErrInvalid
	}
	if info.Width < spec.MinWidth || info.Height < spec.MinHeight {
		return model.FileView{}, &CoverDimensionsError{spec.MinWidth, spec.MinHeight}
	}
	metadata.Width, metadata.Height, metadata.OriginNote = info.Width, info.Height, spec.Label
	repo, ok := s.Repo.(publicationCoverStore)
	if !ok {
		return model.FileView{}, errors.New("publication cover repository unavailable")
	}
	slotID := storage.DigestOf([]byte(fmt.Sprintf("%d/%s/%s", actor.ID, draftKey, slot)))
	seed, err := coverSeed(actor, spec, metadata)
	if err != nil {
		return model.FileView{}, err
	}
	seed.PublicationCoverSlot = &slotID
	f, obsolete, err := repo.SavePublicationCover(ctx, seed, storage.DigestOf(data), metadata, func(current model.File) (model.File, error) {
		current.Extension, current.ContentType = seed.Extension, seed.ContentType
		return s.writeCover(ctx, current, data, metadata)
	})
	if err != nil {
		return model.FileView{}, err
	}
	if obsolete.ID != 0 {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := s.removeReplacedCover(cleanupCtx, repo, obsolete); err != nil {
			hlog.CtxWarnf(ctx, "module=files action=remove_replaced_cover file_id=%d error=%v", f.ID, err)
		}
	}
	f.OwnerName, f.TeamName = actor.Nickname, actor.TeamName
	if f.OwnerName == "" {
		f.OwnerName = actor.Username
	}
	return s.view(f)
}

func (s *Service) ReadView(actor identity.PublicUser, id int64) (model.FileView, error) {
	file, err := s.Read(actor, id)
	if err != nil {
		return model.FileView{}, err
	}
	return s.view(file)
}

func (s *Service) removeReplacedCover(ctx context.Context, repo publicationCoverStore, item repository.ReplacedObject) error {
	return repo.RemoveReplacedObject(ctx, item, func() error {
		if err := s.Objects.Remove(ctx, item.Location); err != nil && !errors.Is(err, storage.ErrObjectNotFound) {
			return err
		}
		return nil
	})
}

func ReplacedCoverSweep() func(context.Context) error {
	var cursor int64
	return func(ctx context.Context) error {
		if !storage.Configured() {
			return nil
		}
		svc, err := Wired()
		if err != nil {
			return err
		}
		repo := repository.Store{DB: database.DB()}
		items, err := repo.ReplacedObjects(ctx, cursor, 8)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			cursor = 0
			return nil
		}
		var failures error
		for _, item := range items {
			if err := ctx.Err(); err != nil {
				return err
			}
			cursor = item.ID
			removeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := svc.removeReplacedCover(removeCtx, repo, item)
			cancel()
			if err != nil {
				failures = errors.Join(failures, fmt.Errorf("remove replaced cover for file %d: %w", item.FileID, err))
			}
		}
		return failures
	}
}

func coverSeed(actor identity.PublicUser, spec CoverSlot, metadata model.ImageMetadata) (model.File, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return model.File{}, err
	}
	token := hex.EncodeToString(random)
	now := time.Now().UTC()
	seed := model.File{OwnerID: int64(actor.ID), Name: "发布封面 · " + spec.Label, Type: "image", Extension: metadata.Format, ContentType: "image/" + metadata.Format, ResourceToken: token, CreatedAt: now, UpdatedAt: now}
	if actor.TeamID != nil {
		team := int64(*actor.TeamID)
		seed.TeamID = &team
	}
	return seed, nil
}

func (s *Service) storeCrop(ctx context.Context, actor identity.PublicUser, spec CoverSlot, data []byte) (model.File, error) {
	info, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return model.File{}, err
	}
	metadata := model.ImageMetadata{Width: info.Width, Height: info.Height, Format: "jpeg", Source: "crop", FileOrigin: model.FileOrigin{OriginType: "publication_crop", OriginNote: spec.Label}}
	file, err := coverSeed(actor, spec, metadata)
	if err != nil {
		return model.File{}, err
	}
	if err = s.Repo.Insert(&file); err != nil {
		return model.File{}, err
	}
	file, err = s.writeCover(ctx, file, data, metadata)
	if err != nil {
		return model.File{}, err
	}
	return file, s.Repo.Ready(file)
}

func (s *Service) writeCover(ctx context.Context, current model.File, data []byte, metadata model.ImageMetadata) (model.File, error) {
	now := time.Now().UTC()
	expected := storage.DigestOf(data)
	rawMetadata, err := json.Marshal(metadata)
	if err != nil {
		return model.File{}, err
	}
	expectedKey := storage.ContentKey(fmt.Sprintf("%s%d", model.PublicationPrefix, current.ID), expected, current.Extension)
	location, err := storage.Reference(s.Objects, expectedKey)
	if err != nil {
		return current, err
	}
	bucket, key, err := storage.ObjectLocationParts(location)
	if err != nil || bucket != s.Bucket || key != expectedKey {
		return current, errors.New("publication cover storage bucket mismatch")
	}
	if current.PublicationCoverSlot == nil {
		if err := s.Repo.SetLocation(current.ID, bucket, key); err != nil {
			return current, err
		}
	}
	if err := s.Objects.PutImmutable(ctx, location, bytes.NewReader(data), int64(len(data)), current.ContentType, expected); err != nil {
		return current, err
	}
	current.BucketKey, current.ObjectKey, current.SizeBytes = bucket, key, int64(len(data))
	current.SHA256, current.MetadataJSON = expected, rawMetadata

	current.UpdatedAt, current.UploadedAt, current.ThumbnailKey = now, &now, nil
	return current, nil
}
