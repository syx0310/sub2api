//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	coderws "github.com/coder/websocket"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT63CatalogAndAliases(t *testing.T) {
	const model = openai.GPT63AstraModelID
	body, err := BuildCodexModelsManifest([]string{model})
	require.NoError(t, err)
	for _, field := range []string{"context_window", "max_context_window", "minimal_client_version", "supported_reasoning_levels", "default_reasoning_level", "multi_agent_reasoning_effort", "multi_agent_version", "supports_reasoning_effort_updates", "use_responses_lite", "tool_mode", "prefer_websockets", "model_messages"} {
		require.JSONEq(t, gjson.GetBytes(openai.CodexGPT63AstraMetadata, field).Raw, gjson.GetBytes(body, "models.0."+field).Raw, field)
	}
	require.Equal(t, "0.177.0", gjson.GetBytes(body, "models.0.minimal_client_version").String())
	require.EqualValues(t, 86400, gjson.GetBytes(body, "models.0.model_messages.persistent_turn_budget.budget_seconds").Int())
	require.Contains(t, openai.DefaultModelIDs(), model)
	_, metadata, err := extractUpstreamModelCatalog(append(append([]byte(`{"models":[`), openai.CodexGPT63AstraMetadata...), []byte(`]}`)...), false)
	require.NoError(t, err)
	require.Contains(t, metadata[model].SupportedReasoningLevels, "persistent", "catalog sync must not drop the new preset")
	for _, alias := range []string{model, "openai/" + model, "GPT_6.3_ASTRA", model + "-high", model + "-openai-compact", model + "-2026-12-11"} {
		require.Equal(t, model, normalizeKnownOpenAICodexModel(alias))
		require.NotNil(t, (&PricingService{}).GetModelPricing(alias))
	}
	for _, unknown := range []string{"gpt-6.3", "gpt-6.3-sol", "gpt-6.3-astra-pro", "gpt-6.3-astra-codex"} {
		require.Empty(t, normalizeKnownOpenAICodexModel(unknown))
		require.Nil(t, (&PricingService{}).GetModelPricing(unknown))
	}
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	account.SetUpstreamModelMetadataSnapshot(UpstreamModelMetadataSnapshot{ModelIDsSyncedAt: time.Now().UTC().Format(time.RFC3339), ModelIDs: []string{model}})
	require.Equal(t, []string{model}, openAIConfiguredAndObservedCodexModelIDsForGroup([]Account{*account}, &Group{}))
	group := &Group{}
	group.ModelAllowlist.Enabled = true
	group.ModelAllowlist.Models = []string{"gpt-6.2-sol"}
	require.NotContains(t, openAIConfiguredAndObservedCodexModelIDsForGroup([]Account{*account}, group), model)
}

