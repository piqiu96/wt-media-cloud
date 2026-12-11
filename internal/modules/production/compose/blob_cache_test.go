package compose

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBlobCacheHitHardLinksAndAvoidsRefetch(t *testing.T) {
	dir := t.TempDir()
	cache := NewBlobCache(filepath.Join(dir, "blobs"), 1024*1024)
	payload := []byte("immutable-compose-source-video-bytes")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])

	fetches := 0
	fetch := func(dst string) error {
		fetches++
		return os.WriteFile(dst, payload, 0o600)
	}

	target1 := filepath.Join(dir, "run1", "source-input")
	hit, err := cache.GetOrFetch(digest, int64(len(payload)), target1, fetch)
	if err != nil || hit || fetches != 1 {
		t.Fatalf("first fetch: hit=%v fetches=%d err=%v", hit, fetches, err)
	}

	target2 := filepath.Join(dir, "run2", "source-input")
	hit, err = cache.GetOrFetch(digest, int64(len(payload)), target2, fetch)
	if err != nil || !hit || fetches != 1 {
		t.Fatalf("second fetch should hit cache: hit=%v fetches=%d err=%v", hit, fetches, err)
	}

	info1, err := os.Stat(target1)
	if err != nil {
		t.Fatal(err)
	}
	info2, err := os.Stat(target2)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(info1, info2) {
		t.Fatal("expected hard-linked targets to share the same inode")
	}
}

func TestBlobCacheEvictsOldestEntriesOverBudget(t *testing.T) {
	dir := t.TempDir()
	cache := NewBlobCache(filepath.Join(dir, "blobs"), 25)

	writeItem := func(name string, content []byte, age time.Duration) string {
		sum := sha256.Sum256(content)
		digest := hex.EncodeToString(sum[:])
		target := filepath.Join(dir, name)
		if _, err := cache.GetOrFetch(digest, int64(len(content)), target, func(dst string) error {
			return os.WriteFile(dst, content, 0o600)
		}); err != nil {
			t.Fatal(err)
		}
		ts := time.Now().Add(-age)
		_ = os.Chtimes(cache.blobPath(digest), ts, ts)
		return digest
	}

	d1 := writeItem("r1", []byte("0123456789abcdef"), 2*time.Hour) // 16 bytes
	d2 := writeItem("r2", []byte("fedcba9876543210"), time.Hour)   // 16 bytes -> total 32 > 25, evicts d1

	if _, err := os.Stat(cache.blobPath(d1)); !os.IsNotExist(err) {
		t.Fatalf("expected oldest blob %s to be evicted", d1)
	}
	if _, err := os.Stat(cache.blobPath(d2)); err != nil {
		t.Fatalf("expected newest blob %s to stay cached: %v", d2, err)
	}
	count, total, err := cache.Stats()
	if err != nil || count != 1 || total != 16 {
		t.Fatalf("stats=(%d,%d,%v), want (1,16,nil)", count, total, err)
	}
}
