package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
)

func TestLivePrimaryStoreImmutableRoundTrip(t *testing.T) {
	if os.Getenv("WT_MEDIA_STORAGE_LIVE") != "1" {
		t.Skip("set WT_MEDIA_STORAGE_LIVE=1 to verify the configured primary bucket")
	}
	cfg, err := config.LoadFromDir("../../../config")
	if err != nil {
		t.Fatal(err)
	}
	store, err := newMinioStore(cfg.Storage.ObjectStorage, cfg.Credentials.ObjectStorage)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id := time.Now().UnixNano()
	small, large := []byte("small"), bytes.Repeat([]byte("m"), 9<<20)
	if dir := os.Getenv("WT_MEDIA_STORAGE_FIXTURES"); dir != "" {
		small, err = os.ReadFile(filepath.Join(dir, "probe.jpg"))
		if err != nil {
			t.Fatal(err)
		}
		large, err = os.ReadFile(filepath.Join(dir, "probe.mp4"))
		if err != nil {
			t.Fatal(err)
		}
		if len(small) > 8<<20 || len(large) <= 8<<20 {
			t.Fatal("expected small image and multipart video")
		}
	}
	methods := regexp.MustCompile(`(?m)^(GET|HEAD|PUT|POST|DELETE) `)
	checksums := regexp.MustCompile(`(?im)^Content-MD5: `)
	verify := func(key, mime string, data []byte) {
		t.Helper()
		ref, err := store.Reference(key)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := store.Remove(ctx, ref); err != nil {
				t.Error(err)
			}
		})
		var trace bytes.Buffer
		store.client.TraceOn(&trace)
		err = store.PutImmutable(ctx, ref, bytes.NewReader(data), int64(len(data)), mime, DigestOf(data))
		store.client.TraceOff()
		if err != nil {
			t.Fatal(err)
		}
		sequence := strings.Join(methods.FindAllString(trace.String(), -1), "")
		parts := (len(data) + (8 << 20) - 1) / (8 << 20)
		expected := "PUT HEAD "
		if parts > 1 {
			expected = "POST " + strings.Repeat("PUT ", parts) + "POST HEAD "
		}
		count := len(checksums.FindAll(trace.Bytes(), -1))
		t.Logf("%s bytes=%d methods=%sMD5=%d", key, len(data), sequence, count)
		if sequence != expected || count < parts {
			t.Errorf("expected %s with %d checksums", expected, parts)
		}
	}
	for _, prefix := range []string{"file-ku/files/upload/image/", "file-ku/files/generated/publication/"} {
		stem := fmt.Sprintf("%s%d", prefix, id)
		verify(ContentKey(stem, DigestOf(small), "jpg"), "image/jpeg", small)
	}
	for _, prefix := range []string{"media-ku/finalVideo/", "file-ku/video-slices/probe_"} {
		verify(ContentKey(fmt.Sprintf("%s%d", prefix, id), DigestOf(large), "mp4"), "video/mp4", large)
	}
	for offset := range 2 {
		key, err := SourceKey(id+int64(offset), DigestOf(large), "mp4")
		if err != nil {
			t.Fatal(err)
		}
		verify(key, "video/mp4", large)
	}
	stem := fmt.Sprintf("file-ku/files/upload/image/%d", id)
	other := append(bytes.Clone(small), 0)
	verify(ContentKey(stem, DigestOf(other), "jpg"), "image/jpeg", other)
	for _, data := range [][]byte{small, other} {
		body, err := store.Open(ctx, ContentKey(stem, DigestOf(data), "jpg"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(body)
		body.Close()
		if err != nil || !bytes.Equal(got, data) {
			t.Fatal("distinct payloads did not remain isolated")
		}
	}
}
