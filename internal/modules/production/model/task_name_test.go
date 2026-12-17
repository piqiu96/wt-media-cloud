package model

import (
	"strings"
	"testing"
)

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
