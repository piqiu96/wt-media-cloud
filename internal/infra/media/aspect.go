package media

type Aspect string

const (
	AspectLandscape Aspect = "landscape"
	AspectPortrait  Aspect = "portrait"
	AspectSquare    Aspect = "square"
)

func ClassifyAspect(width, height int) Aspect { return classify(float64(width), float64(height)) }
func classify(width, height float64) Aspect {
	switch {
	case width <= 0 || height <= 0:
		return ""
	case width > height:
		return AspectLandscape
	case height > width:
		return AspectPortrait
	default:
		return AspectSquare
	}
}
func ClassifyDisplayAspect(displayW, displayH float64, rawW, rawH int) Aspect {
	if displayW <= 0 || displayH <= 0 {
		return ClassifyAspect(rawW, rawH)
	}
	return classify(displayW, displayH)
}
func ValidStrategyAspect(value Aspect) bool {
	return value == AspectLandscape || value == AspectPortrait
}
func ValidAssetAspect(value Aspect) bool { return ValidStrategyAspect(value) || value == AspectSquare }
