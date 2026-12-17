package repository

import (
	"context"

	"gorm.io/gorm"
)

// ContentClaims reserves immutable content identity across all Cloud processes.
// Claims outlive objects: deletion never permits a different payload at an old
// formal filename. Replacements must allocate a new asset identity.
type ContentClaims struct{ DB *gorm.DB }

func (c ContentClaims) Claim(ctx context.Context, locationHash, digest string, size int64) (matched, fresh bool, err error) {
	db := c.DB.WithContext(ctx)
	result := db.Exec(`INSERT IGNORE INTO storage_content_claims (location_hash,sha256,byte_size) VALUES (?,?,?)`, locationHash, digest, size)
	if result.Error != nil {
		return false, false, result.Error
	}
	if result.RowsAffected == 1 {
		return true, true, nil
	}
	var storedDigest string
	var storedSize int64
	if err := db.Raw(`SELECT sha256,byte_size FROM storage_content_claims WHERE location_hash=?`, locationHash).Row().Scan(&storedDigest, &storedSize); err != nil {
		return false, false, err
	}
	return storedDigest == digest && storedSize == size, false, nil
}
