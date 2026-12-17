package graph

import "fmt"

type Shadow struct {
	ShadowBlur    int     `json:"shadow_blur"`
	ShadowOpacity float64 `json:"shadow_opacity"`
	ShadowOffset  int     `json:"shadow_offset"`
}

func AddAudioSegment(graph []string, stream, label string, start, duration, fade float64) []string {
	if stream == "" {
		return append(graph, fmt.Sprintf("anullsrc=r=48000:cl=stereo,atrim=duration=%s,asetpts=PTS-STARTPTS[%sa]", seconds(duration), label))
	}
	chain := fmt.Sprintf("atrim=start=%s:duration=%s,asetpts=PTS-STARTPTS,aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,apad,atrim=duration=%s", seconds(start), seconds(duration), seconds(duration))
	if fade > 0 {
		chain += fmt.Sprintf(",afade=t=out:st=%s:d=%s", seconds(duration-fade), seconds(fade))
	}
	return append(graph, fmt.Sprintf("[%s]%s[%sa]", stream, chain, label))
}
func AddPIPOverlay(graph []string, source, foreground, label string, start, duration, ratio float64, ad MediaInput, canvasW, canvasH, fps int, background string, cfg Shadow) []string {
	graph = append(graph, fmt.Sprintf("[%s]trim=start=%s:duration=%s,setpts=PTS-STARTPTS,%s[%sbg]", source, seconds(start), seconds(duration), background, label))
	width := int(float64(canvasW)*ratio) / 2 * 2
	height := canvasH - 4*cfg.ShadowBlur - 2*cfg.ShadowOffset
	fgW, fgH := fitDisplaySize(ad, max(2, width), max(2, height))
	graph = append(graph, fmt.Sprintf("[%s]trim=duration=%s,setpts=PTS-STARTPTS,fps=%d,scale=%d:%d,%s[%sfg]", foreground, seconds(duration), fps, fgW, fgH, normalize, label))
	pad := cfg.ShadowBlur * 2
	frameDur := seconds(1.0 / float64(fps))
	graph = append(graph, fmt.Sprintf("color=c=black@%s:s=%dx%d:r=%d:d=%s,format=rgba,pad=iw+%d:ih+%d:%d:%d:color=black@0,gblur=sigma=%d[%sshadow]",
		seconds(cfg.ShadowOpacity), fgW, fgH, fps, frameDur, pad*2, pad*2, pad, pad, cfg.ShadowBlur, label))
	graph = append(graph, fmt.Sprintf("[%sbg][%sshadow]overlay=x=(W-w)/2:y=(H-h)/2+%d:eof_action=repeat[%sshaded]", label, label, cfg.ShadowOffset, label))
	graph = append(graph, fmt.Sprintf("[%sshaded][%sfg]overlay=x=(W-w)/2:y=(H-h)/2:shortest=1,format=yuv420p[%sv]", label, label, label))
	return graph
}
func Assemble(graph, labels []string, transition float64, starts []float64) ([]string, string, string) {
	videoLabel, audioLabel := labels[0]+"v", labels[0]+"a"
	if transition == 0 {
		pairs := ""
		for _, label := range labels {
			pairs += "[" + label + "v][" + label + "a]"
		}
		graph = append(graph, pairs+fmt.Sprintf("concat=n=%d:v=1:a=1[outv][outa]", len(labels)))
		videoLabel, audioLabel = "outv", "outa"
	} else {
		for i := 1; i < len(labels); i++ {
			nextV, nextA := fmt.Sprintf("xfv%d", i), fmt.Sprintf("xfa%d", i)
			graph = append(graph, fmt.Sprintf("[%s][%sv]xfade=transition=fade:duration=%s:offset=%s[%s]", videoLabel, labels[i], seconds(transition), seconds(starts[i]), nextV))
			graph = append(graph, fmt.Sprintf("[%s][%sa]acrossfade=d=%s:c1=tri:c2=tri[%s]", audioLabel, labels[i], seconds(transition), nextA))
			videoLabel, audioLabel = nextV, nextA
		}
	}
	return graph, videoLabel, audioLabel
}
