package executor

import "encoding/json"

// The worker owns downloads, leases and publication; templates declare inputs
// and compile their validated rendering and timeline through Plan.
type DefaultsValidator interface{ ValidateDefaults(json.RawMessage) error }
type ResourceRequest struct {
	FileID       int64  `json:"file_id,omitempty"`
	Name         string `json:"name"`
	URL          string `json:"url,omitempty"`
	PoolIndexKey string `json:"pool_index_key,omitempty"`
}
type MediaInput struct {
	Path     string  `json:"-"`
	Duration float64 `json:"duration"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	HasAudio bool    `json:"has_audio"`
	// Display dimensions are derived from the probe of the hashed input file.
	// Keep the existing execution-manifest representation for older templates.
	DisplayWidth  float64 `json:"-"`
	DisplayHeight float64 `json:"-"`
}
type RenderInput struct {
	Source     MediaInput
	Resources  map[string]MediaInput
	Defaults   json.RawMessage
	Seed       int64
	OutputPath string
}
type RenderResult struct {
	Arguments    []string
	DurationMS   int64
	Timeline     json.RawMessage
	ToleranceMS  int64
	RequireAudio bool
}
