package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

type AIPromptConfig struct {
	Publish     PublishPrompts
	ClawContent ClawContentPrompts
}

type PublishPrompts struct {
	BatchSplit  FixedPrompt       `toml:"publish_batch_split"`
	Copywriting CopywritingPrompt `toml:"publish_copywriting"`
}

type ClawContentPrompts struct {
	Keywords GuidedPrompt `toml:"crawl_keywords"`
	Plan     GuidedPrompt `toml:"crawl_plan"`
}

type FixedPrompt struct {
	Prompt string `toml:"prompt"`
}

type GuidedPrompt struct {
	Prompt string `toml:"prompt"`
	Guide  string `toml:"guide"`
}

type CopywritingPrompt struct {
	Prompt                 string      `toml:"prompt"`
	ReplicationBatchPrompt string      `toml:"replication_batch_prompt"`
	DefaultStyle           string      `toml:"default_style"`
	Styles                 []CopyStyle `toml:"styles"`
}

type CopyStyle struct {
	Key       string   `toml:"key" json:"key"`
	Label     string   `toml:"label" json:"label"`
	Guide     string   `toml:"guide" json:"guide"`
	Platforms []string `toml:"platforms" json:"-"`
}

func (c CopywritingPrompt) ForPlatform(platform string) (styles []CopyStyle, defaultStyle string) {
	for _, style := range c.Styles {
		if len(style.Platforms) == 0 {
			styles = append(styles, style)
		} else if slices.Contains(style.Platforms, platform) {
			styles = append(styles, style)
			if defaultStyle == "" {
				defaultStyle = style.Key
			}
		}
	}
	if defaultStyle == "" {
		defaultStyle = c.DefaultStyle
	}
	return styles, defaultStyle
}

func (c AIPromptConfig) Validate() error {
	copywriting := c.Publish.Copywriting
	for _, field := range []struct{ path, value string }{
		{"publish.toml: publish_batch_split.prompt", c.Publish.BatchSplit.Prompt},
		{"publish.toml: publish_copywriting.prompt", copywriting.Prompt},
		{"claw_content.toml: crawl_keywords.prompt", c.ClawContent.Keywords.Prompt},
		{"claw_content.toml: crawl_keywords.guide", c.ClawContent.Keywords.Guide},
		{"claw_content.toml: crawl_plan.prompt", c.ClawContent.Plan.Prompt},
		{"claw_content.toml: crawl_plan.guide", c.ClawContent.Plan.Guide},
	} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("ai_prompt/%s is required", field.path)
		}
	}
	seen := make(map[string]bool)
	var validDefault bool
	for index, style := range copywriting.Styles {
		if strings.TrimSpace(style.Key) == "" || strings.TrimSpace(style.Label) == "" ||
			strings.TrimSpace(style.Guide) == "" || utf8.RuneCountInString(style.Guide) > 500 || seen[style.Key] {
			return fmt.Errorf("ai_prompt/publish.toml: invalid publish_copywriting.styles[%d]", index)
		}
		seen[style.Key] = true
		validDefault = validDefault || style.Key == copywriting.DefaultStyle && len(style.Platforms) == 0
	}
	if !validDefault {
		return errors.New("ai_prompt/publish.toml: publish_copywriting.default_style must reference a common style")
	}
	return nil
}
