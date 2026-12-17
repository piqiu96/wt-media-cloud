package executor

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func seconds(value float64) string { return strconv.FormatFloat(value, 'f', 6, 64) }

func sourceCanvasSize(source MediaInput) (int, int) {
	width, height := source.DisplayWidth, source.DisplayHeight
	if width <= 0 || height <= 0 {
		width, height = float64(source.Width), float64(source.Height)
	}
	factor := min(1.0, 1920/max(width, height), 1080/min(width, height))
	return max(2, int(width*factor/2+1e-9)*2), max(2, int(height*factor/2+1e-9)*2)
}

func fitDisplaySize(media MediaInput, maxWidth, maxHeight int) (int, int) {
	dar := media.DisplayWidth / media.DisplayHeight
	if media.DisplayWidth <= 0 || media.DisplayHeight <= 0 {
		dar = float64(media.Width) / float64(media.Height)
	}
	w := max(2, int(math.Floor(min(float64(maxWidth), float64(maxHeight)*dar)/2+1e-9))*2)
	h := max(2, int(math.Floor(min(float64(maxHeight), float64(maxWidth)/dar)/2+1e-9))*2)
	return w, h
}

// Scale to the available area using the displayed aspect ratio. Clamp the
// smaller axis for very narrow inputs so yuv420p always has a usable size.
func fitDisplay(width, height int) string {
	return fmt.Sprintf("scale=w='max(2,trunc(min(%d,%d*dar)/2)*2)':h='max(2,trunc(min(%d,%d/dar)/2)*2)'", width, height, height, width)
}

