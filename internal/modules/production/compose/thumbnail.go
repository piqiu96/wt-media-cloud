package compose

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"os/exec"
	"time"

	_ "golang.org/x/image/webp"
)

// ExtractThumbnail reads the first decoded frame of the verified final video.
// It never substitutes a source-material image or a sample asset.
func ExtractThumbnail(ctx context.Context, binary, video string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, binary, "-v", "error", "-nostdin", "-xerror", "-protocol_whitelist", "file,pipe", "-i", video, "-frames:v", "1", "-an", "-threads", "1", "-f", "image2pipe", "-c:v", "png", "pipe:1").Output()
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
