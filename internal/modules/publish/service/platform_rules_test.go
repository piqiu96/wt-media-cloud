package service

import "testing"

func TestPlatformRulesEnableBothPlatformsWithSeparateCoverRules(t *testing.T) {
	rules := GetPlatformRules()
	if len(rules.Platforms) != 2 || rules.Revision == "" {
		t.Fatalf("missing fixed rules: %+v", rules)
	}
	baidu, bili := rules.Platforms[0], rules.Platforms[1]
	if baidu.Platform != "baidu" || !baidu.Enabled || baidu.TitleMaxLength != 50 || baidu.Cover.WidthRatio != 16 || baidu.SecondaryCover.Field != "portrait_cover_file_id" || baidu.SecondaryCover.HeightRatio != 4 {
		t.Fatalf("Baidu changed: %+v", baidu)
	}
	if bili.Platform != "bilibili" || !bili.Enabled || bili.Cover.WidthRatio != 4 || bili.SecondaryCover.Field != "space_cover_file_id" || bili.SecondaryCover.WidthRatio != 16 {
		t.Fatalf("invalid Bilibili platform rules: %+v", bili)
	}
	if _, exists := bili.Defaults["declaration"]; exists {
		t.Fatal("default must not invent a content statement")
	}
}

func TestBilibiliDefaultsNeverClaimOriginality(t *testing.T) {
	bili := GetPlatformRules().Platforms[1]
	if bili.Defaults["visibility"] != "public" {
		t.Fatalf("unexpected visibility: %+v", bili)
	}
	if bili.Defaults["statement"] != "内容无需标注" {
		t.Fatal("new Bilibili content must use the confirmed ordinary statement")
	}
	if _, exists := bili.Defaults["rights_reserved"]; exists {
		t.Fatal("must require an explicit authorship choice")
	}
}

func TestCurrentBilibiliPartitionsKeepObservedIDsAndOwnReturnedValues(t *testing.T) {
	options := GetPlatformRules().Platforms[1].PartitionOptions
	if len(options) != 30 || options[7].ID != 1008 || options[7].Name != "游戏" || options[27].ID != 1029 || options[29].Name != "生活经验" {
		t.Fatalf("current type2 catalog changed: %+v", options)
	}
	options[7].Name = "changed"
	if GetPlatformRules().Platforms[1].PartitionOptions[7].Name != "游戏" {
		t.Fatal("caller mutated platform catalog")
	}
}
