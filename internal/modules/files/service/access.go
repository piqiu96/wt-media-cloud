package service

import (
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
)

// AccessPath returns the canonical read URL/path for an authorized file.
//   - Images are served directly from object storage via files_public_base_url
//     (falling back to the WebP thumbnail once the original has been reclaimed).
//   - Videos stay on Cloud's token route (/api/v1/file-resources/<token>), which
//     redirects to a short-lived S3 presigned URL.
func AccessPath(f model.File) string {
	if f.DeletedAt != nil {
		return ""
	}
	if f.Type == "image" {
		if url := PublicURL(f); url != "" {
			return url
		}
		if url := ThumbnailURL(f); url != "" {
			return url
		}
	}
	if f.ResourceToken == "" {
		return ""
	}
	return ResourcePath(f.ResourceToken)
}

// PublicURL resolves the direct public object-storage URL for a live image.
// Videos and reclaimed originals intentionally return an empty string.
func PublicURL(f model.File) string {
	origin, bucket := configuredPublicOrigin(f.BucketKey)
	return PublicURLWithOrigin(origin, bucket, f)
}

// ThumbnailURL resolves the direct public object-storage URL for a file's WebP
// thumbnail when one has been generated.
func ThumbnailURL(f model.File) string {
	origin, bucket := configuredPublicOrigin(f.BucketKey)
	return ThumbnailURLWithOrigin(origin, bucket, f)
}

// PublicURLWithOrigin builds a direct public URL for a non-reclaimed file using
// an explicit origin and bucket.
func PublicURLWithOrigin(origin, bucket string, f model.File) string {
	if origin == "" || f.DeletedAt != nil || f.OriginalRemovalPending || f.ReclaimedObjectKey != nil || f.ObjectKey == "" {
		return ""
	}
	if f.Type != "" && f.Type != "image" {
		return ""
	}
	targetBucket := f.BucketKey
	if targetBucket == "" {
		targetBucket = bucket
	}
	if targetBucket == "" {
		return ""
	}
	loc := model.File{BucketKey: targetBucket, ObjectKey: f.ObjectKey}.ObjectLocation()
	u, err := storage.PublicObjectURL(origin, targetBucket, loc)
	if err != nil {
		return ""
	}
	return u
}

// ThumbnailURLWithOrigin builds a direct public URL for a file's WebP thumbnail
// using an explicit origin and bucket.
func ThumbnailURLWithOrigin(origin, bucket string, f model.File) string {
	if origin == "" || f.DeletedAt != nil || f.ThumbnailKey == nil || *f.ThumbnailKey == "" {
		return ""
	}
	targetBucket := f.BucketKey
	if targetBucket == "" {
		targetBucket = bucket
	}
	if targetBucket == "" {
		return ""
	}
	loc := model.File{BucketKey: targetBucket, ObjectKey: *f.ThumbnailKey}.ObjectLocation()
	u, err := storage.PublicObjectURL(origin, targetBucket, loc)
	if err != nil {
		return ""
	}
	return u
}

func configuredPublicOrigin(bucket string) (string, string) {
	cfg, ok := config.TryGet()
	if !ok {
		return "", bucket
	}
	sc := cfg.Storage.ObjectStorage
	if bucket == "" {
		bucket = sc.Bucket
	}
	origin := sc.FilesPublicOrigins[bucket]
	if origin == "" && bucket == sc.Bucket {
		origin = sc.FilesPublicBaseURL
	}
	return origin, bucket
}
