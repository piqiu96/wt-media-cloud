package graph

import (
	"strings"
	"testing"
)

func TestCanvas(t *testing.T) {
	for _, tc := range [][4]int{{3840, 2160, 1920, 1080}, {1080, 1920, 1080, 1920}, {721, 481, 720, 480}} {
		width, height := CanvasSize(MediaInput{Width: tc[0], Height: tc[1]})
		if width != tc[2] || height != tc[3] {
			t.Fatal(width, height)
		}
	}
	if !strings.Contains(FitContainPad(30, 1080, 1920), "pad=1080:1920") {
		t.Fatal("portrait pad")
	}
}
