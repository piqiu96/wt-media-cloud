package compose

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/wt-media/wt-media-cloud/internal/modules/production/executor"
)

func TestAdTemplateUsesSourceCanvas(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg unavailable")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	dir := t.TempDir()
	encode := func(name, source, duration string, audio bool) string {
		t.Helper()
		path := filepath.Join(dir, name+".mp4")
		args := []string{"-v", "error", "-f", "lavfi", "-i", source}
		if audio {
			args = append(args, "-f", "lavfi", "-i", "sine=frequency=660:sample_rate=48000")
		}
		args = append(args, "-t", duration, "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", path)
		if err := runFFmpeg(ctx, ffmpeg, args); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ad := encode("ad", "color=red:size=320x180:rate=10", "2", false)
	ending := encode("ending", "color=green:size=320x180:rate=10", "6", true)
	workspace, err := NewWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := executor.NewRegistry(executor.DeployedDefinitions()...)
	if err != nil {
		t.Fatal(err)
	}
	runner := Runner{FFmpegPath: ffmpeg, FFprobePath: ffprobe, Registry: registry}
	for _, tc := range []struct {
		name, size, sar string
		rotate          bool
		version         uint32
		width, height   int
	}{
		{"landscape", "320x180", "1", false, 2, 320, 180},
		{"portrait", "180x320", "1", false, 2, 180, 320},
		{"square", "240x240", "1", false, 2, 240, 240},
		{"nonstandard", "290x200", "1", false, 2, 290, 200},
		{"rotated", "320x180", "1", true, 2, 180, 320},
		{"anamorphic", "240x180", "4/3", false, 2, 320, 180},
		{"short-edge-limit", "1440x1200", "1", false, 2, 1296, 1080},
		{"long-edge-limit", "2048x768", "1", false, 2, 1920, 720},
		{"legacy", "180x320", "1", false, 1, 320, 180},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := encode(tc.name, "color=blue:size="+tc.size+":rate=10,drawbox=color=cyan:t=fill:enable='gte(t,3.5)',setsar="+tc.sar, "8", true)
			if tc.rotate {
				rotated := filepath.Join(dir, "rotation.mp4")
				if err := runFFmpeg(ctx, ffmpeg, []string{"-v", "error", "-display_rotation:v:0", "90", "-i", source, "-map", "0", "-c", "copy", rotated}); err != nil {
					t.Fatal(err)
				}
				source = rotated
			}
			run, err := workspace.NewRun("run-" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			result, err := runner.Run(ctx, run, Request{
				TemplateCode: "ad_pip_ending", TemplateVersion: tc.version, InputPath: source,
				Resources: map[string]string{"ad": ad, "ending": ending}, Seed: 42,
				Params:   json.RawMessage(`{"ad_video_url":"https://example.com/ad.mp4","start_seconds":0,"end_seconds":0,"max_duration_seconds":30,"ad_start_min_seconds":3,"ad_start_max_seconds":3,"ad_pip_width":0.5,"transition_seconds":0.2}`),
				Defaults: json.RawMessage(`{"width":320,"height":180,"fps":10,"crf":28,"preset":"ultrafast","blur":2,"brightness":-0.08,"shadow_blur":2,"shadow_opacity":0.35,"shadow_offset":2,"tail_seconds":6,"tail_fade":0.35,"ending_index_key":"ending/index.json","filter_threads":1}`),
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.Width != tc.width || result.Height != tc.height {
				t.Fatalf("rendered %dx%d, want %dx%d", result.Width, result.Height, tc.width, tc.height)
			}
			info, err := probeFile(ctx, ffprobe, result.Path)
			if err != nil {
				t.Fatal(err)
			}
			if info.displayWidth != float64(tc.width) || info.displayHeight != float64(tc.height) {
				t.Fatalf("output has non-square pixels or residual rotation: %+v", info)
			}
			if tc.version == 1 {
				return
			}
			pixel := func(at, crop string) []byte {
				t.Helper()
				cmd := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-ss", at, "-i", result.Path, "-frames:v", "1", "-vf", "crop=2:2:"+crop, "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
				p, err := cmd.Output()
				if err != nil || len(p) != 12 {
					t.Fatalf("sample at %s (%s): %x %v", at, crop, p, err)
				}
				return p[:3]
			}
			for _, at := range []string{"1.0", "5.0"} {
				if p := pixel(at, "0:0"); p[0] > 25 || p[1] > 25 || p[2] < 220 {
					t.Errorf("original blue source at %s has padding or wrong timestamp: %v", at, p)
				}
			}
			if p := pixel("4.2", "0:0"); p[0] > 25 || p[1] < 180 || p[2] < 180 {
				t.Errorf("advertisement background should show the moving source at the insertion point: %v", p)
			}
			if p := pixel("4.2", "(iw-ow)/2:(ih-oh)/2"); p[0] < 220 || p[1] > 25 || p[2] > 25 {
				t.Errorf("advertisement foreground should remain centered: %v", p)
			}
			if p := pixel("11.0", "(iw-ow)/2:(ih-oh)/2"); p[0] > 25 || p[1] < 100 || p[2] > 25 {
				t.Errorf("ending should still play inside the source canvas: %v", p)
			}
		})
	}
}
