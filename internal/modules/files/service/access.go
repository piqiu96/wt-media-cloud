package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
)

const protectedAccessTTL = 15 * time.Minute

// AccessPath is called only after the file or its saved business reference is
// authorized. A private cover's permanent resource token never leaves Cloud.
func AccessPath(f model.File) string {
	if !f.ProtectedCover() {
		return ResourcePath(f.ResourceToken)
	}
	expiry := time.Now().Add(protectedAccessTTL).Unix()
	return fmt.Sprintf("/api/v1/file-access/%d/%d/%s", f.ID, expiry, hex.EncodeToString(coverMAC(f, expiry)))
}

func coverMAC(f model.File, expiry int64) []byte {
	mac := hmac.New(sha256.New, []byte(f.ResourceToken))
	fmt.Fprintf(mac, "cover-v1/%d/%d/%s", f.ID, expiry, f.SHA256)
	return mac.Sum(nil)
}

func (s *Service) CheckLegacyAccess(token string) error {
	if len(token) != 64 {
		return ErrNotFound
	}
	if _, err := hex.DecodeString(token); err != nil {
		return ErrNotFound
	}
	f, err := s.Repo.FindToken(token)
	if err != nil {
		return err
	}
	if f.ProtectedCover() {
		return ErrNotFound
	}
	return nil
}

func (s *Service) protectedCover(id int64, expires, signature string) (model.File, error) {
	expiry, err := strconv.ParseInt(expires, 10, 64)
	now := time.Now()
	if err != nil || expiry <= now.Unix() || expiry > now.Add(protectedAccessTTL).Unix() || len(signature) != 64 {
		return model.File{}, ErrNotFound
	}
	supplied, err := hex.DecodeString(signature)
	if err != nil {
		return model.File{}, ErrNotFound
	}
	f, err := s.Repo.Find(id)
	if err != nil {
		return f, err
	}
	if f.DeletedAt != nil || !f.ProtectedCover() || len(f.ResourceToken) != 64 || !hmac.Equal(coverMAC(f, expiry), supplied) {
		return model.File{}, ErrNotFound
	}
	return f, nil
}

func (s *Service) ProtectedResource(ctx context.Context, id int64, expiry, signature string, download bool) (storage.Grant, error) {
	f, err := s.protectedCover(id, expiry, signature)
	if err != nil {
		return storage.Grant{}, err
	}
	return s.resourceForFile(ctx, f, s.verifyOriginal(ctx, f), download)
}

func (s *Service) OpenProtectedImage(ctx context.Context, id int64, expiry, signature string) (model.File, io.ReadCloser, error) {
	f, err := s.protectedCover(id, expiry, signature)
	if err != nil {
		return f, nil, err
	}
	return s.openRaster(ctx, f, s.verifyOriginal(ctx, f))
}
