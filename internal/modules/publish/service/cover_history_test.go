package service

import (
	"encoding/json"
	"strings"
	"testing"

	filemodel "github.com/wt-media/wt-media-cloud/internal/modules/files/model"
	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
)

func TestMigratedCoverUsesCurrentFileWithoutChangingStoredSnapshot(t *testing.T) {
	original := `{"cover_resource_path":"/api/v1/file-resources/old-token","cover_name":"frozen title"}`
	svc := Service{FindCover: func(id int64) (filemodel.File, error) {
		if id != 42 {
			t.Fatalf("unexpected file ID %d", id)
		}
		return filemodel.File{ID: id, BucketKey: "wt-media", ObjectKey: filemodel.PublicationPrefix + "42/new.png", ResourceToken: "saved-token"}, nil
	}}
	task := model.Task{Platform: "baidu", CoverFileID: 42, ResourceSnapshot: json.RawMessage(original)}
	copy := task
	if err := svc.decorateCoverHistory(&copy); err != nil {
		t.Fatal(err)
	}
	var snapshot map[string]any
	if err := json.Unmarshal(copy.ResourceSnapshot, &snapshot); err != nil {
		t.Fatal(err)
	}
	path, _ := snapshot["cover_resource_path"].(string)
	if !strings.HasPrefix(path, "/api/v1/file-access/42/") || snapshot["cover_name"] != "frozen title" || string(task.ResourceSnapshot) != original {
		t.Fatal("migrated path or frozen snapshot is incorrect")
	}
}
