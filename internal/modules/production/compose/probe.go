package compose

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/wt-media/wt-media-cloud/internal/infra/media"
)

// videoProbe is what the pipeline needs to know about one file: whether it has
// a video stream and how long it declares itself to be.
type videoProbe struct {
	durationMS                       int64
	videoDurationMS, audioDurationMS int64
	hasVideo                         bool
	hasAudio                         bool
	width                            int
	height                           int
	displayWidth, displayHeight      float64
}

// probeFile asks ffprobe about one file with fixed arguments. The report is
// JSON supplies duration, stream flags and the geometry used by the renderer.
func probeFile(ctx context.Context, ffprobePath, path string) (videoProbe, error) {
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, ffprobePath, "-v", "error", "-print_format", "json", "-show_format", "-show_streams", path)
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return videoProbe{}, fmt.Errorf("probe: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var report struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			CodecType   string `json:"codec_type"`
			Width       int    `json:"width"`
			Height      int    `json:"height"`
			Duration    string `json:"duration"`
			SAR         string `json:"sample_aspect_ratio"`
			Disposition struct {
				AttachedPicture int `json:"attached_pic"`
			} `json:"disposition"`
			SideData []media.RotationData `json:"side_data_list"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		return videoProbe{}, fmt.Errorf("probe: unreadable report: %w", err)
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(report.Format.Duration), 64)
	if err != nil {
		return videoProbe{}, fmt.Errorf("probe: no usable duration: %w", err)
	}
	if seconds <= 0 {
		return videoProbe{}, errors.New("probe: no usable duration")
	}
	probe := videoProbe{durationMS: int64(seconds*1000 + 0.5)}
	for _, stream := range report.Streams {
		if stream.CodecType == "video" {
			probe.hasVideo = true
			value, _ := strconv.ParseFloat(stream.Duration, 64)
			probe.videoDurationMS = int64(value*1000 + .5)
			probe.width, probe.height = stream.Width, stream.Height
			// Match the first non-cover video stream selected by FFmpeg in v2.
			if probe.displayWidth == 0 && stream.Disposition.AttachedPicture == 0 {
				probe.displayWidth, probe.displayHeight = media.DisplayDimensions(stream.Width, stream.Height, stream.SAR, stream.SideData)
			}
		} else if stream.CodecType == "audio" {
			probe.hasAudio = true
			value, _ := strconv.ParseFloat(stream.Duration, 64)
			probe.audioDurationMS = int64(value*1000 + .5)
		}
	}
	return probe, nil
}

func diagnosticTail(stderr string) []string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	safe := []string{}
	for _, line := range lines[max(0, len(lines)-5):] {
		message := "编码器返回错误（已隐藏参数）"
		for _, known := range []string{"Invalid data found when processing input", "Error initializing filter", "Invalid argument", "No space left on device", "Permission denied", "Conversion failed", "Error while decoding stream", "Cannot allocate memory", "Error opening input", "Error opening output", "No such file or directory"} {
			if strings.Contains(line, known) {
				message = known
				break
			}
		}
		if line != "" {
			safe = append(safe, message)
		}
	}
	return safe
}
func renderProgress(line string, durationMS int64) (int, bool) {
	raw, ok := strings.CutPrefix(line, "out_time_us=")
	if !ok || durationMS <= 0 {
		return 0, false
	}
	elapsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return 20 + int(65*min(max(float64(elapsed), 0), float64(durationMS)*1000)/(float64(durationMS)*1000)), true
}

func runRender(ctx context.Context, path string, args []string, durationMS int64, request Request) error {
	cmd := exec.CommandContext(ctx, path, append([]string{"-progress", "pipe:1", "-nostats"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		if percent, ok := renderProgress(scanner.Text(), durationMS); ok && request.Progress != nil {
			request.Progress(percent)
		}
	}
	if scanner.Err() != nil {
		_ = stdout.Close()
	}
	if err = cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		tail := diagnosticTail(stderr.String())
		if request.Failure != nil {
			request.Failure(tail)
		}
		return fmt.Errorf("ffmpeg encode: %w: %s", err, strings.Join(tail, "\n"))
	}
	return scanner.Err()
}

// runFFmpeg executes the executor's fixed command. stderr is captured because
// it is the only thing that says why an encode failed; it is reported with the
// error and never silently dropped.
func runFFmpeg(ctx context.Context, path string, arguments []string) error {
	var stderr bytes.Buffer
	command := exec.CommandContext(ctx, path, arguments...)
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("ffmpeg encode: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
