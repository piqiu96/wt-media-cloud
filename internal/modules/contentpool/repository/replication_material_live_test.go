package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/config"
	"github.com/wt-media/wt-media-cloud/internal/infra/database"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/model"
)

func TestLiveReplicationMaterialDeduplicatesAndRefusesOtherCategories(t *testing.T) {
	if os.Getenv("WT_MEDIA_TEST_LIVE_DB") != "1" {
		t.Skip("requires migrated loopback MySQL")
	}
	config.MustInitializeRuntimePaths()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, db := range cfg.Databases {
		if db.Host != "127.0.0.1" && db.Host != "localhost" && db.Host != "::1" {
			t.Skip("requires loopback MySQL configuration")
		}
	}
	if err := database.Initialize(cfg.Databases); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	tx := database.DB().Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	var source model.SourceContent
	if err := tx.Raw(`SELECT team_id,category_id,created_by FROM source_contents WHERE category_id IS NOT NULL LIMIT 1`).Row().Scan(&source.TeamID, &source.CategoryID, &source.CreatedBy); err != nil {
		t.Fatalf("eligible fixture: %v", err)
	}
	now := time.Now().UTC()
	source.Platform, source.PlatformContentID, source.SourceType = "douyin", fmt.Sprint(now.UnixNano()), "replication"
	source.SourceURL = "https://www.douyin.com/video/" + source.PlatformContentID
	source.Title, source.CreatedAt, source.UpdatedAt = "复刻测试", now, now
	if _, found, err := materializeReplicationSource(tx, source, nil); err != nil || found {
		t.Fatalf("lookup before import: %v, %v", found, err)
	}
	materialID, found, err := materializeReplicationSource(tx, source, json.RawMessage(`{}`))
	if err != nil || !found || materialID <= 0 {
		t.Fatalf("import: %d, %v, %v", materialID, found, err)
	}
	if replay, found, err := materializeReplicationSource(tx, source, nil); err != nil || !found || replay != materialID {
		t.Fatalf("replay: %d, %v, %v", replay, found, err)
	}
	other := *source.CategoryID + 1
	source.CategoryID = &other
	if _, _, err := materializeReplicationSource(tx, source, json.RawMessage(`{}`)); !errors.Is(err, ErrReplicationSourceUnavailable) {
		t.Fatalf("other category: %v", err)
	}
}
