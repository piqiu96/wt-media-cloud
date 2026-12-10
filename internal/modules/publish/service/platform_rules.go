package service

import (
	files "github.com/wt-media/wt-media-cloud/internal/modules/files/service"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

const platformRulesRevision = "2026.11.27.1"

var bilibiliStatements = []string{"内容无需标注", "含AI生成内容", "含虚构演绎内容", "内容含营销信息", "个人观点，仅供参考", "内容为转载"}

type PartitionOption struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Current human/type2/list, verified in the creator browser on 2026-11-26.
// The publisher rechecks this pair against the live account catalog.
func bilibiliPartitions() []PartitionOption {
	names := []string{"影视", "娱乐", "音乐", "舞蹈", "动画", "绘画", "鬼畜", "游戏", "资讯", "知识", "人工智能", "科技数码", "汽车", "时尚美妆", "家装房产", "户外潮流", "健身", "体育运动", "手工", "美食", "小剧场", "旅游出行", "三农", "动物", "亲子", "健康", "情感"}
	options := make([]PartitionOption, 0, 30)
	for i, name := range names {
		options = append(options, PartitionOption{ID: int64(1001 + i), Name: name})
	}
	return append(options, PartitionOption{ID: 1029, Name: "vlog"}, PartitionOption{ID: 1030, Name: "生活兴趣"}, PartitionOption{ID: 1031, Name: "生活经验"})
}

type CoverRule struct {
	Field       string   `json:"field"`
	WidthRatio  int      `json:"width_ratio"`
	HeightRatio int      `json:"height_ratio"`
	MaxBytes    int64    `json:"max_bytes"`
	Required    bool     `json:"required"`
	Formats     []string `json:"formats"`
}

type PlatformRule struct {
	Platform                string            `json:"platform"`
	Name                    string            `json:"name"`
	Enabled                 bool              `json:"enabled"`
	TitleMaxLength          int               `json:"title_max_length"`
	DescriptionMaxLength    int               `json:"description_max_length"`
	TagsMaxCount            int               `json:"tags_max_count"`
	TagMaxLength            int               `json:"tag_max_length"`
	LengthUnit              string            `json:"length_unit"`
	StatementOptions        []string          `json:"statement_options"`
	PartitionOptions        []PartitionOption `json:"partition_options"`
	SourceMaxLength         int               `json:"source_max_length"`
	SourceRequiredStatement string            `json:"source_required_statement,omitempty"`
	VisibilityOptions       []string          `json:"visibility_options"`
	Cover                   CoverRule         `json:"cover"`
	SecondaryCover          CoverRule         `json:"secondary_cover"`
	Defaults                map[string]any    `json:"defaults"`
}

type PlatformRules struct {
	Revision  string         `json:"revision"`
	Platforms []PlatformRule `json:"platforms"`
}

func GetPlatformRules() PlatformRules {
	cover := func(field, slot string, formats []string) CoverRule {
		spec, _ := files.PublicationCoverSlot(slot)
		return CoverRule{Field: field, WidthRatio: spec.Width, HeightRatio: spec.Height, MaxBytes: files.PublicationCoverMaxBytes, Required: true, Formats: formats}
	}
	baiduSlots, _ := files.PlatformCoverSlots(platform.Baidu)
	bilibiliSlots, _ := files.PlatformCoverSlots(platform.Bilibili)
	return PlatformRules{Revision: platformRulesRevision, Platforms: []PlatformRule{
		{Platform: platform.Baidu, Name: "百家号", Enabled: true, TitleMaxLength: 50, DescriptionMaxLength: 50, LengthUnit: "unicode_code_points", StatementOptions: []string{"无需声明"}, PartitionOptions: []PartitionOption{}, VisibilityOptions: []string{"public"},
			Cover: cover("cover_file_id", baiduSlots[0], []string{"png", "jpeg", "webp"}), SecondaryCover: cover("portrait_cover_file_id", baiduSlots[1], []string{"png", "jpeg", "webp"}), Defaults: map[string]any{"declaration": "无需声明"}},
		{Platform: platform.Bilibili, Name: "B站", Enabled: true, TitleMaxLength: 80, DescriptionMaxLength: 2000, TagsMaxCount: 10, TagMaxLength: 20, LengthUnit: "utf16_code_units",
			StatementOptions: append([]string{}, bilibiliStatements...), PartitionOptions: bilibiliPartitions(), SourceMaxLength: 200, SourceRequiredStatement: "内容为转载", VisibilityOptions: []string{"public", "private"},
			Cover: cover("cover_file_id", bilibiliSlots[0], []string{"png", "jpeg"}), SecondaryCover: cover("space_cover_file_id", bilibiliSlots[1], []string{"png", "jpeg"}),
			Defaults: map[string]any{"visibility": "public", "statement": "内容无需标注"}},
	}}
}

func platformRule(p string) (PlatformRule, bool) {
	for _, rule := range GetPlatformRules().Platforms {
		if rule.Platform == p {
			return rule, true
		}
	}
	return PlatformRule{}, false
}

func platformEnabled(p string) bool {
	rule, ok := platformRule(p)
	return ok && rule.Enabled
}
