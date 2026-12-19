package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os/exec"
	"sync"
	"time"

	"github.com/HugoSmits86/nativewebp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type Frame struct {
	MS  int64
	PNG []byte
}

func frameTimes(raw json.RawMessage, durationMS int64) [3]int64 {
	var timeline struct {
		Segments []struct {
			Name            string
			Start, Duration float64
		}
	}
	_ = json.Unmarshal(raw, &timeline)
	var times [3]int64
	for _, segment := range timeline.Segments {
		at := func(fraction float64) int64 {
			return int64(math.Round((segment.Start + segment.Duration*fraction) * 1000))
		}
		switch segment.Name {
		case "source_before_ad":
			times[0] = at(.25)
		case "source_after_ad":
			times[1], times[2] = at(.3), at(.7)
		}
	}
	if times == [3]int64{} {
		return [3]int64{durationMS / 10, durationMS * 45 / 100, durationMS * 8 / 10}
	}
	return times
}
func ExtractFrames(ctx context.Context, binary string, output Output) ([3]Frame, error) {
	var frames [3]Frame
	var failures [3]error
	var wait sync.WaitGroup
	for index, at := range frameTimes(output.Timeline, output.DurationMS) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			frames[index].MS = at
			frames[index].PNG, failures[index] = extractFrame(ctx, binary, output.Path, at)
		}()
	}
	wait.Wait()
	return frames, errors.Join(failures[:]...)
}
func extractFrame(ctx context.Context, binary, video string, at int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, binary, "-v", "error", "-nostdin", "-xerror", "-protocol_whitelist", "file,pipe", "-ss", fmt.Sprintf("%.3f", float64(at)/1000), "-i", video, "-frames:v", "1", "-an", "-compression_level", "1", "-f", "image2pipe", "-c:v", "png", "pipe:1").Output()
	if err != nil {
		return nil, fmt.Errorf("extract output thumbnail: %w", err)
	}
	if len(data) == 0 || len(data) > 16<<20 {
		return nil, fmt.Errorf("invalid thumbnail size")
	}
	if _, err = png.DecodeConfig(bytes.NewReader(data)); err != nil {
		return nil, fmt.Errorf("invalid output thumbnail: %w", err)
	}
	return data, nil
}

// DownloadMaterialCover reads a bounded public image and normalizes it to PNG
// after checking its dimensions. The composition worker may fall back to the
// actual video frame if the source expired or returned a different MIME type.
func DownloadMaterialCover(ctx context.Context, address string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var cover []byte
	err := readPublicMedia(ctx, address, func(body io.Reader, length int64) error {
		var err error
		cover, err = normalizeMaterialCover(body, length)
		return err
	})
	return cover, err
}

func normalizeMaterialCover(body io.Reader, length int64) ([]byte, error) {
	const limit = 8 << 20
	if length > limit {
		return nil, fmt.Errorf("material cover exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > limit {
		return nil, fmt.Errorf("invalid material cover size")
	}
	dim, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || dim.Width <= 0 || dim.Height <= 0 || int64(dim.Width)*int64(dim.Height) > 12000000 {
		return nil, fmt.Errorf("invalid material cover dimensions")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	if buf.Len() > 16<<20 {
		return nil, fmt.Errorf("material cover exceeds normalized size limit")
	}
	return buf.Bytes(), nil
}

// DownloadMaterialCoverThumbnail downloads an external material cover and
// downscales it to a max-320px WebP thumbnail (~10-20KB) for fast, permanent
// list display. Never used as an HD publish/compose cover source.
func DownloadMaterialCoverThumbnail(ctx context.Context, address string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var thumb []byte
	err := readPublicMedia(ctx, address, func(body io.Reader, length int64) error {
		var err error
		thumb, err = normalizeMaterialCoverWebP(body, length, 320)
		return err
	})
	return thumb, err
}

func normalizeMaterialCoverWebP(body io.Reader, length int64, maxEdge int) ([]byte, error) {
	const limit = 8 << 20
	if length > limit {
		return nil, fmt.Errorf("material cover exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > limit {
		return nil, fmt.Errorf("invalid material cover size")
	}
	dim, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || dim.Width <= 0 || dim.Height <= 0 || int64(dim.Width)*int64(dim.Height) > 12000000 {
		return nil, fmt.Errorf("invalid material cover dimensions")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	if edge := max(bounds.Dx(), bounds.Dy()); edge > maxEdge {
		scaled := image.NewNRGBA(image.Rect(0, 0, max(1, bounds.Dx()*maxEdge/edge), max(1, bounds.Dy()*maxEdge/edge)))
		draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), src, bounds, draw.Src, nil)
		src = scaled
	}
	var buf bytes.Buffer
	if err := nativewebp.Encode(&buf, src, nil); err != nil {
		return nil, fmt.Errorf("encode material cover WebP: %w", err)
	}
	return buf.Bytes(), nil
}