func (p dynamicPlan) Compile(input RenderInput) (RenderResult, error) {
	var result RenderResult
	cfg, err := parseDynamicDefaults(input.Defaults)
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
	resources := []MediaInput{input.Source, ad, ending}
	for _, media := range resources {
		if media.Path == "" || media.Width < 2 || media.Height < 2 {
			return result, errors.New("resource has no usable video")
		}
	}
	videoStream := func(index int) string {
		return fmt.Sprintf("%d:V:0", index)
	}
	graph := []string{fmt.Sprintf("[%s]split=3[source_pre][source_ad][source_post]", videoStream(0))}
	if input.Source.HasAudio {
		graph = append(graph, "[0:a]asplit=2[source_pre_audio][source_post_audio]")
	}
	cfg.Width, cfg.Height = sourceCanvasSize(input.Source)
	cfg.Blur = min(cfg.Blur, min(cfg.Width, cfg.Height)/4)
	normalize := fmt.Sprintf("setsar=1,settb=AVTB,format=yuv420p")
	sourceFit := fmt.Sprintf("fps=%d,scale=%d:%d,%s", cfg.FPS, cfg.Width, cfg.Height, normalize)
	blurW := max(16, (cfg.Width/4)/2*2)
	blurH := max(16, (cfg.Height/4)/2*2)
	smallBlur := max(1, min(cfg.Blur/4, min(blurW, blurH)/4))
	background := fmt.Sprintf("fps=%d,scale=%d:%d:flags=bilinear,boxblur=%d:1,scale=%d:%d:flags=bilinear,%s,eq=brightness=%s",
		cfg.FPS, blurW, blurH, smallBlur, cfg.Width, cfg.Height, normalize, seconds(cfg.Brightness))
	audio := func(stream, label string, start, duration float64, fade bool) {
		chain := fmt.Sprintf("atrim=start=%s:duration=%s,asetpts=PTS-STARTPTS,aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,apad,atrim=duration=%s", seconds(start), seconds(duration), seconds(duration))
		if fade {
			chain += fmt.Sprintf(",afade=t=out:st=%s:d=%s", seconds(duration-cfg.TailFade), seconds(cfg.TailFade))
		}
		graph = append(graph, fmt.Sprintf("[%s]%s[%sa]", stream, chain, label))
	}
	silent := func(label string, duration float64) {
		graph = append(graph, fmt.Sprintf("anullsrc=r=48000:cl=stereo,atrim=duration=%s,asetpts=PTS-STARTPTS[%sa]", seconds(duration), label))
	}
	pip := func(source, foreground, label string, start, duration, ratio float64) {
		graph = append(graph, fmt.Sprintf("[%s]trim=start=%s:duration=%s,setpts=PTS-STARTPTS,%s[%sbg]", source, seconds(start), seconds(duration), background, label))
		width := int(float64(cfg.Width)*ratio) / 2 * 2
		height := cfg.Height - 4*cfg.ShadowBlur - 2*cfg.ShadowOffset
		fgW, fgH := fitDisplaySize(ad, max(2, width), max(2, height))
		graph = append(graph, fmt.Sprintf("[%s]trim=duration=%s,setpts=PTS-STARTPTS,fps=%d,scale=%d:%d,%s[%sfg]", foreground, seconds(duration), cfg.FPS, fgW, fgH, normalize, label))
		pad := cfg.ShadowBlur * 2
		frameDur := seconds(1.0 / float64(cfg.FPS))
		graph = append(graph, fmt.Sprintf("color=c=black@%s:s=%dx%d:r=%d:d=%s,format=rgba,pad=iw+%d:ih+%d:%d:%d:color=black@0,gblur=sigma=%d[%sshadow]",
			seconds(cfg.ShadowOpacity), fgW, fgH, cfg.FPS, frameDur, pad*2, pad*2, pad, pad, cfg.ShadowBlur, label))
		graph = append(graph, fmt.Sprintf("[%sbg][%sshadow]overlay=x=(W-w)/2:y=(H-h)/2+%d:eof_action=repeat[%sshaded]", label, label, cfg.ShadowOffset, label))
		graph = append(graph, fmt.Sprintf("[%sshaded][%sfg]overlay=x=(W-w)/2:y=(H-h)/2:shortest=1,format=yuv420p[%sv]", label, label, label))
	}
	normal := func(stream, label string, start, duration float64, fade bool) {
		trim := fmt.Sprintf("[%s]trim=start=%s:duration=%s,setpts=PTS-STARTPTS", stream, seconds(start), seconds(duration))
		chain := trim + "," + sourceFit
		if label == "tail" {
			chain = fmt.Sprintf("%s,fps=%d,%s,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,%s", trim, cfg.FPS, fitDisplay(cfg.Width, cfg.Height), cfg.Width, cfg.Height, normalize)
		}
		if fade {
			chain += fmt.Sprintf(",fade=t=out:st=%s:d=%s", seconds(duration-cfg.TailFade), seconds(cfg.TailFade))
		}
		graph = append(graph, chain+"["+label+"v]")
	}
	preIndex, postIndex, adIndex, tailIndex := 0, 2, 1, 2
	pre, post := timeline.Segments[preIndex], timeline.Segments[postIndex]
	normal("source_pre", "pre", p.Start, pre.Duration, false)
	pip("source_ad", videoStream(adIndex), "ad", p.Start+timeline.Insert, ad.Duration, p.AdWidth)
	normal("source_post", "post", p.Start+timeline.Insert, post.Duration, false)
	normal(videoStream(tailIndex), "tail", 0, ending.Duration, true)
	if ad.HasAudio {
		audio(fmt.Sprintf("%d:a", adIndex), "ad", 0, ad.Duration, false)
	} else {
		silent("ad", ad.Duration)
	}
	audio(fmt.Sprintf("%d:a", tailIndex), "tail", 0, ending.Duration, true)
	if input.Source.HasAudio {
		audio("source_pre_audio", "pre", p.Start, pre.Duration, false)
		audio("source_post_audio", "post", p.Start+timeline.Insert, post.Duration, false)
	} else {
		silent("pre", pre.Duration)
		silent("post", post.Duration)
	}
	labels := []string{"pre", "ad", "post", "tail"}
	videoLabel, audioLabel := labels[0]+"v", labels[0]+"a"
	if p.Transition == 0 {
		pairs := ""
		for _, label := range labels {
			pairs += "[" + label + "v][" + label + "a]"
		}
		graph = append(graph, pairs+fmt.Sprintf("concat=n=%d:v=1:a=1[outv][outa]", len(labels)))
		videoLabel, audioLabel = "outv", "outa"
	} else {
		for i := 1; i < len(labels); i++ {
			nextV, nextA := fmt.Sprintf("xfv%d", i), fmt.Sprintf("xfa%d", i)
			graph = append(graph, fmt.Sprintf("[%s][%sv]xfade=transition=fade:duration=%s:offset=%s[%s]", videoLabel, labels[i], seconds(p.Transition), seconds(timeline.Segments[i].Start), nextV))
			graph = append(graph, fmt.Sprintf("[%s][%sa]acrossfade=d=%s:c1=tri:c2=tri[%s]", audioLabel, labels[i], seconds(p.Transition), nextA))
			videoLabel, audioLabel = nextV, nextA
		}
	}
	arguments := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-protocol_whitelist", "file,pipe", "-i", input.Source.Path}
	arguments = append(arguments, "-i", ad.Path, "-i", ending.Path)
	result.Arguments = append(arguments, []string{"-filter_complex_threads", strconv.Itoa(cfg.FilterThreads), "-filter_complex", strings.Join(graph, ";"), "-map", "[" + videoLabel + "]", "-map", "[" + audioLabel + "]", "-t", seconds(timeline.Duration), "-c:v", "libx264", "-crf", strconv.Itoa(cfg.CRF), "-preset", cfg.Preset, "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", "-map_metadata", "-1", "-y", input.OutputPath}...)
	result.DurationMS = int64(math.Round(timeline.Duration * 1000))
	result.ToleranceMS = 100
	result.RequireAudio = true
	result.Timeline, _ = json.Marshal(timeline)
	return result, nil
}
