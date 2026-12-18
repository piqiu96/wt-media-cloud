package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/repository"
)

type replicationUploadFileFixture struct {
	files.Repository
	file filemodel.File
}

func (f *replicationUploadFileFixture) Find(int64) (filemodel.File, error) { return f.file, nil }

type replicationUploadStorageFixture struct {
	storage.ImmutableStore
	source      string
	bytes       []byte
	destination string
	copied      []byte
}

func (*replicationUploadStorageFixture) Reference(key string) (string, error) {
	return "s3://wt-media/" + key, nil
}

func (f *replicationUploadStorageFixture) Stat(_ context.Context, key string) (storage.ObjectInfo, error) {
	if key != f.source {
		return storage.ObjectInfo{}, storage.ErrObjectNotFound
	}
	return storage.ObjectInfo{Key: key, Size: int64(len(f.bytes)), ContentType: "video/mp4"}, nil
}

func (f *replicationUploadStorageFixture) Open(_ context.Context, key string) (io.ReadCloser, error) {
	if key != f.source {
		return nil, storage.ErrObjectNotFound
	}
	return io.NopCloser(bytes.NewReader(f.bytes)), nil
}

func (f *replicationUploadStorageFixture) PutImmutable(_ context.Context, key string, body io.Reader, _ int64, _, _ string) error {
	contents, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	f.destination, f.copied = key, contents
	return nil
}

func TestReplicationUploadRequiresOwnerAndCopiesVerifiedVideo(t *testing.T) {
	team := identity.TeamID(7)
	fileTeam := int64(team)
	actor := identity.PublicUser{ID: 9, TeamID: &team, Role: identity.RoleSeniorOperator, Status: identity.UserStatusEnabled}
	now := time.Now()
	body := []byte("verified synthetic video bytes")
	fixture := &replicationUploadFileFixture{file: filemodel.File{
		ID: 25, OwnerID: 12, TeamID: &fileTeam, Type: "video", UploadedAt: &now,
		Name: "source", Extension: "mp4", BucketKey: "wt-media", ObjectKey: "uploads/25.mp4", SizeBytes: int64(len(body)), SHA256: storage.DigestOf(body),
	}}
	objects := &replicationUploadStorageFixture{source: fixture.file.ObjectLocation(), bytes: body}
	svc := &files.Service{Repo: fixture, Objects: objects}
	var created int
	create := func(title string) (int64, error) {
		if title != "source" {
			t.Fatalf("title=%q", title)
		}
		created++
		return 42, nil
	}
	var marks int
	mark := func(scope identity.TeamID, id int64, facts repository.VideoFacts) error {
		marks++
		if scope != team || id != 42 || facts.ObjectKey != "s3://wt-media/media-ku/material/42_"+storage.DigestOf(body)+".mp4" || facts.SizeBytes != int64(len(body)) || facts.SHA256 != storage.DigestOf(body) {
			t.Fatalf("scope=%d id=%d facts=%+v", scope, id, facts)
		}
		return nil
	}
	bind := func() (ReplicationMaterial, error) {
		return bindReplicationUploadMaterial(context.Background(), actor, team, 25, svc, create, mark)
	}
	if _, err := bind(); !errors.Is(err, ErrInvalidInput) || created != 0 || marks != 0 {
		t.Fatalf("foreign upload: %v, creates=%d, marks=%d", err, created, marks)
	}
	fixture.file.OwnerID = int64(actor.ID)
	if material, err := bind(); err != nil || material.MaterialID != 42 || material.Status != ReplicationMaterialReady || created != 1 || marks != 1 || !bytes.Equal(objects.copied, body) {
		t.Fatalf("bound material=%+v, err=%v, creates=%d, marks=%d, location=%s", material, err, created, marks, objects.destination)
	}
	objects.bytes = bytes.Repeat([]byte("x"), len(body))
	if _, err := bind(); err == nil || marks != 1 {
		t.Fatalf("mismatched source bytes: %v, marks=%d", err, marks)
	}
}
