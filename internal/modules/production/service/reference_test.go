package service

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/wt-media/wt-media-cloud/internal/modules/production/model"
)

func TestVideoIDsBySchema(t *testing.T) {
	schema := json.RawMessage(`{"properties":{
		"ad":{"resource_type":"video"},"ending":{"resource_type":"video"},
		"cover":{"resource_type":"image"},"link":{"format":"uri"}
	}}`)
	groups := []model.ComposeOutputSetting{
		{Params: map[string]any{"ad": 25, "ending": 31, "cover": 41, "link": "https://example.org"}},
		{Params: map[string]any{"ad": float64(31), "ending": 39}},
	}
	ids, err := videoIDs(schema, groups)
	slices.Sort(ids)
	if err != nil || !slices.Equal(ids, []int64{25, 31, 39}) {
		t.Fatalf("videoIDs = %v, %v", ids, err)
	}
	for _, invalid := range []any{nil, -1, 0, 1.2, "25", true} {
		groups[1].Params["ending"] = invalid
		if _, err := videoIDs(schema, groups); !errors.Is(err, ErrStrategyInvalid) {
			t.Errorf("expected invalid strategy for %v, got %v", invalid, err)
		}
	}
}