func TestGPT63NativeWSPreservesPersistentAndMedia(t *testing.T) {
	for _, mode := range []string{OpenAIWSIngressModeCtxPool, OpenAIWSIngressModePassthrough} {
		for _, ceiling := range []string{"", "high"} {
			t.Run(mode+"/"+ceiling, func(t *testing.T) {
				ctx, cancel := context.WithCancelCause(t.Context())
				defer cancel(context.Canceled)
				upstream := newStagedPassthroughConn()
				cfg := passthroughLifecycleConfig()
				svc := newPassthroughLifecycleService(cfg, upstream)
				dialer := &codexLengthWSDialer{conn: &codexLengthWSConn{upstream}}
				svc.openaiWSPassthroughDialer = dialer
				pool := newOpenAIWSConnPool(cfg)
				pool.setClientDialerForTest(dialer)
				defer pool.Close()
				svc.openaiWSPool = pool
				account := passthroughLifecycleAccount()
				account.Extra["openai_apikey_responses_websockets_v2_mode"] = mode
				results := make(chan *OpenAIForwardResult, 1)
				server, serverErr := startPassthroughHookRecordingServer(t, ctx, svc, account, &OpenAIWSIngressHooks{
					MaxReasoningEffort: ceiling,
					AfterTurn: func(_ int, result *OpenAIForwardResult, _ error) {
						if result != nil {
							results <- result
						}
					},
				})
				defer server.Close()
				first := `{"type":"response.create","model":"gpt-6.3-astra","instructions":"client-owned","reasoning":{"effort":"disabled"},"tools":[{"type":"clock"},{"type":"video_read","execution":"client"}],"input":[{"role":"user","content":[{"type":"input_audio","audio_url":"data:audio/wav;base64,UklGRg=="},{"type":"input_video_reference","execution":"client","video_id":"vid_1"}]},{"type":"configuration_update","reasoning":{"effort":"disabled"}}]}`
				client := dialPassthroughLifecycleClientWithPayload(t, server, first)
				defer client.CloseNow()
				out := requirePassthroughUpstreamWrite(t, upstream, 3*time.Second)
				want := "disabled"
				expected := first
				if ceiling != "" {
					want = ceiling
					expected = strings.Replace(first, `"type":"configuration_update","reasoning":{"effort":"disabled"}`, `"type":"configuration_update","reasoning":{"effort":"high"}`, 1)
				}
				for _, field := range []string{"reasoning", "tools", "input", "instructions"} {
					require.JSONEq(t, gjson.Get(expected, field).Raw, gjson.GetBytes(out, field).Raw, field)
				}
				upstream.Send(`{"type":"response.created","response":{"id":"resp_63","model":"gpt-6.3-astra"}}`)
				upstream.Send(`{"type":"response.completed","response":{"id":"resp_63","model":"gpt-6.3-astra","output":[{"type":"message","role":"assistant","content":[]}],"usage":{"input_tokens":1200,"output_tokens":5}}}`)
				for range 2 {
					_, err := readPassthroughLifecycleFrame(t, client, 3*time.Second)
					require.NoError(t, err)
				}
				select {
				case result := <-results:
					require.NotNil(t, result.ReasoningEffort)
					require.Equal(t, want, *result.ReasoningEffort)
					require.EqualValues(t, 1200, result.Usage.InputTokens)
				case <-time.After(3 * time.Second):
					t.Fatal("missing turn usage")
				}
				_ = client.Close(coderws.StatusNormalClosure, "done")
				select {
				case <-serverErr:
				case <-time.After(3 * time.Second):
					t.Fatal("websocket did not finish")
				}
			})
		}
	}
}

func TestGPT63PricingAndNoUltrafast(t *testing.T) {
	const model = openai.GPT63AstraModelID
	bs := NewBillingService(&config.Config{}, nil)
	for _, total := range []int{272000, 272001} {
		for _, tier := range []string{"default", "priority"} {
			for _, at := range []time.Time{openAIGPT62UltrafastPromotionEnd.Add(-time.Hour), openAIGPT62UltrafastPromotionEnd.Add(time.Hour)} {
				t.Run(fmt.Sprintf("%d/%s/%s", total, tier, at.Format(time.RFC3339)), func(t *testing.T) {
					price, err := bs.getModelPricingAt(model, at)
					require.NoError(t, err)
					tokens := UsageTokens{InputTokens: total - 200000, OutputTokens: 1000, CacheReadTokens: 100000, CacheCreationTokens: 100000, CacheCreation30mTokens: 40000, CacheCreation12hTokens: 60000}
					cost, err := bs.CalculateCostUnified(CostInput{Ctx: t.Context(), Model: model, Tokens: tokens, RateMultiplier: 1, PricingAt: at, ServiceTier: tier, Resolved: &ResolvedPricing{Mode: BillingModeToken, Source: PricingSourceLiteLLM, BasePricing: price, longContextPricingEnabled: true}})
					require.NoError(t, err)
					inScale, outScale, tierScale := 1.0, 1.0, 1.0
					if total > 272000 {
						inScale, outScale = 2, 1.5
					}
					if tier == "priority" {
						tierScale = 2
					}
					require.InDelta(t, float64(tokens.InputTokens)*8e-6*inScale*tierScale, cost.InputCost, 1e-12)
					require.InDelta(t, 1000*40e-6*outScale*tierScale, cost.OutputCost, 1e-12)
					require.InDelta(t, 100000*.4e-6*inScale*tierScale, cost.CacheReadCost, 1e-12)
					require.InDelta(t, (40000*10e-6+60000*20e-6)*inScale*tierScale, cost.CacheCreationCost, 1e-12)
					require.Zero(t, openAIUltrafastMultiplierAt(model, at))
				})
			}
		}
	}
	priceJSON, err := os.ReadFile("../../resources/model-pricing/model_prices_and_context_window.json")
	require.NoError(t, err)
	var catalog map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(priceJSON, &catalog))
	var bundled LiteLLMModelPricing
	require.NoError(t, json.Unmarshal(catalog[model], &bundled))
	require.InDelta(t, 8e-6, bundled.InputCostPerToken, 1e-15)
	require.InDelta(t, 40e-6, bundled.OutputCostPerToken, 1e-15)
	require.InDelta(t, .4e-6, bundled.CacheReadInputTokenCost, 1e-15)
	require.False(t, openAIModelSupportsUltrafast(model))
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"plan_type": "promax"}}
	require.False(t, openAIAccountSupportsUltrafast(account, model))
	group := &Group{ID: 1, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, ForceOpenAIUltrafast: true}
	ctx := context.WithValue(t.Context(), ctxkey.Group, group)
	require.Empty(t, openAIGroupForcedServiceTier(ctx, account, model))
	group.ForceOpenAIFast = true
	require.Equal(t, "priority", openAIGroupForcedServiceTier(ctx, account, model))
}

