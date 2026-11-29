package service

import (
	"github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	"gorm.io/gorm"
)

type ReferenceError = repository.ReferenceError

// SetReferenceCheck binds the known business owners at bootstrap, before serving requests.
var referenceCheck func(*gorm.DB, int64) error

func SetReferenceCheck(check func(*gorm.DB, int64) error) { referenceCheck = check }
