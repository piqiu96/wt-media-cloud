package storage

import (
	"errors"
	"net/url"
	"strings"

	"github.com/wt-media/wt-media-cloud/internal/config"
)

// ObjectLocationParts decodes the durable S3 path once, including names with
// literal percent signs and Unicode. The returned key is the actual bucket key.
func ObjectLocationParts(location string) (string, string, error) {
	ref, err := url.Parse(location)
	if err != nil || ref.Scheme != "s3" || ref.Host == "" || ref.Hostname() != ref.Host || ref.User != nil || ref.Opaque != "" || ref.RawQuery != "" || ref.ForceQuery || ref.Fragment != "" || !strings.HasPrefix(ref.Path, "/") {
		return "", "", errors.New("unsupported stored object location")
	}
	key := strings.TrimPrefix(ref.Path, "/")
	if err := validateKey(key); err != nil {
		return "", "", err
	}
	return ref.Host, key, nil
}

func ResolveObjectLocation(location string, cfg config.ObjectStorageConfig) (string, string, error) {
	if strings.Contains(location, "://") {
		return ObjectLocationParts(location)
	}
	if err := validateKey(location); err != nil {
		return "", "", err
	}
	bucket, prefix := strings.TrimSpace(cfg.LegacyBucket), cfg.LegacyPrefix
	if bucket == "" {
		bucket, prefix = strings.TrimSpace(cfg.Bucket), cfg.Prefix
	}
	if bucket == "" {
		return "", "", errors.New("stored object bucket is unavailable")
	}
	return bucket, normalisePrefix(prefix) + location, nil
}
