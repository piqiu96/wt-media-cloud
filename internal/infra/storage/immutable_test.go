package storage

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"sort"
	"strings"
	"sync"
	"testing"
)

func TestImmutableUploadSplitsLargeVideoAndVerifiesSize(t *testing.T) {
	// Leave room for signed streaming framing around an 8 MiB payload part.
	for _, scenario := range []string{"success", "part-failure", "size-mismatch"} {
		t.Run(scenario, func(t *testing.T) {
			const gatewayLimit = 10 * 1024 * 1024
			body := bytes.Repeat([]byte("v"), gatewayLimit+1024)
			digest := DigestOf(body)
			var mu sync.Mutex
			var stored []byte
			heads := 0
			parts := map[int][]byte{}
			var completed, aborted bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
				w.Header().Set("ETag", `"video-etag"`)
				switch {
				case r.Method == "HEAD":
					if stored == nil {
						t.Error("unexpected HEAD before upload")
						w.WriteHeader(http.StatusNotFound)
						return
					}
					heads++
					length := len(stored)
					if scenario == "size-mismatch" {
						length++
					}
					w.Header().Set("Content-Length", fmt.Sprint(length))
				case r.Method == "GET":
					t.Error("unexpected GET")
				case r.Method == "POST" && r.URL.Query().Has("uploads"):
					if r.Header.Get("X-Amz-Meta-Sha256") != digest {
						t.Error("multipart initiation lost content digest metadata")
					}
					w.Header().Set("Content-Type", "application/xml")
					_, _ = w.Write([]byte(`<InitiateMultipartUploadResult><Bucket>test-bucket</Bucket><Key>media-ku/material/188.mp4</Key><UploadId>video-upload</UploadId></InitiateMultipartUploadResult>`))
				case r.Method == "PUT":
					if scenario == "part-failure" {
						w.Header().Set("Content-Type", "application/xml")
						w.WriteHeader(http.StatusBadRequest)
						_, _ = w.Write([]byte(`<Error><Code>InvalidRequest</Code></Error>`))
						return
					}
					if r.ContentLength > gatewayLimit {
						w.WriteHeader(http.StatusRequestEntityTooLarge)
						return
					}
					if r.URL.Query().Get("uploadId") != "video-upload" {
						t.Error("large upload bypassed multipart protocol")
					}
					if r.Header.Get("Content-Md5") == "" {
						t.Error("uploaded part lost its checksum")
					}
					var part int
					_, _ = fmt.Sscan(r.URL.Query().Get("partNumber"), &part)
					reader := io.Reader(r.Body)
					if strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
						reader = httputil.NewChunkedReader(r.Body)
					}
					parts[part], _ = io.ReadAll(reader)
				case r.Method == "POST" && r.URL.Query().Get("uploadId") == "video-upload":
					var completion struct {
						Parts []struct {
							Number int `xml:"PartNumber"`
						} `xml:"Part"`
					}
					if err := xml.NewDecoder(r.Body).Decode(&completion); err != nil {
						t.Error(err)
					}
					if len(completion.Parts) != 2 {
						t.Errorf("completed %d parts, want 2", len(completion.Parts))
					}
					var numbers []int
					for number := range parts {
						numbers = append(numbers, number)
					}
					sort.Ints(numbers)
					for _, number := range numbers {
						stored = append(stored, parts[number]...)
					}
					completed = true
					w.Header().Set("Content-Type", "application/xml")
					_, _ = w.Write([]byte(`<CompleteMultipartUploadResult><Bucket>test-bucket</Bucket><Key>media-ku/material/188.mp4</Key><ETag>"video-etag"</ETag></CompleteMultipartUploadResult>`))
				case r.Method == "DELETE":
					aborted = true
					w.WriteHeader(http.StatusNoContent)
				default:
					t.Errorf("unexpected upload request %s", r.Method)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			s, err := newMinioStore(testStorageConfig(strings.TrimPrefix(server.URL, "http://")), testCredential())
			if err != nil {
				t.Fatal(err)
			}
			key, err := SourceKey(188, digest, "mp4")
			if err != nil {
				t.Fatal(err)
			}
			var progress []int64
			err = s.PutObserved(context.Background(), key, bytes.NewReader(body), int64(len(body)), "video/mp4", digest, UploadObserver{Part: func(sent, total int64) { progress = append(progress, sent) }})
			if scenario == "part-failure" {
				if err == nil || !aborted || completed {
					t.Fatalf("err=%v aborted=%v completed=%v", err, aborted, completed)
				}
				return
			}
			if len(progress) != 2 || progress[0] != 8<<20 || progress[1] != int64(len(body)) {
				t.Fatalf("part progress %v", progress)
			}
			if heads != 1 {
				t.Fatalf("HEAD count %d", heads)
			}
			if scenario == "size-mismatch" {
				if err != ErrObjectSizeMismatch || !completed {
					t.Fatalf("size mismatch: err=%v completed=%v", err, completed)
				}
				return
			}
			if err != nil {
				t.Fatalf("upload video through a bounded gateway: %v", err)
			}
			if !completed || !bytes.Equal(stored, body) {
				t.Fatal("multipart upload did not preserve the verified video")
			}
		})
	}
}

func TestImmutableSingleUpload(t *testing.T) {
	for _, failStat := range []bool{false, true} {
		var methods []string
		var mu sync.Mutex
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			methods = append(methods, r.Method)
			w.Header().Set("Last-Modified", "Mon, 02 Jan 2006 15:04:05 GMT")
			w.Header().Set("ETag", `"test-etag"`)
			if r.Method == "PUT" && r.Header.Get("Content-MD5") == "" {
				t.Error("missing MD5")
			}
			if r.Method == "HEAD" {
				if failStat {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				w.Header().Set("Content-Length", "5")
			}
		}))
		store, err := newMinioStore(testStorageConfig(strings.TrimPrefix(server.URL, "http://")), testCredential())
		if err != nil {
			t.Fatal(err)
		}
		for _, payload := range []string{"first", "first", "other"} {
			digest := DigestOf([]byte(payload))
			key, err := SourceKey(42, digest, "mp4")
			if err != nil {
				t.Fatal(err)
			}
			err = store.PutImmutable(context.Background(), key, strings.NewReader(payload), 5, "video/mp4", digest)
			if (err != nil) != failStat {
				t.Fatalf("failStat=%v err=%v", failStat, err)
			}
		}
		server.Close()
		if strings.Join(methods, ",") != "PUT,HEAD,PUT,HEAD,PUT,HEAD" {
			t.Fatalf("methods: %v", methods)
		}
	}
}

func TestImmutableRejectsMismatchedKeyBeforeUpload(t *testing.T) {
	store, err := newMinioStore(testStorageConfig("localhost:9000"), testCredential())
	if err != nil {
		t.Fatal(err)
	}
	key, err := SourceKey(42, DigestOf([]byte("first")), "mp4")
	if err != nil {
		t.Fatal(err)
	}
	err = store.PutImmutable(context.Background(), key, strings.NewReader("other"), 5, "video/mp4", DigestOf([]byte("other")))
	if err == nil || !strings.Contains(err.Error(), "key does not match") {
		t.Fatalf("mismatched digest: %v", err)
	}
}
