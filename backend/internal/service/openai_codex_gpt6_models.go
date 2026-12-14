package service

import (
	_ "embed"
	"encoding/json"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

// Sol/Luna source: docs/model-catalog-2026-09-23.json; model_messages from
// Codex 408a77dc1a1cf95413df26b5185623cf245161d7. GPT-6.1 Sol uses upstream's
// openai.CodexGPT61SolMetadata, verified unchanged against Codex dd90f160ed9b.
// This is model-list metadata only;
// it must not change the gateway's existing request instructions policy.
//
//go:embed openai_codex_gpt6_sol_luna_models.json
var gpt6SolLunaCodexModelsJSON []byte

var (
	gpt6SolLunaCodexModelsOnce sync.Once
	gpt6SolLunaCodexModels     map[string]configuredCodexModelDescriptor
)

func configuredGPT6StandardModelDescriptor(modelID string) (configuredCodexModelDescriptor, bool) {
	gpt6SolLunaCodexModelsOnce.Do(func() {
		if err := json.Unmarshal(gpt6SolLunaCodexModelsJSON, &gpt6SolLunaCodexModels); err != nil {
			panic(err)
		}
		var sol configuredCodexModelDescriptor
		if err := json.Unmarshal(openai.CodexGPT61SolMetadata, &sol); err != nil {
			panic(err)
		}
		sol.officialMetadata = openai.CodexGPT61SolMetadata
		// Match the generated-catalog default in upstream v0.2.16. This is
		// only a fallback; explicit account catalog metadata remains authoritative.
		sol.ContextWindow = 500_000
		gpt6SolLunaCodexModels[openai.GPT61SolModelID] = sol
		var terra configuredCodexModelDescriptor
		if err := json.Unmarshal(openai.CodexGPT61TerraMetadata, &terra); err != nil {
			panic(err)
		}
		terra.officialMetadata = openai.CodexGPT61TerraMetadata
		gpt6SolLunaCodexModels[openai.GPT61TerraModelID] = terra
		for modelID, raw := range map[string][]byte{
			openai.GPT62SolModelID:   openai.CodexGPT62SolMetadata,
			openai.GPT62AstraModelID: openai.CodexGPT62AstraMetadata,
			openai.GPT63AstraModelID: openai.CodexGPT63AstraMetadata,
		} {
			var model configuredCodexModelDescriptor
			if err := json.Unmarshal(raw, &model); err != nil {
				panic(err)
			}
			model.officialMetadata = raw
			gpt6SolLunaCodexModels[modelID] = model
		}
	})
	lookup := canonicalizeOpenAIModelAliasSpelling(modelID)
	if base := openai.GPT63ModelID(lookup); base != "" {
		lookup = base
	}
	descriptor, ok := gpt6SolLunaCodexModels[lookup]
	return descriptor, ok
}

// Keep the historical instruction/descriptor snapshots intact while matching
// Codex's 2026-12-11 picker order. This is only an offline default: live priority
// and explicit client model selections remain authoritative.
func withCurrentCodexGPT6Priority(descriptor configuredCodexModelDescriptor) configuredCodexModelDescriptor {
	switch canonicalizeOpenAIModelAliasSpelling(descriptor.Slug) {
	case openai.GPT63AstraModelID:
		descriptor.Priority = 1
	case openai.GPT62SolModelID:
		descriptor.Priority = 2
	case openai.GPT62AstraModelID:
		descriptor.Priority = 3
	case openai.GPT61TerraModelID:
		descriptor.Priority = 4
	case openai.GPT61SolModelID:
		descriptor.Priority = 5
	case openai.GPT6AstraModelID:
		descriptor.Priority = 6
	case openai.GPT6SolModelID:
		descriptor.Priority = 7
	case openai.GPT6LunaModelID:
		descriptor.Priority = 8
	}
	return descriptor
}
