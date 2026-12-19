package graph

import (
	"fmt"
	"math"
)

func CanvasSize(source MediaInput) (int, int) {
	width, height := source.DisplayWidth, source.DisplayHeight
	if width <= 0 || height <= 0 {
		width, height = float64(source.Width), float64(source.Height)
	}
	factor := min(1.0, 1920/max(width, height), 1080/min(width, height))
	return max(2, int(width*factor/2+1e-9)*2), max(2, int(height*factor/2+1e-9)*2)
}

func fitDisplaySize(media MediaInput, maxWidth, maxHeight int) (int, int) {
	dar := media.DisplayWidth / media.DisplayHeight
	if media.DisplayWidth <= 0 || media.DisplayHeight <= 0 {
		dar = float64(media.Width) / float64(media.Height)
	}
	w := max(2, int(math.Floor(min(float64(maxWidth), float64(maxHeight)*dar)/2+1e-9))*2)
	h := max(2, int(math.Floor(min(float64(maxHeight), float64(maxWidth)/dar)/2+1e-9))*2)
	return w, h
}

const normalize = "setsar=1,settb=AVTB,format=yuv420p"

func FitExactScale(fps, width, height int) string {
	return fmt.Sprintf("fps=%d,scale=%d:%d,%s", fps, width, height, normalize)
}
func FitContainPad(fps, width, height int) string {
	fit := fmt.Sprintf("scale=w='max(2,trunc(min(%d,%d*dar)/2)*2)':h='max(2,trunc(min(%d,%d/dar)/2)*2)'", width, height, height, width)
	return fmt.Sprintf("fps=%d,%s,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,%s", fps, fit, width, height, normalize)
}

func FitBlurFill(fps, width, height, blur int, brightness float64) string {
	blurW := max(16, (width/4)/2*2)
	blurH := max(16, (height/4)/2*2)
	smallBlur := max(1, min(blur/4, min(blurW, blurH)/4))
	return fmt.Sprintf("fps=%d,scale=%d:%d:flags=bilinear,boxblur=%d:1,scale=%d:%d:flags=bilinear,%s,eq=brightness=%s",
		fps, blurW, blurH, smallBlur, width, height, normalize, seconds(brightness))
}
