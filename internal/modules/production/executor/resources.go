package executor

import (
	"encoding/json"
	"github.com/wt-media/wt-media-cloud/internal/modules/production/executor/graph"
)

// The worker owns downloads, leases and publication; templates declare inputs
// and compile their validated rendering and timeline through Plan.
type DefaultsValidator interface{ ValidateDefaults(json.RawMessage) error }
type Plan = graph.Plan
type ResourceRequest = graph.ResourceRequest
type MediaInput = graph.MediaInput
type RenderInput = graph.RenderInput
type RenderResult = graph.RenderResult
