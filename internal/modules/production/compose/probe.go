package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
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
			SideData []struct {
				Rotation int `json:"rotation"`
			} `json:"side_data_list"`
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
				probe.displayWidth, probe.displayHeight = float64(stream.Width), float64(stream.Height)
				numerator, denominator, _ := strings.Cut(stream.SAR, ":")
				n, _ := strconv.Atoi(numerator)
				d, _ := strconv.Atoi(denominator)
				if n > 0 && d > 0 {
					probe.displayWidth *= float64(n) / float64(d)
				}
				for _, data := range stream.SideData {
					if data.Rotation%180 == 90 || data.Rotation%180 == -90 {
						probe.displayWidth, probe.displayHeight = probe.displayHeight, probe.displayWidth
						break
					}
				}
			}
		} else if stream.CodecType == "audio" {
			probe.hasAudio = true
			value, _ := strconv.ParseFloat(stream.Duration, 64)
			probe.audioDurationMS = int64(value*1000 + .5)
		}
	}
	return probe, nil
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
