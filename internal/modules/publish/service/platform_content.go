package service

import (
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/wt-media/wt-media-cloud/internal/modules/publish/model"
	"github.com/wt-media/wt-media-cloud/internal/shared/platform"
)

const (
	baiduTopicsMaxLength        = 200
	bilibiliPartitionNameMaxLen = 100
)

// platformTextLength measures text length using the unit declared in PlatformRule.
// Bilibili's upload text inputs enforce JavaScript/HTML UTF-16 lengths;
// Baidu uses Unicode code points.
func platformTextLength(p, value string) int {
	if rule, ok := platformRule(p); ok && rule.LengthUnit == "utf16_code_units" {
		return len(utf16.Encode([]rune(value)))
	}
	return utf8.RuneCountInString(value)
}

func contentValidFor(p string, c model.Content) bool {
	if !validCrops(p, c) {
		return false
	}
	rule, ok := platformRule(p)
	if !ok || !rule.Enabled {
		return false
	}
	switch p {
	case platform.Baidu:
		return c.Title == "" && c.Bilibili == nil && c.SpaceCoverFileID == 0 && c.SpaceCoverRender == nil &&
			strings.TrimSpace(c.Description) != "" && publicationTextLength(c.Description, c.Topics) <= rule.DescriptionMaxLength &&
			(c.CoverFileID > 0 || c.CoverCrop != nil) && (c.PortraitCoverFileID > 0 || c.PortraitCoverCrop != nil) && slices.Contains(rule.StatementOptions, c.Declaration) &&
			utf8.RuneCountInString(c.Topics) <= baiduTopicsMaxLength && c.Confirmed
	case platform.Bilibili:
		if c.Bilibili == nil || !c.Confirmed || c.CoverFileID <= 0 && c.CoverCrop == nil || c.SpaceCoverFileID <= 0 && c.SpaceCoverCrop == nil || c.PortraitCoverFileID != 0 || c.PortraitCoverRender != nil ||
			c.Topics != "" || c.Declaration != "" || strings.TrimSpace(c.Title) == "" || strings.ContainsAny(c.Title, "\r\n") ||
			platformTextLength(p, c.Title) > rule.TitleMaxLength || platformTextLength(p, c.Description) > rule.DescriptionMaxLength {
			return false
		}
		b := c.Bilibili
		if b.PartitionID <= 0 || strings.TrimSpace(b.PartitionName) == "" || utf8.RuneCountInString(b.PartitionName) > bilibiliPartitionNameMaxLen ||
			len(b.Tags) < 1 || len(b.Tags) > rule.TagsMaxCount || !slices.Contains(rule.VisibilityOptions, b.Visibility) {
			return false
		}
		seen := map[string]bool{}
		for _, tag := range b.Tags {
			if tag == "" || strings.TrimSpace(tag) != tag || strings.ContainsAny(tag, ",，\r\n") || platformTextLength(p, tag) > rule.TagMaxLength || seen[tag] {
				return false
			}
			seen[tag] = true
		}
		if !slices.Contains(rule.StatementOptions, b.Statement) {
			return false
		}
		if platformTextLength(p, b.Source) > rule.SourceMaxLength {
			return false
		}
		if b.Statement == rule.SourceRequiredStatement {
			return strings.TrimSpace(b.Source) != "" && !b.RightsReserved
		}
		return b.Source == ""
	default:
		return false
	}
}
