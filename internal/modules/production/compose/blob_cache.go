package compose

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const DefaultBlobCacheMaxBytes int64 = 20 << 30 // 20 GiB

// BlobCache is a disk-backed, content-addressed read-only cache keyed by
// SHA-256. Cached files are hard-linked into each compose attempt directory so
// repeated renders of the same source video, intro/ad clip, or ending slice
// incur zero re-download and zero extra disk space (never kept in RAM).
type BlobCache struct {
	Root     string
	MaxBytes int64
	mu       sync.Mutex
}

// NewBlobCache creates a CAS cache rooted at dir. maxBytes defaults to 20 GiB
// when non-positive.
func NewBlobCache(dir string, maxBytes int64) *BlobCache {
	if maxBytes <= 0 {
		maxBytes = DefaultBlobCacheMaxBytes
	}
	return &BlobCache{Root: dir, MaxBytes: maxBytes}
}

func validSHA256(digest string) bool {
	if len(digest) != 64 {
		return false
	}
	for i := 0; i < len(digest); i++ {
		c := digest[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func (c *BlobCache) blobPath(digest string) string {
	return filepath.Join(c.Root, digest[:2], digest)
}

// GetOrFetch materializes the immutable blob identified by digest at target
// (via hard link, falling back to copy across filesystems). If not yet cached,
// fetch is invoked to populate a temporary file which is verified against
// expectedSize and digest before committing to the cache.
func (c *BlobCache) GetOrFetch(digest string, expectedSize int64, target string, fetch func(tempPath string) error) (bool, error) {
	digest = strings.ToLower(strings.TrimSpace(digest))
	if c == nil || c.Root == "" || !validSHA256(digest) {
		return false, fetch(target)
	}
	blob := c.blobPath(digest)
	if info, err := os.Stat(blob); err == nil && info.Mode().IsRegular() && (expectedSize <= 0 || info.Size() == expectedSize) {
		now := time.Now()
		_ = os.Chtimes(blob, now, now)
		if err := linkOrCopy(blob, target); err == nil {
			return true, nil
		}
	}

	if err := os.MkdirAll(filepath.Dir(blob), 0o700); err != nil {
		return false, err
	}
	var nonce [8]byte
	_, _ = rand.Read(nonce[:])
	tmp := blob + ".tmp-" + hex.EncodeToString(nonce[:])
	defer os.Remove(tmp)

	if err := fetch(tmp); err != nil {
		return false, err
	}
	gotSize, gotSHA, err := hashFile(tmp)
	if err != nil {
		return false, err
	}
	if (expectedSize > 0 && gotSize != expectedSize) || gotSHA != digest {
		return false, fmt.Errorf("blob cache integrity mismatch: size=%d sha=%s", gotSize, gotSHA)
	}
	_ = os.Chmod(tmp, 0o444)
	if err := os.Rename(tmp, blob); err != nil {
		// Another concurrent worker may have committed the identical immutable blob.
		if info, statErr := os.Stat(blob); statErr != nil || !info.Mode().IsRegular() || (expectedSize > 0 && info.Size() != expectedSize) {
			return false, err
		}
	}
	if err := linkOrCopy(blob, target); err != nil {
		return false, err
	}
	c.evictLRU()
	return false, nil
}

// Stats returns the current number of cached blobs and their total size in bytes.
func (c *BlobCache) Stats() (int, int64, error) {
	if c == nil || c.Root == "" {
		return 0, 0, nil
	}
	entries, total, err := c.scanBlobs()
	return len(entries), total, err
}

type cachedBlob struct {
	path  string
	size  int64
	mtime time.Time
}

func (c *BlobCache) scanBlobs() ([]cachedBlob, int64, error) {
	var out []cachedBlob
	var total int64
	err := filepath.WalkDir(c.Root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() || strings.Contains(d.Name(), ".tmp-") {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil || !info.Mode().IsRegular() {
			return nil
		}
		out = append(out, cachedBlob{path: path, size: info.Size(), mtime: info.ModTime()})
		total += info.Size()
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	return out, total, err
}

func (c *BlobCache) evictLRU() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.MaxBytes <= 0 {
		return
	}
	entries, total, err := c.scanBlobs()
	if err != nil || total <= c.MaxBytes {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].mtime.Before(entries[j].mtime) })
	for _, entry := range entries {
		if total <= c.MaxBytes {
			break
		}
		// Unlinking a cached blob is safe even if an active compose attempt
		// holds a hard link to the same inode.
		if err := os.Remove(entry.path); err == nil {
			total -= entry.size
		}
	}
}

func hashFile(path string) (int64, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

func linkOrCopy(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	_ = os.Remove(dst)
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	// Cross-device fallback: copy to temporary file and rename atomically.
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".copy"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	return os.Rename(tmp, dst)
}
