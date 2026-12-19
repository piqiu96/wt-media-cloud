package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/media"
	"github.com/wt-media/wt-media-cloud/internal/infra/storage"
	"github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
	"github.com/wt-media/wt-media-cloud/internal/modules/image/render"
)

type memoryFiles struct {
	records      map[int64]model.File
	next         int64
	directory    model.Directory
	kind, search string
	page         int
}

func (m *memoryFiles) SetLocation(id int64, bucket, key string) error {
	f := m.records[id]
	f.BucketKey = bucket
	f.ObjectKey = key
	m.records[id] = f
	return nil
}

func (m *memoryFiles) Insert(f *model.File) error {
	m.next++
	f.ID = m.next
	m.records[f.ID] = *f
	return nil
}
func (m *memoryFiles) Ready(f model.File) error { m.records[f.ID] = f; return nil }
func (m *memoryFiles) Find(id int64) (model.File, error) {
	f, ok := m.records[id]
	if !ok || f.UploadedAt == nil {
		return f, ErrNotFound
	}
	return f, nil
}
func (m *memoryFiles) FindToken(token string) (model.File, error) {
	for _, f := range m.records {
		if f.ResourceToken == token && f.UploadedAt != nil {
			return f, nil
		}
	}
	return model.File{}, ErrNotFound
}
func (m *memoryFiles) Rename(id int64, name string) error {
	f := m.records[id]
	f.Name = name
	m.records[id] = f
	return nil
}
func (m *memoryFiles) BeginDelete(id int64) error {
	f := m.records[id]
	if f.DeletedAt == nil {
		now := time.Now().UTC()
		f.DeletedAt = &now
	}
	m.records[id] = f
	return nil
}
func (m *memoryFiles) References(int64) error { return nil }
func (m *memoryFiles) Delete(id int64) error  { delete(m.records, id); return nil }
func (m *memoryFiles) List(scope model.Scope, directory model.Directory, kind, search string, page, size int) ([]model.File, int64, error) {
	m.directory, m.kind, m.search, m.page = directory, kind, search, page
	var out []model.File
	for _, f := range m.records {
		if directory.Aspect != "" && f.VideoAspect() != directory.Aspect {
			continue
		}
		if f.UploadedAt != nil && (scope.All || scope.OwnerID == f.OwnerID || (scope.TeamID > 0 && f.TeamID != nil && scope.TeamID == *f.TeamID)) {
			out = append(out, f)
		}
	}
	return out, int64(len(out)), nil
}

type memoryObjects struct {
	opens                int
	contents             map[string]string
	uploadErr, removeErr error
}

func (m *memoryObjects) Reference(k string) (string, error) {
	return (&url.URL{Scheme: "s3", Host: "wt-media", Path: "/" + k}).String(), nil
}
func (m *memoryObjects) Stat(_ context.Context, k string) (storage.ObjectInfo, error) {
	s, ok := m.contents[k]
	if !ok {
		return storage.ObjectInfo{}, storage.ErrObjectNotFound
	}
	return storage.ObjectInfo{Key: k, Size: int64(len(s))}, nil
}
func (m *memoryObjects) Open(_ context.Context, k string) (io.ReadCloser, error) {
	m.opens++
	return io.NopCloser(strings.NewReader(m.contents[k])), nil
}
func (m *memoryObjects) PutImmutable(_ context.Context, k string, r io.Reader, n int64, ct, sha string) error {
	if m.uploadErr != nil {
		return m.uploadErr
	}
	b, _ := io.ReadAll(r)
	m.contents[k] = string(b)
	return nil
}
func (m *memoryObjects) Put(context.Context, string, io.Reader, int64, string) error {
	return errors.New("must use immutable upload")
}
func (m *memoryObjects) Remove(_ context.Context, k string) error {
	if m.removeErr != nil {
		return m.removeErr
	}
	delete(m.contents, k)
	return nil
}
func (m *memoryObjects) PresignGet(context.Context, string, time.Duration) (storage.Grant, error) {
	return storage.Grant{URL: "https://bucket.example/object"}, nil
}
func operator(id, team int64, role identity.Role) identity.PublicUser {
	t := identity.TeamID(team)
	return identity.PublicUser{ID: identity.UserID(id), Role: role, Status: identity.UserStatusEnabled, TeamID: &t}
}
func testService() (*Service, *memoryFiles, *memoryObjects) {
	r := &memoryFiles{records: map[int64]model.File{}}
	o := &memoryObjects{contents: map[string]string{}}
	return &Service{Repo: r, Objects: o, PublicBaseURL: "https://wt-media.bucket.example", Bucket: "wt-media", MaxBytes: 64, Inspect: func(context.Context, string, string) (string, string, media.Info, error) {
		return "image", "image/png", media.Info{Width: 640, Height: 360}, nil
	}}, r, o
}

