package model

import (
	"encoding/json"
	"testing"
)

func TestPlatformScheduleWireRoundTrip(t *testing.T) {
	if !Status("scheduled").Valid() {
		t.Fatal("scheduled is missing from the task status filter")
	}
	for _, value := range []any{new(BatchCandidate), new(Task), new(ExecutionInput)} {
		if err := json.Unmarshal([]byte(`{"scheduled_publish_at":"2026-12-12T07:00:00Z"}`), value); err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if string(fields["scheduled_publish_at"]) != `"2026-12-12T07:00:00Z"` {
			t.Fatalf("%T dropped platform schedule: %s", value, raw)
		}
	}
}
