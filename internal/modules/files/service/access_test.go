package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
)

func TestPrivateCoverAcceptsOnlyUnexpiredAccessForCurrentContent(t *testing.T) {
	svc, repo, objects := testService()
	now := time.Now().UTC()
	f := model.File{ID: 3, BucketKey: "wt-media", ObjectKey: model.PublicationPrefix + "3/cover.jpeg", Type: "image", ContentType: "image/jpeg", UploadedAt: &now, ResourceToken: strings.Repeat("a", 64), SizeBytes: 4, SHA256: strings.Repeat("c", 64)}
	repo.records[f.ID] = f
	objects.contents[f.ObjectLocation()] = "JPEG"
	split := strings.Split(AccessPath(f), "/")
	ctx := context.Background()
	if _, err := svc.ProtectedResource(ctx, f.ID, split[5], split[6], false); err != nil {
		t.Fatal(err)
	}
	if err := svc.CheckLegacyAccess(f.ResourceToken); !errors.Is(err, ErrNotFound) {
		t.Fatalf("private file accepted a legacy link: %v", err)
	}
	if _, err := svc.ProtectedResource(ctx, f.ID, strconv.FormatInt(now.Add(-time.Minute).Unix(), 10), split[6], false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("accepted expired access: %v", err)
	}
	f.SHA256 = strings.Repeat("d", 64)
	repo.records[f.ID] = f
	if _, err := svc.ProtectedResource(ctx, f.ID, split[5], split[6], false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old grant points to newer content: %v", err)
	}
	thumbnail := model.ThumbnailPrefix + "3.webp"
	original := f.ObjectKey
	f.ThumbnailKey, f.ReclaimedObjectKey, f.ObjectKey = &thumbnail, &original, ""
	thumb := model.File{BucketKey: f.BucketKey, ObjectKey: thumbnail}
	objects.contents[thumb.ObjectLocation()] = "thumbnail"
	repo.records[f.ID] = f
	split = strings.Split(AccessPath(f), "/")
	if _, err := svc.ProtectedResource(ctx, f.ID, split[5], split[6], true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reclaimed original is still downloadable: %v", err)
	}
	if _, err := svc.ProtectedResource(ctx, f.ID, split[5], split[6], false); err != nil {
		t.Fatalf("reclaimed original lost historical preview: %v", err)
	}
}
