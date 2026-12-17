package service

import (
	"strings"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
)

func TestPublicAndThumbnailURLResolution(t *testing.T) {
	now := time.Now().UTC()
	const origin = "https://wt-media.bucket.example"
	const bucket = "wt-media"

	img := model.File{
		ID:            3,
		BucketKey:     bucket,
		ObjectKey:     model.PublicationPrefix + "3/abcdef123456.jpeg",
		Type:          "image",
		ContentType:   "image/jpeg",
		UploadedAt:    &now,
		ResourceToken: strings.Repeat("a", 64),
		SizeBytes:     4,
		SHA256:        strings.Repeat("c", 64),
	}
	wantImg := origin + "/" + img.ObjectKey
	if got := PublicURLWithOrigin(origin, bucket, img); got != wantImg {
		t.Fatalf("live image public URL = %q, want %q", got, wantImg)
	}
	if got := ThumbnailURLWithOrigin(origin, bucket, img); got != "" {
		t.Fatalf("image without thumbnail returned %q", got)
	}

	// Reclaimed original must clear PublicURL and expose ThumbnailURL.
	thumbnail := model.ThumbnailPrefix + "3_cccccccccccc.webp"
	original := img.ObjectKey
	img.ThumbnailKey, img.ReclaimedObjectKey, img.ObjectKey = &thumbnail, &original, ""
	if got := PublicURLWithOrigin(origin, bucket, img); got != "" {
		t.Fatalf("reclaimed image still exposed PublicURL %q", got)
	}
	wantThumb := origin + "/" + thumbnail
	if got := ThumbnailURLWithOrigin(origin, bucket, img); got != wantThumb {
		t.Fatalf("reclaimed image thumbnail URL = %q, want %q", got, wantThumb)
	}

	// Video must never expose a public object URL and always stays on /api/v1/file-resources/<token>.
	video := model.File{
		ID:            4,
		BucketKey:     bucket,
		ObjectKey:     model.UploadPrefix + "video/4_abcdef123456.mp4",
		Type:          "video",
		ContentType:   "video/mp4",
		UploadedAt:    &now,
		ResourceToken: strings.Repeat("b", 64),
		SizeBytes:     100,
	}
	if got := PublicURLWithOrigin(origin, bucket, video); got != "" {
		t.Fatalf("video exposed public URL %q", got)
	}
	if got := AccessPath(video); got != "/api/v1/file-resources/"+video.ResourceToken {
		t.Fatalf("video access path = %q", got)
	}

	// Deleted file returns empty URLs.
	deletedAt := now
	img.DeletedAt = &deletedAt
	if got := ThumbnailURLWithOrigin(origin, bucket, img); got != "" {
		t.Fatalf("deleted image returned thumbnail URL %q", got)
	}
	if got := AccessPath(img); got != "" {
		t.Fatalf("deleted image returned access path %q", got)
	}
}
