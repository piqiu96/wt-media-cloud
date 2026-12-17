package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type Info struct {
	DisplayWidth, DisplayHeight  float64
	Duration                     float64
	VideoDuration, AudioDuration float64
	Width, Height                int
	HasAudio                     bool
	Format, VideoCodec           string
}

// Probe runs the configured binary without a shell. It is shared by Cloud
// file intake and slice preparation; duration is optional for still images.
func ProbeFile(ctx context.Context, binary, filename string) (Info, error) {
	data, err := exec.CommandContext(ctx, binary, "-v", "error", "-protocol_whitelist", "file,pipe", "-show_format", "-show_streams", "-of", "json", filename).Output()
	if err != nil {
		return Info{}, fmt.Errorf("unreadable media: %w", err)
	}
	var report struct {
		Format struct {
			Duration string `json:"duration"`
			Name     string `json:"format_name"`
		} `json:"format"`
		Streams []struct {
			CodecType string         `json:"codec_type"`
			SAR       string         `json:"sample_aspect_ratio"`
			SideData  []RotationData `json:"side_data_list"`
			CodecName string         `json:"codec_name"`
			Width     int            `json:"width"`
			Height    int            `json:"height"`
			Duration  string         `json:"duration"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return Info{}, err
	}
	var info Info
	info.Duration, _ = strconv.ParseFloat(report.Format.Duration, 64)
	info.Format = report.Format.Name
	for _, stream := range report.Streams {
		if stream.CodecType == "video" && info.Width == 0 {
			info.Width, info.Height, info.VideoCodec = stream.Width, stream.Height, stream.CodecName
			info.DisplayWidth, info.DisplayHeight = DisplayDimensions(stream.Width, stream.Height, stream.SAR, stream.SideData)
			info.VideoDuration, _ = strconv.ParseFloat(stream.Duration, 64)
		}
		if stream.CodecType == "audio" {
			info.HasAudio = true
			if info.AudioDuration == 0 {
				info.AudioDuration, _ = strconv.ParseFloat(stream.Duration, 64)
			}
		}
	}
	if info.Width <= 0 || info.Height <= 0 {
		return Info{}, fmt.Errorf("media has no usable image/video stream")
	}
	return info, nil
}

type RotationData struct {
	Rotation int `json:"rotation"`
}

func DisplayDimensions(width, height int, sar string, sideData []RotationData) (float64, float64) {
	displayWidth, displayHeight := float64(width), float64(height)
	numerator, denominator, _ := strings.Cut(sar, ":")
	num, _ := strconv.Atoi(numerator)
	den, _ := strconv.Atoi(denominator)
	if num > 0 && den > 0 {
		displayWidth *= float64(num) / float64(den)
	}
	for _, data := range sideData {
		if data.Rotation%180 == 90 || data.Rotation%180 == -90 {
			return displayHeight, displayWidth
		}
	}
	return displayWidth, displayHeight
}
