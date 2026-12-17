package adpip

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/executor/graph"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/infra/media"
)

func TestAdRealRender(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dir := t.TempDir()
	generate := func(name string, duration string, audio bool) graph.MediaInput {
		path := filepath.Join(dir, name+".mp4")
		dimensions := "320x180"
		if name == "portrait" {
			dimensions = "180x320"
		}
		args := []string{"-v", "error", "-f", "lavfi", "-i", "testsrc2=size=" + dimensions + ":rate=10"}
		if audio {
			args = append(args, "-f", "lavfi", "-i", "sine=frequency=660:sample_rate=48000")
		}
		args = append(args, "-t", duration, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", path)
		if out, e := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput(); e != nil {
			t.Fatalf("fixture %v %s", e, out)
		}
		info, e := media.ProbeFile(ctx, ffprobe, path)
		if e != nil {
			t.Fatal(e)
		}
		return graph.MediaInput{Path: path, Duration: info.Duration, Width: info.Width, Height: info.Height, HasAudio: info.HasAudio}
	}
	landscape, portrait, tail := generate("source", "16", true), generate("portrait", "16", true), generate("tail", "6", true)
	defaults := json.RawMessage(`{"fps":10,"crf":28,"preset":"ultrafast","blur":2,"brightness":-0.08,"shadow_blur":2,"shadow_opacity":0.35,"shadow_offset":2,"tail_seconds":6,"tail_fade":0.35,"ending_index_key":"ending/index.json","filter_threads":1}`)
	for _, audible := range []bool{true, false} {
		source := landscape
		if !audible {
			source = portrait
		}
		ad := generate("ad", "2", audible)
		for _, transition := range []string{"0", "0.2"} {
			raw := strings.ReplaceAll(string(adParams()), "\"transition_seconds\":0.2", "\"transition_seconds\":"+transition)
			raw = strings.ReplaceAll(raw, "\"ad_start_min_seconds\":10", "\"ad_start_min_seconds\":3")
			raw = strings.ReplaceAll(raw, "\"ad_start_max_seconds\":10", "\"ad_start_max_seconds\":3")
			plan, e := (Executor{}).ValidateParams(json.RawMessage(raw))
			if e != nil {
				t.Fatal(e)
			}
			output := filepath.Join(dir, "output.mp4")
			result, e := plan.Compile(graph.RenderInput{Source: source, Resources: map[string]graph.MediaInput{"ad": ad, "ending": tail}, Defaults: defaults, Seed: 42, OutputPath: output})
			if e != nil {
				t.Fatal(e)
			}
			if out, e := exec.CommandContext(ctx, ffmpeg, result.Arguments...).CombinedOutput(); e != nil {
				t.Fatalf("render audio=%v transition=%s %v %s", audible, transition, e, out)
			}
			info, e := media.ProbeFile(ctx, ffprobe, output)
			if e != nil {
				t.Fatal(e)
			}
			expected := float64(result.DurationMS) / 1000
			if !info.HasAudio || info.VideoDuration < expected-.11 || info.VideoDuration > expected+.11 {
				t.Fatalf("output %+v expected %g", info, expected)
			}
			if !audible {
				var timeline Timeline
				if e := json.Unmarshal(result.Timeline, &timeline); e != nil {
					t.Fatal(e)
				}
				offset := strconv.FormatFloat(timeline.AdStart+.5, 'f', 6, 64)
				pcm, e := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-ss", offset, "-i", output, "-t", "0.5", "-vn", "-ar", "8000", "-ac", "1", "-f", "s16le", "-").Output()
				if e != nil || len(pcm) == 0 {
					t.Fatalf("silent ad audio probe: %v", e)
				}
				for i := 0; i+1 < len(pcm); i += 2 {
					sample := int16(binary.LittleEndian.Uint16(pcm[i : i+2]))
					if sample < -2 || sample > 2 {
						t.Fatalf("source audio leaked into silent advertisement: %d", sample)
					}
				}
			}
			if out, e := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-xerror", "-i", output, "-f", "null", "-").CombinedOutput(); e != nil {
				t.Fatalf("decode %v %s", e, out)
			}
		}
	}
}
