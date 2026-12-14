package service

import (
	"encoding/json"
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

// Codex 0.177 selects Persistent locally but sends effort="disabled". That
// OAuth contract is not the public API's reasoning.experimental.persistent.
// Do not advertise this client preset on API-key routes or silently translate
// it into a different execution policy. Explicit public API bodies pass through.
func withoutCodexPersistentPreset(levels []configuredCodexReasoningLevel) []configuredCodexReasoningLevel {
	return slices.DeleteFunc(slices.Clone(levels), func(level configuredCodexReasoningLevel) bool {
		return level.Effort == "persistent"
	})
}

func restrictGPT63APIReasoningPresets(model map[string]json.RawMessage, target string) bool {
	if !openai.IsGPT63AstraModelSpelling(target) {
		return false
	}
	var levels []json.RawMessage
	if json.Unmarshal(model["supported_reasoning_levels"], &levels) != nil {
		return false
	}
	filtered := make([]json.RawMessage, 0, len(levels))
	for _, level := range levels {
		var preset struct {
			Effort string `json:"effort"`
		}
		if json.Unmarshal(level, &preset) == nil && preset.Effort == "persistent" {
			continue
		}
		filtered = append(filtered, level)
	}
	changed := len(filtered) != len(levels)
	if changed {
		model["supported_reasoning_levels"], _ = json.Marshal(filtered)
	}
	var defaultEffort string
	if json.Unmarshal(model["default_reasoning_level"], &defaultEffort) == nil && defaultEffort == "persistent" {
		model["default_reasoning_level"] = json.RawMessage("null")
		for _, level := range filtered {
			var preset struct {
				Effort string `json:"effort"`
			}
			if json.Unmarshal(level, &preset) == nil && preset.Effort != "" {
				model["default_reasoning_level"], _ = json.Marshal(preset.Effort)
				break
			}
		}
		changed = true
	}
	return changed
}
