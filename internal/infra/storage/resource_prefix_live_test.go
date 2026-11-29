package storage

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
)

func TestLiveResourcePrefixPolicy(t *testing.T) {
	if os.Getenv("WT_MEDIA_TEST_STORAGE_POLICY") != "1" {
		t.Skip("requires an authorized storage deployment and synthetic objects")
	}
	config.MustInitializeRuntimePaths()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	sc := cfg.Storage.ObjectStorage
	store, err := newMinioStore(sc, cfg.Credentials.ObjectStorage)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if caPath := os.Getenv("WT_MEDIA_TEST_STORAGE_CA"); caPath != "" {
		pem, err := os.ReadFile(caPath)
		if err != nil {
			t.Fatal(err)
		}
		roots, err := x509.SystemCertPool()
		if err != nil || !roots.AppendCertsFromPEM(pem) {
			t.Fatal("could not load storage probe CA")
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{RootCAs: roots}
		client.Transport = transport
		t.Cleanup(transport.CloseIdleConnections)
	}
	payload := "synthetic-storage-policy-probe"
	for _, prefix := range []string{"upload/image", "generated/output", "generated/publication", "thumbnail"} {
		t.Run(prefix, func(t *testing.T) {
			nonce := make([]byte, 12)
			if _, err := rand.Read(nonce); err != nil {
				t.Fatal(err)
			}
			key, err := store.Reference(fmt.Sprintf("file-ku/files/%s/0_policy_probe_%x.bin", prefix, nonce))
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			if err := store.Put(ctx, key, strings.NewReader(payload), int64(len(payload)), "application/octet-stream"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				cleanupCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
				defer cancel()
				if err := store.Remove(cleanupCtx, key); err != nil {
					t.Error(err)
				}
			})
			publicURL, err := PublicObjectURL(sc.FilesPublicBaseURL, sc.Bucket, key)
			if err != nil {
				t.Fatal(err)
			}
			response, err := client.Get(publicURL)
			if err != nil {
				t.Fatalf("public origin request failed: %v", err)
			}
			response.Body.Close()
			body, err := store.Open(ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(body)
			body.Close()
			if err != nil || string(got) != payload {
				t.Fatal("authenticated object recovery failed")
			}
			grant, err := store.PresignGet(ctx, key, time.Minute)
			if err != nil {
				t.Fatal("cannot mint an object read grant")
			}
			signed, err := client.Get(grant.URL)
			if err != nil {
				t.Fatal("signed object request failed")
			}
			got, err = io.ReadAll(io.LimitReader(signed.Body, 4096))
			signed.Body.Close()
			if err != nil || signed.StatusCode != 200 || string(got) != payload {
				t.Fatalf("signed object status=%d; bytes differ", signed.StatusCode)
			}
			t.Logf("public gateway status=%d; signed storage bytes verified", response.StatusCode)
			if strings.HasPrefix(prefix, "upload/") {
				if response.StatusCode != 200 {
					t.Errorf("upload anonymous response %d", response.StatusCode)
				}
				return
			}
			if !deniedAnonymous(response.StatusCode) {
				t.Errorf("expected private prefix, got anonymous response %d", response.StatusCode)
			}
			unsigned, err := url.Parse(grant.URL)
			if err != nil {
				t.Fatal("invalid object endpoint URL")
			}
			unsigned.RawQuery = ""
			fromEndpoint, err := client.Get(unsigned.String())
			if err != nil {
				t.Fatal("unsigned object endpoint request failed")
			}
			fromEndpoint.Body.Close()
			if !deniedAnonymous(fromEndpoint.StatusCode) {
				t.Errorf("direct object endpoint permits anonymous reading: status %d", fromEndpoint.StatusCode)
			}
		})
	}
}

func deniedAnonymous(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusNotFound
}