func TestGPT63CatalogAudioAndPersistentRouteBoundaries(t *testing.T) {
	const model = openai.GPT63AstraModelID
	for _, tc := range []struct {
		name, base, typ         string
		chat, audio, persistent bool
	}{
		{"official", "https://api.openai.com/v1", AccountTypeAPIKey, false, true, false},
		{"compatible", "https://compatible.example/v1", AccountTypeAPIKey, false, false, false},
		{"chat bridge", "https://api.openai.com/v1", AccountTypeAPIKey, true, false, false},
		{"oauth without rollout evidence", "", AccountTypeOAuth, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := Account{ID: 1, Platform: PlatformOpenAI, Type: tc.typ, Credentials: map[string]any{"base_url": tc.base}}
			if tc.chat {
				account.Extra = map[string]any{"openai_responses_mode": "force_chat_completions"}
			}
			svc := &GatewayService{accountRepo: codexModelsVisibilityAccountRepo{byGroup: map[int64][]Account{1: {account}}}}
			body, err := svc.BuildCodexModelsManifestForGroup(t.Context(), &Group{ID: 1, Platform: PlatformOpenAI}, "", []string{model})
			require.NoError(t, err)
			require.Equal(t, tc.audio, strings.Contains(gjson.GetBytes(body, "models.0.input_modalities").Raw, "audio"))
			require.Equal(t, tc.persistent, strings.Contains(gjson.GetBytes(body, "models.0.supported_reasoning_levels").Raw, "persistent"))
			if account.IsOpenAIApiKey() {
				for _, raw := range []string{`{"data":[{"id":"gpt-6.3-astra"}]}`, `{"models":[{"slug":"gpt-6.3-astra"}]}`} {
					converted := convertOpenAIModelListToCodexManifestForAccount([]byte(raw), &account)
					response := &OpenAIModelsResponse{Body: converted, upstreamSourceBody: []byte(raw), convertedFromOpenAIModelList: strings.Contains(raw, `"data"`)}
					require.NoError(t, (&OpenAIGatewayService{}).CompleteAPIKeyCodexModelsManifestForClient(response, &account))
					require.Equal(t, tc.audio, strings.Contains(gjson.GetBytes(response.Body, "models.0.input_modalities").Raw, "audio"))
					require.False(t, gjson.GetBytes(response.Body, "models.0.use_responses_lite").Bool())
					require.NotContains(t, gjson.GetBytes(response.Body, "models.0.supported_reasoning_levels").Raw, "persistent")
				}
			}
		})
	}
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.openai.com/v1"}}
	for _, modalities := range []string{`[]`, `null`, `["text"]`} {
		body, err := completeAPIKeyCodexModelsManifestMetadata([]byte(`{"models":[{"slug":"gpt-6.3-astra","input_modalities":`+modalities+`}]}`), true, account)
		require.NoError(t, err)
		require.NotContains(t, gjson.GetBytes(body, "models.0.input_modalities").Raw, "audio", "explicit live restrictions win")
		_, metadata, err := extractUpstreamModelCatalog([]byte(`{"models":[{"slug":"gpt-6.3-astra","input_modalities":`+modalities+`}]}`), false)
		require.NoError(t, err)
		snapshotJSON, err := json.Marshal(UpstreamModelMetadataSnapshot{Models: metadata})
		require.NoError(t, err)
		var persisted map[string]any
		require.NoError(t, json.Unmarshal(snapshotJSON, &persisted))
		account.Extra = map[string]any{UpstreamModelMetadataExtraKey: persisted}
		require.False(t, accountCodexModelSupportsAudioInput(account, model, nil), "empty restrictions must survive JSON persistence")
	}
	_, denied, err := extractUpstreamModelCatalog([]byte(`{"models":[{"slug":"gpt-6.3-astra","input_modalities":[],"modalities":{"input":["text","audio"]}}]}`), false)
	require.NoError(t, err)
	merged, _ := mergeUpstreamModelMetadata(denied[model], UpstreamModelMetadata{InputModalities: []string{"text", "audio"}})
	require.True(t, merged.InputModalitiesDeclared)
	require.Empty(t, merged.InputModalities, "neither nested data nor registry enrichment may grant a denied capability")
	for _, tc := range []struct{ levels, want string }{
		{`[{"effort":"persistent"}]`, "null"},
		{`[{"effort":"max"},{"effort":"persistent"}]`, `"max"`},
		{`[{"effort":"high"}]`, `"high"`},
	} {
		out, err := adjustAPIKeyCodexModelsManifest([]byte(`{"models":[{"slug":"gpt-6.3-astra","use_responses_lite":false,"default_reasoning_level":"persistent","supported_reasoning_levels":`+tc.levels+`}]}`), account)
		require.NoError(t, err)
		require.JSONEq(t, tc.want, gjson.GetBytes(out, "models.0.default_reasoning_level").Raw)
		require.NotContains(t, gjson.GetBytes(out, "models.0.supported_reasoning_levels").Raw, "persistent")
	}
}

