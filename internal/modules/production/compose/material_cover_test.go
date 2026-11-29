package compose

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestNormalizeMaterialCover(t *testing.T) {
	var source bytes.Buffer
	if err := jpeg.Encode(&source, image.NewRGBA(image.Rect(0, 0, 96, 54)), nil); err != nil {
		t.Fatal(err)
	}
	data, err := normalizeMaterialCover(&source, int64(source.Len()))
	if err != nil {
		t.Fatal(err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 96 || config.Height != 54 {
		t.Fatalf("material cover format or dimensions changed: %+v, %v", config, err)
	}
	if _, err := normalizeMaterialCover(bytes.NewBufferString("<html>expired</html>"), -1); err == nil {
		t.Fatal("accepted a non-image response")
	}
	if _, err := normalizeMaterialCover(bytes.NewReader(nil), (8<<20)+1); err == nil {
		t.Fatal("accepted an oversized response")
	}
}

func TestDownloadMaterialCoverRejectsNonHTTPS(t *testing.T) {
	if _, err := DownloadMaterialCover(context.Background(), "http://127.0.0.1/cover.png"); err == nil {
		t.Fatal("accepted a non-HTTPS cover URL")
	}
}
