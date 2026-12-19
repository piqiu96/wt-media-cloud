package repository_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/url"
	"strings"
	"testing"

	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	filerepo "github.com/wt-media/wt-media-cloud/internal/modules/files/repository"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"gorm.io/gorm"
)

type coverObjects struct {
	storage.ImmutableStore
	objects map[string][]byte
	fail    error
}

func (*coverObjects) Reference(key string) (string, error) {
	return (&url.URL{Scheme: "s3", Host: "wt-media", Path: "/" + key}).String(), nil
}

func (o *coverObjects) PutImmutable(_ context.Context, key string, body io.Reader, size int64, _ string, digest string) error {
	if o.fail != nil {
		return o.fail
	}
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	if int64(len(data)) != size || storage.DigestOf(data) != digest {
		return errors.New("wrong write checksum")
	}
	o.objects[key] = data
	return nil
}

func (o *coverObjects) Remove(_ context.Context, key string) error {
	delete(o.objects, key)
	return nil
}

func artworkPNG(t *testing.T, fill color.Color) []byte {
	t.Helper()
	pic := image.NewRGBA(image.Rect(0, 0, 414, 552))
	draw.Draw(pic, pic.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
	var data bytes.Buffer
	if err := png.Encode(&data, pic); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestLivePublicationArtworkKeepsDraftFileIDUntilReferenced(t *testing.T) {
	db := isolated(t)
	objects := &coverObjects{objects: make(map[string][]byte)}
	referenced := false
	repo := filerepo.Store{DB: db, CheckReferences: func(_ *gorm.DB, _ int64) error {
		if referenced {
			return filerepo.ErrInUse
		}
		return nil
	}}
	svc := files.Service{Repo: repo, Objects: objects, Bucket: "wt-media", PublicBaseURL: "https://wt-media.bucket.example"}
	ctx := context.Background()
	actor := identity.PublicUser{ID: 1, Role: identity.RoleOperator, Status: identity.UserStatusEnabled}
	const draft = "2bcd98a5-45e4-451a-90e5-8d2d03764c5c"
	save := func(data []byte) (filemodel.FileView, error) {
		return svc.SavePublicationArtwork(ctx, actor, draft, "baidu-portrait", data, filemodel.ImageMetadata{RenderInputHash: "hash", RenderVersion: "test", RenderInput: []byte(`{}`)})
	}
	firstPNG := artworkPNG(t, color.Black)
	secondPNG := artworkPNG(t, color.White)
	first, err := save(firstPNG)
	if err != nil || first.ID == 0 || !strings.HasPrefix(first.PublicURL, "https://wt-media.bucket.example/"+filemodel.PublicationPrefix) || !strings.HasSuffix(first.PublicURL, "_"+first.SHA256+".png") {
		t.Fatalf("save returned an invalid cover file: %+v %v", first, err)
	}
	if dup, err := save(firstPNG); err != nil || dup.ID != first.ID || len(objects.objects) != 1 {
		t.Fatalf("same artwork is not idempotent: %+v %v", dup, err)
	}
	before, err := repo.Find(first.ID)
	if err != nil || !strings.HasPrefix(before.ObjectKey, filemodel.PublicationPrefix) {
		t.Fatalf("wrong artwork object prefix: %+v %v", before, err)
	}
	if err := db.Model(&filemodel.File{}).Where("id=?", first.ID).UpdateColumn("metadata_json", `{}`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := save(firstPNG); err != nil || !bytes.Equal(objects.objects[before.ObjectLocation()], firstPNG) {
		t.Fatalf("metadata change deleted current cover: %v", err)
	}
	objects.fail = errors.New("simulated storage write failure")
	if _, err := save(secondPNG); !errors.Is(err, objects.fail) {
		t.Fatal(err)
	}
	still, err := repo.Find(first.ID)
	if err != nil || still.ObjectLocation() != before.ObjectLocation() || !bytes.Equal(objects.objects[still.ObjectLocation()], firstPNG) {
		t.Fatalf("failed replacement lost the confirmed original: %+v %v", still, err)
	}
	objects.fail = nil
	after, err := save(secondPNG)
	if err != nil || after.ID != first.ID || after.SHA256 == first.SHA256 || len(objects.objects) != 1 {
		t.Fatalf("replacement created a new file ID or failed cleanup: %+v %v", after, err)
	}
	if _, ok := objects.objects[before.ObjectLocation()]; ok {
		t.Fatal("old original remains after replacement")
	}
	pending := filerepo.ReplacedObject{FileID: first.ID, Location: before.ObjectLocation(), CreatedAt: before.CreatedAt}
	if err := db.Create(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := save(firstPNG); err != nil {
		t.Fatal(err)
	}
	left, err := repo.ReplacedObjects(ctx, 0, 10)
	if err != nil || len(left) != 0 {
		t.Fatalf("rollback left pending deletes: %v %v", left, err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if attempt == 1 {
			pending.ID = 0
			if err := db.Create(&pending).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := repo.RemoveReplacedObject(ctx, pending, func() error { return errors.New("sweep targeted current object") }); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(objects.objects[before.ObjectLocation()], firstPNG) {
		t.Fatal("rollback lost original")
	}
	if _, err := save(secondPNG); err != nil {
		t.Fatal(err)
	}
	other := actor
	other.ID++
	if _, err := svc.ReadView(other, after.ID); !errors.Is(err, filerepo.ErrNotFound) {
		t.Fatalf("other operator can read the file: %v", err)
	}
	referenced = true
	if _, err := save(firstPNG); !errors.Is(err, filerepo.ErrInUse) {
		t.Fatalf("referenced file could be rewritten: %v", err)
	}
	var count int64
	if err := db.Table("image_asset").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("artwork register touched the image library: %d %v", count, err)
	}
	retained, err := repo.Find(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	allow := func(*gorm.DB, int64) (bool, error) { return true, nil }
	if marked, err := repo.MarkCoverReclaim(ctx, retained, allow); err != nil || marked {
		t.Fatalf("cover without a thumbnail was marked for reclaim: %t, %v", marked, err)
	}
	thumbnail := filemodel.ThumbnailPrefix + "historical-fixture.webp"
	if err := db.Model(&filemodel.File{}).Where("id=?", first.ID).UpdateColumn("thumbnail_key", thumbnail).Error; err != nil {
		t.Fatal(err)
	}
	retained, err = repo.Find(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if marked, err := repo.MarkCoverReclaim(ctx, retained, allow); err != nil || !marked {
		t.Fatalf("eligible cover was not fenced: %t, %v", marked, err)
	}
	if err := filerepo.LockAvailable(db, []int64{first.ID}); !errors.Is(err, filerepo.ErrNotFound) {
		t.Fatalf("a new original reference was allowed after reclaim began: %v", err)
	}
	if err := objects.Remove(ctx, retained.ObjectLocation()); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishCoverReclaim(ctx, retained); err != nil {
		t.Fatal(err)
	}
	archived, err := repo.Find(first.ID)
	if err != nil || archived.ObjectKey != "" || archived.ThumbnailKey == nil || *archived.ThumbnailKey != thumbnail || archived.ReclaimedObjectKey == nil || *archived.ReclaimedObjectKey != retained.ObjectKey {
		t.Fatalf("reclaim lost the historical file or thumbnail: %+v, %v", archived, err)
	}

}