func TestGPT63ForwardPreservesNativeMediaAndPersistent(t *testing.T) {
	for _, route := range []string{"oauth", "passthrough", "apikey"} {
		for _, reasoning := range []string{`{"effort":"disabled","context":"all_turns"}`, `{"experimental":{"persistent":{"deadline":"24h"}}}`} {
			t.Run(route+reasoning, func(t *testing.T) {
				s := newAstraOAuthSetup(t, route == "passthrough")
				if route == "apikey" {
					s.account.Type = AccountTypeAPIKey
					s.account.Credentials = map[string]any{"api_key": "test", "base_url": "https://api.openai.com/v1"}
					s.account.Extra["openai_responses_supported"] = true
				}
				// Audio input totals already contain the upstream's audio multiplier.
				s.upstream.resp = &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(codexCompletedSSE(`{"id":"resp_63","model":"gpt-6.3-astra","output":[],"usage":{"input_tokens":1200,"output_tokens":5,"input_tokens_details":{"audio_tokens":1200}}}`)))}
				input := `[{"role":"user","content":[{"type":"input_audio","audio_url":"data:audio/wav;base64,UklGRg=="},{"type":"input_video_reference","execution":"client","video_id":"vid_1"},{"type":"input_text","text":"analyze"}]},{"type":"video_read_call","id":"vrc_1","call_id":"opaque-video-1","execution":"client","video_id":"vid_1","start_seconds":1,"end_seconds":3,"compression":0.05},{"type":"video_read_call_output","call_id":"opaque-video-1","execution":"client","output":{"frames":[],"audio":{"audio_url":"data:audio/wav;base64,UklGRg=="}}}]`
				input = strings.TrimSuffix(input, "]") + `,{"type":"clock_call","call_id":"clock:opaque"},{"type":"clock_call_output","call_id":"clock:opaque"},{"type":"reasoning_deadline","reason":"activated"}]`
				if strings.Contains(reasoning, "disabled") {
					input = strings.TrimSuffix(input, "]") + `,{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`
				}
				body := []byte(`{"model":"gpt-6.3-astra","instructions":"client-owned","stream":false,"reasoning":` + reasoning + `,"tools":[{"type":"clock"},{"type":"video_read","execution":"client"}],"input":` + input + `}`)
				result, err := s.svc.Forward(t.Context(), s.c, s.account, body)
				require.NoError(t, err)
				for _, field := range []string{"model", "instructions", "reasoning", "tools", "input"} {
					require.JSONEq(t, gjson.GetBytes(body, field).Raw, gjson.GetBytes(s.upstream.lastBody, field).Raw, field)
				}
				if strings.Contains(reasoning, "disabled") {
					require.NotNil(t, result.ReasoningEffort)
					require.Equal(t, "disabled", *result.ReasoningEffort)
				} else {
					require.Nil(t, result.ReasoningEffort, "public persistent is not a fixed effort")
				}
				require.EqualValues(t, 1200, result.Usage.InputTokens)
			})
		}
	}
}

