package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	"golang.org/x/image/webp"
)

func CoverReclaimSweep(eligible repository.CoverReclaimCheck) func(context.Context) error {
	var cursor, abandonedCursor int64
	return func(ctx context.Context) error {
		if !storage.Configured() {
			return nil
		}
		s, err := Wired()
		if err != nil {
			return err
		}
		repo := repository.Store{DB: database.DB(), CheckReferences: referenceCheck}
		cutoffAbandoned := time.Now().UTC().AddDate(0, 0, -7)
		ids, err := repo.AbandonedCoverIDs(ctx, abandonedCursor, cutoffAbandoned)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			abandonedCursor = 0
		}
		var failures error
		for _, id := range ids {
			abandonedCursor = id
			runCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			file, err := repo.BeginAbandonedCoverDelete(runCtx, id, cutoffAbandoned)
			if err == nil {
				err = s.purgeDeleted(runCtx, file)
			}
			cancel()
			if err != nil && !errors.Is(err, repository.ErrInUse) && !errors.Is(err, repository.ErrNotFound) {
				failures = errors.Join(failures, fmt.Errorf("purge abandoned cover %d: %w", id, err))
			}
		}
		retentionDays := config.Get().Storage.ObjectStorage.EffectiveGeneratedCoverOriginalRetentionDays()
		cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
		items, err := repo.CoverReclaimCandidates(ctx, cursor, 8, cutoff)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			cursor = 0
			return failures
		}
		for _, f := range items {
			if err := ctx.Err(); err != nil {
				return err
			}
			cursor = f.ID
			runCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			err := s.reclaimOriginal(runCtx, repo, f, eligible)
			cancel()
			if err != nil {
				failures = errors.Join(failures, fmt.Errorf("reclaim original of file %d: %w", f.ID, err))
			}
		}
		return failures
	}
}

func (s *Service) reclaimOriginal(ctx context.Context, repo repository.Store, f model.File, eligible repository.CoverReclaimCheck) error {
	info, err := s.ThumbnailInfo(ctx, f)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size < 12 || info.Size > 1<<20 || info.ContentType != "image/webp" {
		return nil
	}
	thumbnail, err := s.OpenThumbnail(ctx, info)
	if err != nil {
		return err
	}
	image, decodeErr := webp.Decode(io.LimitReader(thumbnail, info.Size))
	thumbnail.Close()
	if decodeErr != nil {
		return decodeErr
	}
	if image.Bounds().Dx() <= 0 || image.Bounds().Dy() <= 0 {
		return nil
	}
	marked, err := repo.MarkCoverReclaim(ctx, f, eligible)
	if err != nil || !marked {
		return err
	}
	original := f.ObjectLocation()
	if err := s.Objects.Remove(ctx, original); err != nil && !errors.Is(err, storage.ErrObjectNotFound) {
		return err
	}
	if _, err := s.Objects.Stat(ctx, original); !errors.Is(err, storage.ErrObjectNotFound) {
		if err != nil {
			return err
		}
		return errors.New("original removal could not be confirmed")
	}
	return repo.FinishCoverReclaim(ctx, f)
}
