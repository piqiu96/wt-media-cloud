package adpip

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/executor/graph"
	"math"
	"math/rand"
	"strings"
)

const Schema = `{
  "type": "object",
  "properties": {
    "max_duration_seconds": {
      "type": "number",
      "minimum": 1,
      "title": "成片时长上限（秒）",
      "maximum_from_strategy": true,
      "editable": true,
      "description": "包含广告、片尾及转场重叠的成片时长上限。"
    },
    "ad_start_min_seconds": {
      "type": "number",
      "minimum": 0,
      "title": "广告出现最早秒数",
      "editable": false,
      "description": "广告在成片中出现的最早时间。"
    },
    "ad_start_max_seconds": {
      "type": "number",
      "minimum": 0,
      "title": "广告出现最晚秒数",
      "editable": false,
      "description": "广告在成片中出现的最晚时间。"
    },
    "ad_pip_width": {
      "type": "number",
      "minimum": 0.1,
      "maximum": 1,
      "title": "广告画中画宽度比例",
      "editable": false,
      "description": "广告前景相对于成片宽度的比例。"
    },
    "transition_seconds": {
      "type": "number",
      "minimum": 0,
      "maximum": 1,
      "title": "段落转场时长（秒）",
      "editable": false,
      "description": "相邻段落之间的淡入淡出重叠时长。"
    },
    "ad_video_file_id": {
      "type": "integer",
      "minimum": 1,
      "resource_type": "video",
      "title": "广告视频",
      "description": "从视频库选择广告视频，以前景画中画播放；无音轨时该段静音。",
      "editable": false
    }
  },
  "required": [
    "ad_video_file_id",
    "max_duration_seconds",
    "ad_start_min_seconds",
    "ad_start_max_seconds",
    "ad_pip_width",
    "transition_seconds"
  ],
  "additionalProperties": false,
  "description": "正片按素材画幅播放 → 广告画中画 → 从插入点继续正片 → 配乐片尾。广告以插入点起等长正片作模糊背景，仅播放广告声音；广告无音轨时该段静音。"
}`

type Executor struct{}

type Params struct {
	AdFileID    int64   `json:"ad_video_file_id"`
	MaxDuration float64 `json:"max_duration_seconds"`
	AdMin       float64 `json:"ad_start_min_seconds"`
	AdMax       float64 `json:"ad_start_max_seconds"`
	AdWidth     float64 `json:"ad_pip_width"`
	Transition  float64 `json:"transition_seconds"`
}
type Plan struct {
	Params
}
type Segment struct {
	Name        string  `json:"name"`
	Start       float64 `json:"start"`
	End         float64 `json:"end"`
	Duration    float64 `json:"duration"`
	SourceStart float64 `json:"source_start"`
	SourceEnd   float64 `json:"source_end"`
}
type Timeline struct {
	Duration    float64   `json:"duration"`
	AdStart     float64   `json:"ad_start"`
	Insert      float64   `json:"source_insert"`
	Transitions int       `json:"transitions"`
	Overlap     float64   `json:"overlap"`
	Segments    []Segment `json:"segments"`
}
type RenderConfig struct {
	graph.EncodeProfile
	graph.Shadow
	Blur           int     `json:"blur"`
	Brightness     float64 `json:"brightness"`
	TailSeconds    float64 `json:"tail_seconds"`
	TailFade       float64 `json:"tail_fade"`
	EndingIndexKey string  `json:"ending_index_key"`
}