func BenchmarkGPT63ResponsesOnlyFeatures(b *testing.B) {
	for _, size := range []int{64 << 10, 1 << 20, 4 << 20} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			body := []byte(`{"model":"gpt-6.3-astra","input":[{"role":"user","content":[{"type":"input_text","text":"` + strings.Repeat("a", size) + `"},{"type":"input_audio","audio_url":"data:audio/wav;base64,UklGRg=="}]}]}`)
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				if !hasGPT63ResponsesOnlyFeatures(body) {
					b.Fatal("audio not detected")
				}
			}
		})
	}
}

func TestGPT63ResponsesOnlyFeaturesNeverDowngradeToChat(t *testing.T) {
	for _, fields := range []string{
		`"input":"hi","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}`,
		`"input":[{"type":"clock_call","call_id":"clock_1"}]`,
		`"input":[{"type":"clock_call_output","call_id":"clock_1"}]`,
		`"input":[{"type":"reasoning_deadline","reason":"activated"}]`,
		`"input":[{"type":"current_time_reminder"}]`,
		`"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]`,
		`"input":[{"type":"configuration_update","reasoning":{"effort":"low"}}]`,
		`"input":"hi","reasoning":{"effort":"disabled"}`,
		`"input":[{"type":"configuration_update","reasoning":{"experimental":{"persistent":{"deadline":"24h"}}}}]`,
		`"tools":[{"type":"clock"}],"input":"hi"`,
		`"input":[{"role":"user","content":[{"type":"input_audio","file_id":"file_1"}]}]`,
		`"input":[{"type":"function_call","call_id":"call_audio","name":"read_audio","arguments":"{}"},{"type":"function_call_output","call_id":"call_audio","output":[{"type":"input_audio","file_id":"file_1"}]}]`,
		`"input":[{"role":"user","content":[{"type":"input_video_reference","execution":"client","video_id":"video_1"}]}]`,
		`"input":[{"type":"video_metadata_call_output","call_id":"call_1","execution":"client","output":{"duration_seconds":12}}]`,
		`"input":[{"type":"video_read_call_output","call_id":"call_1","execution":"client","output":{"frames":[],"audio":{"audio_url":"data:audio/wav;base64,UklGRg=="}}}]`,
	} {
		for _, managed := range []bool{true, false} {
			body := []byte(`{"model":"gpt-6.3-astra",` + fields + `}`)
			c, rec := newSolToolsFallbackContext(string(body))
			upstream := &httpUpstreamRecorder{}
			svc := &OpenAIGatewayService{httpUpstream: upstream}
			if managed {
				svc.accountRepo = &accountRepoStub{}
			}
			_, err := svc.forwardResponsesViaRawChatCompletions(t.Context(), c, forceChatResponsesFallbackAccount(), body, time.Now())
			require.Error(t, err)
			if managed {
				var failover *UpstreamFailoverError
				require.ErrorAs(t, err, &failover)
				require.False(t, failover.ShouldReportAccountScheduleFailure())
				require.False(t, c.Writer.Written())
			} else {
				require.Equal(t, http.StatusBadRequest, rec.Code)
			}
			require.Empty(t, upstream.requests)
		}
	}
	require.False(t, hasGPT63ResponsesOnlyFeatures([]byte(`{"input":[{"role":"user","content":[{"type":"input_text","text":"input_audio"}]}],"reasoning":{"experimental":{"persistent":null}}}`)))
}

func TestGPT63NativeHistoryIDsRemainOpaque(t *testing.T) {
	for _, typ := range []string{"video_read_call", "video_read_call_output", "video_metadata_call", "video_metadata_call_output", "clock_call", "clock_call_output"} {
		for _, preserve := range []bool{true, false} {
			callID := "call_" + strings.Repeat("opaque", 20)
			input := []any{map[string]any{"type": typ, "id": "vrc_item", "call_id": callID, "execution": "client", "compression": .05}, map[string]any{"type": "item_reference", "id": callID}}
			out := filterCodexInputWithOptions(input, codexInputFilterOptions{PreserveReferences: true, PreserveCallIDs: preserve})
			require.Equal(t, input, out)
			withoutCall := []any{map[string]any{"type": typ, "id": "vrc_item", "execution": "server"}}
			require.Equal(t, withoutCall, filterCodexInputWithOptions(withoutCall, codexInputFilterOptions{}), "do not synthesize missing call_id")
		}
	}
}
