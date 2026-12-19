package adpip

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/executor/graph"
	"math"
)

func (p Plan) Compile(input graph.RenderInput) (graph.RenderResult, error) {
	var result graph.RenderResult
	cfg, err := parseRenderConfig(input.Defaults)
	if err != nil {
		return result, err
	}
	ad, ok := input.Resources["ad"]
	if !ok {
		return result, errors.New("ad resource is required")
	}
	ending, ok := input.Resources["ending"]
	if !ok {
		return result, errors.New("ending resource is required")
	}
	if !ending.HasAudio {
		return result, errors.New("ending must carry audio")
	}
	if math.Abs(ending.Duration-cfg.TailSeconds) > .15 {
		return result, errors.New("ending duration does not match the configured slice library")
	}
	timeline, err := p.Timeline(input.Source.Duration, ad.Duration, ending.Duration, input.Seed)
	if err != nil {
		return result, err
	}
	resources := []graph.MediaInput{input.Source, ad, ending}
	for _, media := range resources {
		if media.Path == "" || media.Width < 2 || media.Height < 2 {
			return result, errors.New("resource has no usable video")
		}
	}
	width, height := graph.CanvasSize(input.Source)
	filters := []string{"[0:V:0]split=3[source_pre][source_ad][source_post]"}
	preAudio, postAudio, adAudio := "", "", ""
	if input.Source.HasAudio {
		filters = append(filters, "[0:a]asplit=2[source_pre_audio][source_post_audio]")
		preAudio, postAudio = "source_pre_audio", "source_post_audio"
	}
	if ad.HasAudio {
		adAudio = "1:a"
	}
	pre, post := timeline.Segments[0], timeline.Segments[2]
	fit := graph.FitExactScale(cfg.FPS, width, height)
	filters = append(filters, fmt.Sprintf("[source_pre]trim=start=0:duration=%.6f,setpts=PTS-STARTPTS,%s[prev]", pre.Duration, fit))
	background := graph.FitBlurFill(cfg.FPS, width, height, cfg.Blur, cfg.Brightness)
	filters = graph.AddPIPOverlay(filters, "source_ad", "1:V:0", "ad", timeline.Insert, ad.Duration, p.AdWidth, ad, width, height, cfg.FPS, background, cfg.Shadow)
	filters = append(filters, fmt.Sprintf("[source_post]trim=start=%.6f:duration=%.6f,setpts=PTS-STARTPTS,%s[postv]", timeline.Insert, post.Duration, fit), fmt.Sprintf("[2:V:0]trim=duration=%.6f,setpts=PTS-STARTPTS,%s,fade=t=out:st=%.6f:d=%.6f[tailv]", ending.Duration, graph.FitContainPad(cfg.FPS, width, height), ending.Duration-cfg.TailFade, cfg.TailFade))
	filters = graph.AddAudioSegment(filters, preAudio, "pre", 0, pre.Duration, 0)
	filters = graph.AddAudioSegment(filters, adAudio, "ad", 0, ad.Duration, 0)
	filters = graph.AddAudioSegment(filters, postAudio, "post", timeline.Insert, post.Duration, 0)
	filters = graph.AddAudioSegment(filters, "2:a", "tail", 0, ending.Duration, cfg.TailFade)
	starts := make([]float64, len(timeline.Segments))
	for index, segment := range timeline.Segments {
		starts[index] = segment.Start
	}
	filters, video, audio := graph.Assemble(filters, []string{"pre", "ad", "post", "tail"}, p.Transition, starts)
	result.Arguments = cfg.Arguments([]string{input.Source.Path, ad.Path, ending.Path}, filters, video, audio, timeline.Duration, input.OutputPath)
	result.DurationMS = int64(math.Round(timeline.Duration * 1000))
	result.ToleranceMS = 100
	result.RequireAudio = true
	result.Timeline, _ = json.Marshal(timeline)
	return result, nil
}
