package interaction

import (
	"encoding/json"
	"testing"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/wt-media/wt-media-cloud/internal/shared/api"
)

func TestTemplateRoutesRequireUserSession(t *testing.T) {
	h := server.New()
	RegisterTemplateRoutes(h)
	for _, route := range []struct{ method, path string }{
		{"GET", "/api/v1/comment-template"},
		{"POST", "/api/v1/comment-template"},
		{"PUT", "/api/v1/comment-template/42"},
		{"DELETE", "/api/v1/comment-template/42"},
		{"POST", "/api/v1/comment-template/42/copy-to-personal"},
	} {
		t.Run(route.method+route.path, func(t *testing.T) {
			res := ut.PerformRequest(h.Engine, route.method, route.path, nil).Result()
			var envelope api.ApiResponse
			if err := json.Unmarshal(res.Body(), &envelope); err != nil || res.StatusCode() != 401 || envelope.ErrCode == 0 {
				t.Fatalf("expected 401 Cloud envelope, got %d %s (%v)", res.StatusCode(), res.Body(), err)
			}
		})
	}
}

func TestTemplateRevisionAndPayloadValidation(t *testing.T) {
	for _, value := range []string{"", "0", "01", "-1", "+1", "1e2", "18446744073709551616"} {
		if _, err := parseTemplateDecimal(value, false); err == nil {
			t.Errorf("accepted invalid revision %q", value)
		}
	}
	if got, err := parseTemplateDecimal("18446744073709551615", false); err != nil || got != ^uint64(0) {
		t.Fatalf("maximum unsigned revision: %d, %v", got, err)
	}
	for _, input := range []string{
		`null`, `[]`, `{} {}`, `{"enabled":null}`, `{"revision":1}`, `{"owner_id":"1"}`, `{"team_id":"1"}`,
	} {
		var in updateTemplateInput
		if err := decodeTemplateInput([]byte(input), &in); err == nil {
			t.Errorf("accepted invalid update %s", input)
		}
	}
	var in updateTemplateInput
	if err := decodeTemplateInput([]byte(`{"revision":"9007199254740993","enabled":false,"platform":"bilibili"}`), &in); err != nil || in.Revision != "9007199254740993" || in.Enabled == nil || *in.Enabled || in.Platform == nil || *in.Platform != "bilibili" {
		t.Fatalf("failed to decode typed revision, platform and disabled value: %+v, %v", in, err)
	}
	for _, platform := range []string{"", "baidu", "bilibili"} {
		if !validTemplatePlatform(platform) {
			t.Errorf("rejected valid template platform %q", platform)
		}
	}
	for _, platform := range []string{"douyin", "xiaohongshu", "all"} {
		if validTemplatePlatform(platform) {
			t.Errorf("accepted invalid template platform %q", platform)
		}
	}
}
