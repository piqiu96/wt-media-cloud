package service

import (
	"context"
	"encoding/json"

	"errors"
	"github.com/wt-media/wt-media-cloud/internal/modules/contentpool/model"
	"testing"

	identity "github.com/wt-media/wt-media-cloud/internal/modules/identity/service"
)

func TestReplicationLinkImportsRequireTeamAndCategoryScope(t *testing.T) {
	team := identity.TeamID(7)
	actor := identity.PublicUser{ID: 9, TeamID: &team, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{3}}
	if err := replicationSourceScope(actor, 7, 3); err != nil {
		t.Fatal(err)
	}
	for _, scope := range [][2]int{{8, 3}, {7, 4}} {
		if err := replicationSourceScope(actor, identity.TeamID(scope[0]), identity.CategoryID(scope[1])); !errors.Is(err, ErrForbidden) {
			t.Fatalf("scope %v: %v", scope, err)
		}
	}
	actor.Status = identity.UserStatusDisabled
	if err := replicationSourceScope(actor, 7, 3); !errors.Is(err, ErrForbidden) {
		t.Fatalf("disabled actor: %v", err)
	}
}

func TestReplicationImportResolvesOneShortLinkThenReusesCanonicalMaterial(t *testing.T) {
	team, category := identity.TeamID(7), identity.CategoryID(3)
	actor := identity.PublicUser{ID: 9, TeamID: &team, Role: identity.RoleOperator, Status: identity.UserStatusEnabled, CategoryIDs: []identity.CategoryID{category}}
	client := &searchClientStub{}
	var stored model.SourceContent
	persist := func(input model.SourceContent, raw json.RawMessage) (int64, bool, error) {
		if len(raw) == 0 {
			if stored.PlatformContentID != input.PlatformContentID {
				t.Fatalf("canonical replay did not use same source identity: %+v", input)
			}
			return 42, true, nil
		}
		stored = input
		return 42, true, nil
	}
	short := "https://v.douyin.com/test/"
	if id, err := importReplicationMaterial(context.Background(), actor, team, category, short, client, persist); err != nil || id != 42 {
		t.Fatalf("short link: id=%d, err=%v", id, err)
	}
	if stored.TeamID != team || stored.CategoryID == nil || *stored.CategoryID != category || stored.Title != "链接结果" || stored.ViewCount != 203 || stored.MetricsUpdatedAt == nil || client.fetchByURLReq.URL != short {
		t.Fatalf("imported source=%+v, fetch=%+v", stored, client.fetchByURLReq)
	}
	if id, err := importReplicationMaterial(context.Background(), actor, team, category, stored.SourceURL, client, persist); err != nil || id != 42 || client.fetchByURLCalls != 1 || client.fetchByIDsCalls != 0 {
		t.Fatalf("canonical replay: id=%d, err=%v, client=%+v", id, err, client)
	}
	if _, err := importReplicationMaterial(context.Background(), actor, team, category, "https://v.douyin.com:8443/test/", client, persist); !errors.Is(err, ErrDiscoveryInvalid) || client.fetchByURLCalls != 1 {
		t.Fatalf("unsupported host variant: %v, fetch calls=%d", err, client.fetchByURLCalls)
	}
}
