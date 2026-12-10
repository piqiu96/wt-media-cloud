package interaction

import "testing"

func TestPrepareActions(t *testing.T) {
	valid := []Action{
		{Step: 1, Action: "first_comment", Params: &ActionParams{Content: "  第一条评论  "}},
		{Step: 2, Action: "like"},
		{Step: 3, Action: "pin", Params: &ActionParams{TargetFromStep: 1}},
	}
	if err := prepareActions("bilibili", valid); err != nil || valid[0].Params.Content != "第一条评论" {
		t.Fatalf("valid actions not normalized: %+v, %v", valid, err)
	}
	for name, actions := range map[string][]Action{
		"future target":          {{Step: 1, Action: "pin", Params: &ActionParams{TargetFromStep: 2}}, {Step: 2, Action: "first_comment", Params: &ActionParams{Content: "text"}}},
		"target without receipt": {{Step: 1, Action: "like"}, {Step: 2, Action: "pin", Params: &ActionParams{TargetFromStep: 1}}},
		"ambiguous target":       {{Step: 1, Action: "first_comment", Params: &ActionParams{Content: "text"}}, {Step: 2, Action: "pin", Params: &ActionParams{TargetFromStep: 1, TargetCommentID: "10"}}},
		"duplicate like":         {{Step: 1, Action: "like"}, {Step: 2, Action: "like"}},
		"step gap":               {{Step: 2, Action: "like"}},
		"empty reply":            {{Step: 1, Action: "reply", Params: &ActionParams{TargetCommentID: "13"}}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := prepareActions("bilibili", actions); err == nil {
				t.Fatal("accepted invalid action list")
			}
		})
	}
	if err := prepareActions("baidu", []Action{{Step: 1, Action: "favorite"}}); err == nil {
		t.Fatal("accepted unsupported Baidu favorite")
	}
	if err := prepareActions("baidu", []Action{{Step: 1, Action: "like"}}); err == nil {
		t.Fatal("accepted unsupported Baidu like")
	}
	if err := prepareActions("bilibili", []Action{{Step: 1, Action: "favorite"}}); err == nil {
		t.Fatal("accepted unsupported Bilibili favorite")
	}
	if err := prepareActions("xiaohongshu", []Action{{Step: 1, Action: "first_comment", Params: &ActionParams{Content: "hi"}}}); err == nil {
		t.Fatal("accepted unsupported platform xiaohongshu")
	}
}

func TestEffectiveStepInterval(t *testing.T) {
	task := Task{StepIntervalSeconds: 3}
	if got := effectiveStepInterval(task, TaskItem{}); got != 3 {
		t.Fatalf("expected task default step interval 3, got %d", got)
	}
	custom := uint(5)
	if got := effectiveStepInterval(task, TaskItem{StepIntervalSeconds: &custom}); got != 5 {
		t.Fatalf("expected item override step interval 5, got %d", got)
	}
}
