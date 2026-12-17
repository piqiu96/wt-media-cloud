package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	storagerepository "github.com/wt-media/wt-media-cloud/internal/infra/storage/repository"
)

func TestLiveConditionalWrites(t *testing.T) {
	if os.Getenv("WT_MEDIA_STORAGE_CONDITIONAL_LIVE") != "1" {
		t.Skip("set WT_MEDIA_STORAGE_CONDITIONAL_LIVE=1 to verify the configured primary bucket")
	}
	cfg, err := config.LoadFromDir("../../../config")
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Initialize(cfg.Databases); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	store, err := newMinioStore(cfg.Storage.ObjectStorage, cfg.Credentials.ObjectStorage)
	if err != nil {
		t.Fatal(err)
	}
	store.claims = storagerepository.ContentClaims{DB: database.DB()}
	var token [12]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for ext, mime := range map[string]string{"jpg": "image/jpeg", "mp4": "video/mp4"} {
		data, err := os.ReadFile(filepath.Join(os.Getenv("WT_MEDIA_STORAGE_FIXTURES"), "probe."+ext))
		if err != nil {
			t.Fatal(err)
		}
		key, err := store.Reference("file-ku/files/0_storage-check-" + hex.EncodeToString(token[:]) + "." + ext)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := store.Remove(ctx, key); err != nil {
				t.Error(err)
			}
		}()
		var trace bytes.Buffer
		store.client.TraceOn(&trace)
		size := int64(len(data))
		if size == 0 || (size > 8<<20) != (ext == "mp4") {
			t.Fatal("expected small probe.jpg and probe.mp4 larger than 8 MiB")
		}
		err = store.PutImmutable(ctx, key, bytes.NewReader(data), size, mime, DigestOf(data))
		if err != nil {
			t.Fatal(err)
		}
		methods := regexp.MustCompile(`(?m)^(GET|HEAD|PUT|POST|DELETE) |^HTTP/[^ ]+ [0-9]+|(?i:^If-None-Match: \*)`)
		events := strings.Join(methods.FindAllString(trace.String(), -1), " ")
		t.Log(ext, size, events)
		if strings.Count(events, "HEAD") != 1 || strings.Contains(events, "GET") || strings.Index(events, "HEAD") < strings.LastIndex(events, "PUT") || !strings.Contains(strings.ToLower(events), "if-none-match: *") {
			t.Error("first request sequence")
		}

		trace.Reset()
		bucket, object, err := store.resolve(key)
		if err != nil {
			t.Fatal(err)
		}
		opts := minio.PutObjectOptions{ContentType: mime, PartSize: 8 << 20, SendContentMd5: true}
		opts.SetMatchETagExcept("*")
		data[0] ^= 1
		if ext == "mp4" {
			err = store.putImmutableMultipart(ctx, bucket, object, bytes.NewReader(data), size, opts, nil)
		} else {
			_, err = store.client.PutObject(ctx, bucket, object, bytes.NewReader(data), size, opts)
		}
		store.client.TraceOff()
		reader, openErr := store.Open(ctx, key)
		if openErr != nil {
			t.Fatal(openErr)
		}
		first := make([]byte, 1)
		_, readErr := reader.Read(first)
		reader.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		t.Logf("%s original=%x replacement=%x actual=%x", ext, data[0]^1, data[0], first[0])
		t.Log(ext, strings.Join(methods.FindAllString(trace.String(), -1), " "))
		if err == nil {
			t.Errorf("%s duplicate write succeeded", ext)
		} else if minio.ToErrorResponse(err).StatusCode != 412 || first[0] == data[0] {
			t.Errorf("%s conditional write did not protect the object, status %d", ext, minio.ToErrorResponse(err).StatusCode)
		}
	}
}
