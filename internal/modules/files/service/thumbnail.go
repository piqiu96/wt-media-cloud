package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/HugoSmits86/nativewebp"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	"golang.org/x/image/draw"
)

// ThumbnailSweep uses the file row as the durable work item. A bad image is
// revisited after the current pass and cannot block newer files from rendering.
func ThumbnailSweep() func(context.Context) error {
	var cursor int64
	return func(ctx context.Context) error {
		cfg := config.Get()
		if !cfg.Storage.ObjectStorage.FilesPrivatePrefixesVerified || !storage.Configured() {
			return nil
		}
		s, err := Wired()
		if err != nil {
			return err
		}
		repo := repository.Store{DB: database.DB()}
		items, err := repo.PendingThumbnails(ctx, cursor, 8)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			cursor = 0
			return nil
		}
		var failures error
		for _, file := range items {
			if err := ctx.Err(); err != nil {
				return err
			}
			cursor = file.ID
			if err := s.generateThumbnail(ctx, repo, file); err != nil {
				failures = errors.Join(failures, fmt.Errorf("thumbnail for file %d: %w", file.ID, err))
			}
		}
		return failures
	}
}

func (s *Service) generateThumbnail(ctx context.Context, repo repository.Store, f model.File) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if f.SizeBytes <= 0 || f.SizeBytes > s.MaxBytes {
		return ErrInvalid
	}
	body, err := s.Objects.Open(ctx, f.ObjectLocation())
	if err != nil {
		return err
	}
	defer body.Close()
	original, err := os.CreateTemp("", "wt-thumbnail-input-*")
	if err != nil {
		return err
	}
	defer os.Remove(original.Name())
	defer original.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(original, hash), io.LimitReader(body, f.SizeBytes+1))
	if err != nil {
		return err
	}
	if size != f.SizeBytes || hex.EncodeToString(hash.Sum(nil)) != f.SHA256 {
		return errors.New("thumbnail source content changed")
	}
	if _, err := original.Seek(0, io.SeekStart); err != nil {
		return err
	}
	const maxPixels = 32_000_000
	dimensions, _, err := image.DecodeConfig(original)
	if err != nil {
		return fmt.Errorf("read thumbnail source dimensions: %w", err)
	}
	if dimensions.Width <= 0 || dimensions.Height <= 0 || dimensions.Width > maxPixels/dimensions.Height {
		return ErrInvalid
	}
	if _, err := original.Seek(0, io.SeekStart); err != nil {
		return err
	}
	source, _, err := image.Decode(original)
	if err != nil {
		return fmt.Errorf("decode thumbnail source: %w", err)
	}
	const maxEdge = 320
	bounds := source.Bounds()
	if edge := max(bounds.Dx(), bounds.Dy()); edge > maxEdge {
		scaled := image.NewNRGBA(image.Rect(0, 0, max(1, bounds.Dx()*maxEdge/edge), max(1, bounds.Dy()*maxEdge/edge)))
		draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), source, bounds, draw.Src, nil)
		source = scaled
	}
	var data bytes.Buffer
	if err := nativewebp.Encode(&data, source, nil); err != nil {
		return fmt.Errorf("encode WebP thumbnail: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	key := model.ThumbnailPrefix + strconv.FormatInt(f.ID, 10) + ".webp"
	return repo.PublishThumbnail(ctx, f, key, func() error {
		thumbnail := model.File{BucketKey: f.BucketKey, ObjectKey: key}
		return s.Objects.Put(ctx, thumbnail.ObjectLocation(), &data, int64(data.Len()), "image/webp")
	})
}

func (s *Service) ThumbnailInfo(ctx context.Context, f model.File) (storage.ObjectInfo, error) {
	if f.ThumbnailKey == nil || *f.ThumbnailKey == "" || f.BucketKey == "" {
		return storage.ObjectInfo{}, ErrNotFound
	}
	thumb := model.File{BucketKey: f.BucketKey, ObjectKey: *f.ThumbnailKey}
	info, err := s.Objects.Stat(ctx, thumb.ObjectLocation())
	if errors.Is(err, storage.ErrObjectNotFound) {
		return storage.ObjectInfo{}, ErrNotFound
	}
	return info, err
}

func (s *Service) OpenThumbnail(ctx context.Context, info storage.ObjectInfo) (io.ReadCloser, error) {
	return s.Objects.Open(ctx, info.Key)
}
