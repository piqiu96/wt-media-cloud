package service

import (
	"errors"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/repository"
	"gorm.io/gorm"
)

var ErrInteractionProfileBusy = errors.New("publication profile is busy")

func ReserveInteractionProfile(tx *gorm.DB, owner int64, publicationID uint64, mainID, profileID, kind string, now time.Time) (uint64, error) {
	if kind != "interaction" && kind != "comment_sync" {
		return 0, ErrInvalid
	}
	limit := config.Get().SConf.PublicationExecution.WithDefaults().WindowSlots
	id, err := repository.ReserveInteractionProfile(tx, owner, publicationID, mainID, profileID, kind, limit, now)
	if errors.Is(err, repository.ErrCapacityWait) || errors.Is(err, repository.ErrProfileUse) || errors.Is(err, repository.ErrAdmissionClosed) {
		return 0, ErrInteractionProfileBusy
	}
	return id, err
}

func CloseInteractionProfile(tx *gorm.DB, id uint64, now time.Time) error {
	return repository.CloseInteractionProfile(tx, id, now)
}

func CanRetainInteractionProfile(tx *gorm.DB, useID uint64, mainID, profileID string, now time.Time) (bool, error) {
	return repository.CanRetainInteractionProfile(tx, useID, mainID, profileID, now)
}

func HoldsInteractionProfile(tx *gorm.DB, useID uint64, mainID, profileID string, requireOpened bool) (bool, error) {
	return repository.HoldsInteractionProfile(tx, useID, mainID, profileID, requireOpened)
}

func AuthorizeInteractionOpen(tx *gorm.DB, useID uint64, now time.Time) (bool, error) {
	return repository.AuthorizeInteractionOpen(tx, useID, now)
}
func CheckUnopenedInteraction(tx *gorm.DB, useID uint64) (bool, error) {
	return repository.CheckUnopenedInteraction(tx, useID)
}
func ExpiredUnopenedInteractionUses(db *gorm.DB, now time.Time) ([]uint64, error) {
	return repository.ExpiredUnopenedInteractionUses(db, now)
}
