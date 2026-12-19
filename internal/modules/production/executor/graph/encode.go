package graph

import (
	"strconv"
	"strings"
)

func seconds(value float64) string { return strconv.FormatFloat(value, 'f', 6, 64) }

type EncodeProfile struct {
	FPS           int    `json:"fps"`
	CRF           int    `json:"crf"`
	Preset        string `json:"preset"`
	FilterThreads int    `json:"filter_threads"`
}

func (cfg EncodeProfile) Arguments(paths []string, filters []string, videoLabel, audioLabel string, duration float64, output string) []string {
	arguments := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-protocol_whitelist", "file,pipe"}
	for _, path := range paths {
		arguments = append(arguments, "-i", path)
	}
	return append(arguments, []string{"-filter_complex_threads", strconv.Itoa(cfg.FilterThreads), "-filter_complex", strings.Join(filters, ";"), "-map", "[" + videoLabel + "]", "-map", "[" + audioLabel + "]", "-t", seconds(duration), "-c:v", "libx264", "-crf", strconv.Itoa(cfg.CRF), "-preset", cfg.Preset, "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", "-map_metadata", "-1", "-y", output}...)
}
