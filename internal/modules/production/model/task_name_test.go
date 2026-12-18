package model

import (
	"strings"
	"testing"
	"time"
)

func TestComposeNames(t *testing.T) {
	for title, want := range map[string]string{" 你好  #话题 @用户  世界 ": "你好 世界", "＃测试　＠作者": "素材 42", strings.Repeat("片", 101): strings.Repeat("片", 100) + "…"} {
		if got := ComposeTaskDisplayName(title, 42); got != want {
			t.Errorf("display name %q, want %q", got, want)
		}
	}
	now := time.Date(2026, 12, 17, 17, 2, 0, 0, time.UTC)
	if got := ComposeBatchName(strings.Repeat("片", 180), now); got != strings.Repeat("片", 166)+" 20261218-0102" {
		t.Errorf("batch name %q", got)
	}
}

func TestComposeTaskDisplayName(t *testing.T) {
	if got := ComposeTaskDisplayName("  素材 #游戏 @作者 标题", 157); got != "素材 标题" {
		t.Fatal(got)
	}
	if got := ComposeTaskDisplayName("#游戏", 157); got != "素材 157" {
		t.Fatal(got)
	}
	if got := ComposeTaskDisplayName(strings.Repeat("文", 145), 157); len([]rune(got)) != 101 {
		t.Fatal(got)
	}
}