func strictJSON(raw json.RawMessage, value any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return err
	}
	if d.More() {
		return errors.New("unexpected trailing JSON")
	}
	return nil
}
func (e Executor) ValidateParams(raw json.RawMessage) (graph.Plan, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, errors.New("dynamic template parameters must be an object")
	}
	var schema struct {
		Required []string `json:"required"`
	}
	schemaRaw := json.RawMessage(Schema)
	_ = json.Unmarshal(schemaRaw, &schema)
	for _, key := range schema.Required {
		if len(fields[key]) == 0 || bytes.Equal(fields[key], []byte("null")) {
			return nil, fmt.Errorf("missing parameter %s", key)
		}
	}
	var p Params
	if err := strictJSON(raw, &p); err != nil {
		return nil, err
	}
	for _, v := range []float64{p.MaxDuration, p.AdMin, p.AdMax, p.AdWidth, p.Transition} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, errors.New("non-finite template parameter")
		}
	}
	if p.MaxDuration < 1 || p.MaxDuration > 86400 || p.AdMin < 0 || p.AdMax < p.AdMin || p.AdMax >= p.MaxDuration || p.AdWidth < .1 || p.AdWidth > 1 || p.Transition < 0 || p.Transition > 1 {
		return nil, errors.New("invalid range in dynamic template parameters")
	}
	if p.AdFileID <= 0 {
		return nil, errors.New("invalid ad_video_file_id")
	}
	return Plan{Params: p}, nil
}
func parseRenderConfig(raw json.RawMessage) (RenderConfig, error) {
	var c RenderConfig
	if err := strictJSON(raw, &c); err != nil {
		return c, err
	}
	if c.FPS < 1 || c.FPS > 120 || c.CRF < 0 || c.CRF > 51 || c.Blur < 1 || c.ShadowBlur < 1 || c.ShadowOpacity < 0 || c.ShadowOpacity > 1 || c.ShadowOffset < 0 || c.Brightness > 0 || c.Brightness < -1 || c.TailSeconds <= 0 || c.TailFade <= 0 || c.TailFade >= c.TailSeconds || c.FilterThreads < 1 || c.EndingIndexKey == "" || strings.Contains(c.EndingIndexKey, "..") {
		return c, errors.New("invalid dynamic template render defaults")
	}
	switch c.Preset {
	case "ultrafast", "superfast", "veryfast", "faster", "fast", "medium", "slow", "slower", "veryslow":
	default:
		return c, errors.New("invalid H264 preset")
	}
	return c, nil
}
func (Executor) ValidateDefaults(raw json.RawMessage) error {
	_, err := parseRenderConfig(raw)
	return err
}
func (p Plan) Resources(raw json.RawMessage) ([]graph.ResourceRequest, error) {
	c, err := parseRenderConfig(raw)
	if err != nil {
		return nil, err
	}
	resources := []graph.ResourceRequest{{Name: "ad", FileID: p.AdFileID}, {Name: "ending", PoolIndexKey: c.EndingIndexKey}}
	return resources, nil
}
func (p Plan) Timeline(source, ad, tail float64, seed int64) (Timeline, error) {
	names := []string{"source_before_ad", "ad_pip", "source_after_ad", "ending"}
	t := Timeline{Overlap: p.Transition, Transitions: len(names) - 1}
	durations := []float64{source, ad, tail}
	for _, d := range durations {
		if d <= 0 || math.IsNaN(d) || math.IsInf(d, 0) {
			return t, errors.New("all video resources must have positive duration")
		}
	}
	budget := p.MaxDuration - ad - tail + float64(t.Transitions)*p.Transition
	main := math.Min(source, budget)
	t.AdStart = p.AdMin + rand.New(rand.NewSource(seed)).Float64()*(p.AdMax-p.AdMin)
	t.Insert = t.AdStart + p.Transition
	preOverlap := p.Transition
	if main <= 0 || t.Insert <= preOverlap || main-t.Insert <= 2*p.Transition {
		return t, errors.New("ad placement leaves an invalid source segment")
	}
	if t.Insert+ad > source+.001 {
		return t, errors.New("source cannot supply an equal-length dynamic background")
	}
	lengths := []float64{t.Insert, ad, main - t.Insert, tail}
	sourceStarts := []float64{0, t.Insert, t.Insert, 0}
	cursor := 0.0
	for i, d := range lengths {
		connections := 2
		if i == 0 || i == len(lengths)-1 {
			connections = 1
		}
		if d <= float64(connections)*p.Transition {
			return t, errors.New("segment is too short for transitions")
		}
		start := cursor
		if i > 0 {
			start -= p.Transition
		}
		cursor = start + d
		t.Segments = append(t.Segments, Segment{Name: names[i], Start: start, End: cursor, Duration: d, SourceStart: sourceStarts[i], SourceEnd: sourceStarts[i] + d})
	}
	t.Duration = cursor
	if t.Duration > p.MaxDuration+.001 {
		return t, errors.New("timeline exceeds output limit")
	}
	return t, nil
}
