package compose

import (
	"bytes"
	"context"
	"image/png"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExtractThumbnailUsesActualOutputFrame(t *testing.T) {
	binary, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("requires ffmpeg")
	}
	video := filepath.Join(t.TempDir(), "final.mp4")
	ctx := context.Background()
	if out, err := exec.CommandContext(ctx, binary, "-v", "error", "-nostdin", "-f", "lavfi", "-i", "color=c=red:s=64x48:d=0.2", "-c:v", "mpeg4", video).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %s %v", out, err)
	}
	data, err := extractFrame(ctx, binary, video, 40)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(32, 24).RGBA()
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 48 || r < 60000 || g > 5000 || b > 5000 {
		t.Fatalf("not the actual frame: %v %d %d %d", img.Bounds(), r, g, b)
	}
	if _, err = extractFrame(ctx, binary, filepath.Join(t.TempDir(), "missing.mp4"), 0); err == nil {
		t.Fatal("missing output produced an image")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = extractFrame(cancelled, binary, video, 0); err == nil {
		t.Fatal("cancelled extraction succeeded")
	}
}

func TestFrameTimes(t *testing.T) {
	raw := []byte(`{"segments":[{"name":"source_before_ad","start":0,"duration":12},{"name":"source_after_ad","start":42,"duration":100}]}`)
	if got := frameTimes(raw, 180000); got != [3]int64{3000, 72000, 112000} {
		t.Fatal(got)
	}
	if got := frameTimes(nil, 100000); got != [3]int64{10000, 45000, 80000} {
		t.Fatal(got)
	}
}

func TestFrameTimesWithoutSourceSegments(t *testing.T) {
	raw := []byte(`{"segments":[{"name":"ending","start":174,"duration":6}]}`)
	if got := frameTimes(raw, 180000); got != [3]int64{18000, 81000, 144000} {
		t.Fatal(got)
	}
}