func TestUploadRequiresNameAndNeverPublishesFailedObject(t *testing.T) {
	s, r, o := testService()
	a := operator(1, 10, identity.RoleOperator)
	for _, name := range []string{"", "../逃逸", "a/b", "bad:name"} {
		if _, err := s.Upload(context.Background(), a, name, "image.png", strings.NewReader("png")); !errors.Is(err, ErrInvalid) {
			t.Fatalf("name=%q err=%v", name, err)
		}
	}
	o.uploadErr = errors.New("bucket unavailable")
	if _, err := s.Upload(context.Background(), a, "开头图片", "image.png", strings.NewReader("png")); err == nil {
		t.Fatal("upload failure became success")
	}
	items, _, _ := r.List(model.Scope{All: true}, model.Directory{}, "", "", 1, 20)
	if len(items) != 0 {
		t.Fatal("unverified upload visible")
	}
}
func TestVerifiedFileHasIDNameStableURLAndRenameKeepsObject(t *testing.T) {
	s, r, o := testService()
	a := operator(1, 10, identity.RoleOperator)
	f, err := s.Upload(context.Background(), a, "开头图片.png", "original.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	stored := r.records[f.ID]
	if stored.DeletedAt != nil {
		t.Fatalf("uploaded file deleted_at=%v", stored.DeletedAt)
	}
	if stored.BucketKey != "wt-media" || stored.ObjectKey != "file-ku/files/upload/image/1_"+f.SHA256+".png" || f.Filename != "开头图片.png" || f.PublicURL == "" || f.ResourcePath != f.PublicURL {
		t.Fatalf("file=%+v stored=%+v", f, stored)
	}
	changed, err := s.Rename(a, f.ID, "新名称")
	if err != nil || changed.ResourcePath != f.ResourcePath || changed.PublicURL != f.PublicURL || r.records[f.ID].ObjectKey != stored.ObjectKey || len(o.contents) != 1 {
		t.Fatalf("rename=%+v err=%v", changed, err)
	}
}

func TestFileScopeAndDeleteRevokeResource(t *testing.T) {
	s, r, o := testService()
	a := operator(1, 10, identity.RoleOperator)
	f, err := s.Upload(context.Background(), a, "视频", "original.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		a    identity.PublicUser
		want bool
	}{{a, true}, {operator(2, 10, identity.RoleOperator), false}, {operator(2, 10, identity.RoleSeniorOperator), true}, {operator(3, 20, identity.RoleSeniorOperator), false}, {operator(9, 20, identity.RoleAdmin), true}} {
		_, err := s.Read(tc.a, f.ID)
		if (err == nil) != tc.want {
			t.Fatalf("actor=%+v err=%v", tc.a, err)
		}
	}
	token := r.records[f.ID].ResourceToken
	if _, err := s.Resource(context.Background(), token, false); err != nil {
		t.Fatal(err)
	}
	o.removeErr = errors.New("storage unavailable")
	if err := s.Delete(context.Background(), a, f.ID); err == nil {
		t.Fatal("failed delete claimed success")
	}
	if _, err := s.Resource(context.Background(), token, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting file still accessible: %v", err)
	}
	o.removeErr = nil
	if err := s.Delete(context.Background(), a, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Resource(context.Background(), token, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted resource usable: %v", err)
	}
}

func TestVideoCannotBypassContainerValidationByRenaming(t *testing.T) {
	for _, tc := range []struct {
		ext, format, codec string
		duration           float64
		valid              bool
	}{
		{"mp4", "gif", "gif", 6, false}, {"mp4", "matroska,webm", "vp9", 6, false}, {"mp4", "mov,mp4,m4a,3gp,3g2,mj2", "h264", 6, true}, {"mp4", "mov,mp4", "h264", 0, false}, {"webm", "matroska,webm", "vp9", 6, true}, {"png", "png_pipe", "png", 0, true}, {"png", "mov,mp4", "h264", 6, false},
	} {
		_, _, err := verifiedType(media.Info{Format: tc.format, VideoCodec: tc.codec, Duration: tc.duration}, tc.ext)
		if (err == nil) != tc.valid {
			t.Fatalf("%+v err=%v", tc, err)
		}
	}
}

func TestPublicURLUsesStoredKeyAfterDisplayRename(t *testing.T) {
	s, r, _ := testService()
	actor := operator(1, 10, identity.RoleOperator)
	f, err := s.Upload(context.Background(), actor, "开头 100%#1", "a.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	stored := r.records[f.ID]
	want := "https://wt-media.bucket.example/" + stored.ObjectKey
	if f.PublicURL != want || stored.ObjectKey != "file-ku/files/upload/image/1_"+f.SHA256+".png" {
		t.Fatalf("public URL=%q objectKey=%q", f.PublicURL, stored.ObjectKey)
	}
	renamed, err := s.Rename(actor, f.ID, "新名")
	if err != nil || renamed.PublicURL != want {
		t.Fatalf("rename: %+v %v", renamed, err)
	}
	list, _, err := s.List(actor, "", "", 1, 20)
	if err != nil || len(list) != 1 || list[0].PublicURL != want {
		t.Fatalf("list: %+v %v", list, err)
	}
}

func TestInvalidPublicConfigurationDoesNotAllocateOrUpload(t *testing.T) {
	for _, base := range []string{"", "http://bucket.example", "https://bucket.example?signature=x"} {
		s, r, o := testService()
		s.PublicBaseURL = base
		if _, err := s.Upload(context.Background(), operator(1, 10, identity.RoleOperator), "开头", "a.png", strings.NewReader("png")); err == nil {
			t.Fatal("invalid origin accepted")
		}
		if len(r.records) != 0 || len(o.contents) != 0 {
			t.Fatal("invalid origin caused side effects")
		}
	}
	s, r, _ := testService()
	s.Bucket = "other-bucket"
	if _, err := s.Upload(context.Background(), operator(1, 10, identity.RoleOperator), "开头", "a.png", strings.NewReader("png")); err == nil || len(r.records) != 0 {
		t.Fatal("wrong bucket accepted")
	}
}

func TestDeletingFileNeverBecomesReadableAfterStorageFailure(t *testing.T) {
	s, r, o := testService()
	a := operator(1, 10, identity.RoleOperator)
	f, err := s.Upload(context.Background(), a, "封面", "a.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	o.removeErr = errors.New("storage unavailable")
	if err := s.Delete(context.Background(), a, f.ID); err == nil {
		t.Fatal("failed delete claimed success")
	}
	if r.records[f.ID].DeletedAt == nil {
		t.Fatal("failed delete lost durable recovery state")
	}
	if _, err := s.Read(a, f.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting file selectable: %v", err)
	}
	token := r.records[f.ID].ResourceToken
	if _, err := s.Resource(context.Background(), token, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleting file still grants access: %v", err)
	}
	items, _, err := s.List(a, "", "", 1, 20)
	if err != nil || len(items) != 1 || items[0].DeletedAt == nil || items[0].ResourcePath != "" || items[0].PublicURL != "" {
		t.Fatalf("deletion recovery row=%+v err=%v", items, err)
	}
	o.removeErr = nil
	if err := s.Delete(context.Background(), a, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.records[f.ID]; ok {
		t.Fatal("retry did not finish deletion")
	}
}

func TestDeletionTimestampSurvivesFailedRetries(t *testing.T) {
	s, _, objects := testService()
	actor := operator(1, 10, identity.RoleOperator)
	file, err := s.Upload(context.Background(), actor, "封面", "a.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	objects.removeErr = errors.New("storage unavailable")
	var first string
	for i := 0; i < 2; i++ {
		if err := s.Delete(context.Background(), actor, file.ID); err == nil {
			t.Fatal("failed deletion claimed success")
		}
		items, _, err := s.List(actor, "", "", 1, 20)
		if err != nil || len(items) != 1 {
			t.Fatalf("recovery listing: %v %v", items, err)
		}
		raw, _ := json.Marshal(items[0])
		var view map[string]any
		if err := json.Unmarshal(raw, &view); err != nil {
			t.Fatal(err)
		}
		timestamp, ok := view["deleted_at"].(string)
		if !ok || timestamp == "" {
			t.Fatalf("missing deletion time: %s", raw)
		}
		if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil {
			t.Fatal(err)
		}
		if _, exists := view["delete_state"]; exists {
			t.Fatal("separate deletion state still exposed")
		}
		if i == 0 {
			first = timestamp
		} else if timestamp != first {
			t.Fatal("retry changed original deletion time")
		}
	}
	objects.removeErr = nil
	if err := s.Delete(context.Background(), actor, file.ID); err != nil {
		t.Fatal(err)
	}
}

// Reject losing the actual decoded dimensions between upload and read-back.
func TestUploadReturnsInspectedImageMetadata(t *testing.T) {
	s, _, _ := testService()
	f, err := s.Upload(context.Background(), operator(1, 10, identity.RoleOperator), "封面", "cover.png", strings.NewReader("png"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(f)
	var v struct {
		Metadata struct {
			Width  int    `json:"width"`
			Height int    `json:"height"`
			Format string `json:"format"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if v.Metadata.Width != 640 || v.Metadata.Height != 360 || v.Metadata.Format != "png" {
		t.Fatalf("decoded image metadata lost: %s", b)
	}
}

func TestUploadRejectsUnknownImageSizeBeforeAllocation(t *testing.T) {
	s, r, o := testService()
	s.Inspect = func(context.Context, string, string) (string, string, media.Info, error) {
		return "image", "image/png", media.Info{}, nil
	}
	_, err := s.Upload(context.Background(), operator(1, 10, identity.RoleOperator), "封面", "cover.png", strings.NewReader("png"))
	if !errors.Is(err, ErrInvalid) || len(r.records) != 0 || len(o.contents) != 0 {
		t.Fatalf("unknown dimensions accepted: %v", err)
	}
}

func TestDirectoryLocksTypeAndKeepsSearchScope(t *testing.T) {
	s, repo, _ := testService()
	a := operator(1, 10, identity.RoleOperator)
	if _, _, err := s.ListDirectory(a, "upload/image", "video", "  42  ", 2, 10); err != nil {
		t.Fatal(err)
	}
	if repo.directory.ID != "upload/image" || repo.kind != "image" || repo.search != "42" || repo.page != 2 {
		t.Fatalf("directory=%q type=%q search=%q page=%d", repo.directory.ID, repo.kind, repo.search, repo.page)
	}
	if _, _, err := s.ListDirectory(a, "upload/%", "", "", 1, 10); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unexpected directory accepted: %v", err)
	}
}

func TestPublicationCropMaterialization(t *testing.T) {
	svc, repo, objects := testService()
	svc.MaxBytes = PublicationCoverMaxBytes
	actor := operator(1, 1, identity.RoleOperator)
	source := model.File{ID: 99, Type: "image", SizeBytes: 1, BucketKey: "wt-media", ObjectKey: "source.png", MetadataJSON: json.RawMessage(`{"width":1280,"height":720,"format":"png"}`)}
	request := PublicationCrop{Source: source, Slot: "baidu-landscape", BackgroundCrop: render.BackgroundCrop{X: .5, Y: .5}}
	direct, err := svc.MaterializePublicationCrop(t.Context(), actor, source, request.Slot, request.BackgroundCrop)
	if err != nil || direct.ID != 99 || len(repo.records) != 0 {
		t.Fatal(direct, err)
	}
	request.Source.MetadataJSON = json.RawMessage(`{"width":719,"height":405,"format":"png"}`)
	if _, err := request.Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatal("undersized crop accepted", err)
	}
	request.Source = source
	request.X = 1.1
	if _, err := request.Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	request.X = 0
	request.Slot = "baidu-portrait"
	var encoded strings.Builder
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 1280, 720))); err != nil {
		t.Fatal(err)
	}
	objects.contents[source.ObjectLocation()] = encoded.String()
	other := request
	other.Slot = "bilibili-feed"
	results, err := svc.MaterializePublicationCrops(t.Context(), actor, []PublicationCrop{request, other})
	if err != nil || len(repo.records) != 2 || objects.opens != 1 {
		t.Fatal(err, objects.opens)
	}
	for index, file := range results {
		spec, _ := PublicationCoverSlot([]string{request.Slot, other.Slot}[index])
		info, err := jpeg.DecodeConfig(strings.NewReader(objects.contents[file.ObjectLocation()]))
		if err != nil || info.Width*spec.Height != info.Height*spec.Width || !strings.HasSuffix(file.ObjectKey, "_"+file.SHA256+".jpeg") {
			t.Fatal(info, err, file)
		}
	}
}

func TestPublicationCropScalesAndUsesRequestedEdge(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 3024, 2016))
	draw.Draw(source, source.Bounds(), image.Black, image.Point{}, draw.Src)
	draw.Draw(source, image.Rect(1512, 0, 3024, 2016), image.White, image.Point{}, draw.Src)
	spec, _ := PublicationCoverSlot("baidu-portrait")
	data, err := encodePublicationCrop(source, spec, render.BackgroundCrop{X: 1, Y: .5})
	if err != nil {
		t.Fatal(err)
	}
	result, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil || result.Bounds().Dx() != 1440 || result.Bounds().Dy() != 1920 || len(data) > PublicationCoverMaxBytes {
		t.Fatal(err)
	}
	red, _, _, _ := result.At(10, 10).RGBA()
	if red < 60000 {
		t.Fatal("crop did not use right edge")
	}
}

func TestPlatformCoverSlots(t *testing.T) {
	if slots, ok := PlatformCoverSlots("baidu"); !ok || slots != [2]string{"baidu-landscape", "baidu-portrait"} {
		t.Fatalf("unexpected baidu cover slots: %v %v", slots, ok)
	}
	if slots, ok := PlatformCoverSlots("bilibili"); !ok || slots != [2]string{"bilibili-feed", "bilibili-space"} {
		t.Fatalf("unexpected bilibili cover slots: %v %v", slots, ok)
	}
	if _, ok := PlatformCoverSlots("xiaohongshu"); ok {
		t.Fatal("expected unknown platform cover slots to fail")
	}
}

func (m *memoryFiles) BeginVideoDelete(id int64) error { return m.BeginDelete(id) }
func TestVideoLibraryMetadata(t *testing.T) {
	svc, repo, _ := testService()
	actor := operator(1, 10, identity.RoleOperator)
	if _, err := svc.UploadVideo(context.Background(), actor, "cover", "cover.png", strings.NewReader("png")); err == nil {
		t.Fatal("image accepted")
	}
	svc.Inspect = func(context.Context, string, string) (string, string, media.Info, error) {
		return "video", "video/mp4", media.Info{Width: 640, Height: 360, Duration: 1.25}, nil
	}
	view, err := svc.UploadVideo(context.Background(), actor, "clip", "clip.mp4", strings.NewReader("mp4"))
	if err != nil {
		t.Fatal(err)
	}
	var meta model.VideoMetadata
	if json.Unmarshal(view.Metadata, &meta) != nil || meta.Duration != 1.25 || meta.Width != 640 || meta.Height != 360 || meta.Format != "mp4" || !repo.records[view.ID].VideoAsset {
		t.Fatalf("%+v", view)
	}
}
