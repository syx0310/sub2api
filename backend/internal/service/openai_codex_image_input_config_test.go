package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCodexManualImageDeclarationLiveAndIdentityBoundary(t *testing.T) {
	for _, official := range []bool{false, true} {
		account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Credentials: map[string]any{"base_url": "https://compatible.example/v1", "model_mapping": map[string]any{"vision-alias": "private-vision"}},
			Extra:       map[string]any{ImageInputModelsExtraKey: []any{"private-vision", "gpt-5.3-codex-spark"}},
		}
		if official {
			account.Credentials["base_url"] = "https://api.openai.com"
		}
		for _, modalities := range []string{`null`, `[]`, `["text"]`} {
			source := []byte(`{"data":[{"id":"vision-alias","input_modalities":` + modalities + `,"supports_image_detail_original":false}]}`)
			manifest := &OpenAIModelsResponse{Body: convertOpenAIModelListToCodexManifestForAccount(source, account), upstreamSourceBody: source, convertedFromOpenAIModelList: true}
			require.NoError(t, (&OpenAIGatewayService{}).CompleteAPIKeyCodexModelsManifestForClient(manifest, account))
			require.Equal(t, !official, strings.Contains(gjson.GetBytes(manifest.Body, "models.0.input_modalities").Raw, `"image"`))
			require.NotContains(t, gjson.GetBytes(manifest.Body, "models.0.input_modalities").Raw, `"audio"`)
			require.False(t, gjson.GetBytes(manifest.Body, "models.0.supports_image_detail_original").Bool())
		}
		require.False(t, accountDeclaresImageInputModel(account, "gpt-5.3-codex-spark"))
		account.Type = AccountTypeOAuth
		require.False(t, accountDeclaresImageInputModel(account, "private-vision"))
	}
}

func TestCodexImageDeclarationValidation(t *testing.T) {
	for _, invalid := range []any{"vision", []any{1}, []any{""}, []any{" vision"}, []any{"bad\nname"}, []any{strings.Repeat("x", 257)}, make([]any, 501)} {
		require.Error(t, validateCodexImageInputExtra(map[string]any{ImageInputModelsExtraKey: invalid}))
	}
	for _, valid := range []any{nil, []any{}, []any{"vision", "Other-Model"}} {
		require.NoError(t, validateCodexImageInputExtra(map[string]any{ImageInputModelsExtraKey: valid}))
	}
}
