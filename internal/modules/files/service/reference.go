package service

import (
	"errors"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	"gorm.io/gorm"
)

type ReferenceError = repository.ReferenceError

// SetReferenceCheck binds the known business owners at bootstrap, before serving requests.
var referenceCheck func(*gorm.DB, int64) error
var nonPublicationReferenceCheck func(*gorm.DB, int64) error

func SetNonPublicationReferenceCheck(check func(*gorm.DB, int64) error) {
	nonPublicationReferenceCheck = check
}

// ReplaceSavedPublicationCover is called after the publication owner has locked
// both rows and verified that no other publication uses either file.
func ReplaceSavedPublicationCover(tx *gorm.DB, current, replacement model.File) (model.File, error) {
	if nonPublicationReferenceCheck == nil {
		return model.File{}, errors.New("non-publication file reference checker is not configured")
	}
	store := repository.Store{DB: tx, CheckReferences: nonPublicationReferenceCheck}
	for _, file := range []model.File{current, replacement} {
		if err := store.References(file.ID); err != nil {
			return model.File{}, err
		}
	}
	return repository.ReplaceSavedPublicationCover(tx, current, replacement)
}

func SetReferenceCheck(check func(*gorm.DB, int64) error) { referenceCheck = check }
