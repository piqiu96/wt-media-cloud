package media

import "testing"

func TestAspect(t *testing.T) {
	for _, tc := range []struct {
		width, height   int
		want            Aspect
		strategy, asset bool
	}{{4, 3, "landscape", true, true}, {3, 4, "portrait", true, true}, {3, 3, "square", false, true}, {0, 3, "", false, false}, {3, -1, "", false, false}} {
		if got := ClassifyAspect(tc.width, tc.height); got != tc.want || ValidStrategyAspect(got) != tc.strategy || ValidAssetAspect(got) != tc.asset {
			t.Fatal(tc, got)
		}
	}
	if ClassifyDisplayAspect(2.5, 3, 4, 3) != AspectPortrait || ClassifyDisplayAspect(0, 0, 4, 3) != AspectLandscape || ValidAssetAspect("any") {
		t.Fatal("display aspect")
	}
}

func TestDisplayDimensions(t *testing.T) {
	width, height := DisplayDimensions(720, 576, "16:15", []RotationData{{Rotation: -90}})
	if width != 576 || height != 768 {
		t.Fatalf("display size %v x %v", width, height)
	}
}
