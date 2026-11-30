package service

import (
	"encoding/json"
	"strings"
	"unicode"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// Configuration only; OAuth/Spark/official API eligibility is enforced when
// interpreting the declaration, never overridden by an extra field.
func validateCodexImageInputExtra(extra map[string]any) error {
	value, exists := extra[ImageInputModelsExtraKey]
	if !exists || value == nil {
		return nil
	}
	values, ok := value.([]any)
	if !ok || len(values) > 500 {
		return infraerrors.BadRequest("INVALID_IMAGE_INPUT_MODELS", "image_input_models must be an array of at most 500 model IDs")
	}
	for _, value := range values {
		model, ok := value.(string)
		if !ok || len(model) == 0 || len(model) > 256 || strings.TrimSpace(model) != model || strings.IndexFunc(model, unicode.IsControl) >= 0 {
			return infraerrors.BadRequest("INVALID_IMAGE_INPUT_MODELS", "image_input_models entries must be nonempty model IDs of at most 256 bytes")
		}
	}
	return nil
}

// Explicit compatible-host declarations override image denial only. Audio,
// tool capabilities and high-resolution image detail remain independent.
func applyManualCodexImageInput(body []byte, account *Account) ([]byte, error) {
	if account == nil || account.Extra[ImageInputModelsExtraKey] == nil {
		return body, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	var models []map[string]json.RawMessage
	if err := json.Unmarshal(root["models"], &models); err != nil {
		return nil, err
	}
	changed := false
	for _, model := range models {
		var slug string
		_ = json.Unmarshal(model["slug"], &slug)
		if !accountDeclaresImageInputModel(account, account.GetMappedModel(slug)) {
			continue
		}
		var modalities []string
		_ = json.Unmarshal(model["input_modalities"], &modalities)
		if stringSliceContains(modalities, "image") {
			continue
		}
		model["input_modalities"], _ = json.Marshal(append(modalities, "image"))
		changed = true
	}
	if !changed {
		return body, nil
	}
	root["models"], _ = json.Marshal(models)
	return json.Marshal(root)
}
