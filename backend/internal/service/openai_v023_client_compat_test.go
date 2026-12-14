//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Adapt upstream's subscription test to the fork's authoritative snapshot
// rule. Missing metadata is not equivalent to an explicit provider denial.
func TestGPT62SubscriptionUltrafastSnapshotPrecedence(t *testing.T) {
	for _, tc := range []struct {
		plan, model, snapshot string
		eu, want              bool
	}{
		{"pro", "gpt-6.2-sol", "", false, true},
		{"chatgpt_pro", "gpt-6.2-sol", "", false, true},
		{"pro", "gpt-6.2-astra", "", false, false},
		{"pro max", "gpt-6.2-astra", "", false, true},
		{"promax", "gpt-6.2-sol", "", false, true},
		{"prolite", "gpt-6.2-sol", "", false, false},
		{"", "gpt-6.2-sol", "", false, false},
		{"enterprise", "gpt-6.2-astra", "", false, false},
		{"edu", "gpt-6.2-sol", `[{"id":"ultrafast","name":"Workspace grant"}]`, false, true},
		{"pro", "gpt-6.2-sol", `[{"id":"priority","name":"Fast"}]`, false, false},
		{"promax", "gpt-6.2-astra", `[]`, false, false},
		{"promax", "gpt-6.2-sol", `null`, false, false},
		{"promax", "gpt-6.2-sol", `{}`, false, false},
		{"promax", "gpt-6.2-sol", "", true, false},
		{"promax", "gpt-6.2-sol", `[{"id":"ultrafast","name":"Workspace grant"}]`, true, false},
		{"pro", "gpt-6.2-sol", `[{"id":"ultrafast","name":"Workspace grant"}]`, false, true},
	} {
		t.Run(tc.plan+"/"+tc.model+"/"+tc.snapshot+fmt.Sprint(tc.eu), func(t *testing.T) {
			account := Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
				Credentials: map[string]any{"plan_type": tc.plan, "model_mapping": map[string]any{"public": tc.model}}}
			if tc.eu {
				account.Extra = map[string]any{"account_residency_region": "eu"}
			}
			if tc.snapshot != "" {
				account.SetUpstreamModelMetadataSnapshot(UpstreamModelMetadataSnapshot{Models: map[string]UpstreamModelMetadata{tc.model: {
					ID: tc.model, CodexToolCapabilities: map[string]json.RawMessage{"service_tiers": json.RawMessage(tc.snapshot)},
				}}})
			}
			group := &Group{ID: 1, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, ForceOpenAIUltrafast: true}
			gateway := &GatewayService{accountRepo: codexModelsVisibilityAccountRepo{byGroup: map[int64][]Account{1: {account}}}}
			body, err := gateway.BuildCodexModelsManifestForGroup(context.Background(), group, "", []string{"public"})
			require.NoError(t, err)
			require.Equal(t, tc.want, gjson.GetBytes(body, `models.0.service_tiers.#(id=="ultrafast")`).Exists())
			ctx := context.WithValue(context.Background(), ctxkey.Group, group)
			require.Equal(t, tc.want, openAIGroupForcedServiceTier(ctx, &account, tc.model+"-max") == OpenAIFastTierUltrafast)
			if tc.want && strings.Contains(tc.snapshot, "Workspace grant") {
				require.Equal(t, "Workspace grant", gjson.GetBytes(body, `models.0.service_tiers.#(id=="ultrafast").name`).String())
			}
		})
	}
}

func TestGPT62ChannelUltrafastOverrideKeepsFrozenPricing(t *testing.T) {
	svc := NewBillingService(&config.Config{}, nil)
	for _, model := range []string{"gpt-6.2-sol", "gpt-6.2-astra"} {
		for _, at := range []time.Time{openAIGPT62UltrafastPromotionEnd.Add(-time.Second), openAIGPT62UltrafastPromotionEnd} {
			for _, override := range []*float64{nil, pricingMultiplier(1.25), pricingMultiplier(7)} {
				groupID := int64(8908)
				card := ChannelModelPricing{Platform: PlatformOpenAI, Models: []string{model}, BillingMode: BillingModeToken,
					InputPrice: pricingMultiplier(2e-6), OutputPrice: pricingMultiplier(3e-6), UltrafastMultiplier: override}
				resolver := NewModelPricingResolver(newChannelServiceWithPricings(groupID, []ChannelModelPricing{card}), svc)
				cost, err := svc.CalculateCostUnified(CostInput{Ctx: context.Background(), Model: model, GroupID: &groupID,
					Tokens: UsageTokens{InputTokens: 1000, OutputTokens: 200}, RateMultiplier: 1,
					ServiceTier: OpenAIFastTierUltrafast, Resolver: resolver, PricingAt: at})
				require.NoError(t, err)
				multiplier := openAIUltrafastMultiplierAt(model, at)
				if override != nil {
					multiplier = *override
				}
				require.InDelta(t, (1000*2e-6+200*3e-6)*multiplier, cost.TotalCost, 1e-12)
			}
		}
	}
	for _, value := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		require.Error(t, checkPricesNotNegative(ChannelModelPricing{UltrafastMultiplier: &value}))
	}
}

func TestGPT62CacheIdentityDoesNotEnableLegacyPromptOrReplayPolicy(t *testing.T) {
	apiKeyAccount := &Account{Type: AccountTypeAPIKey}
	for _, model := range []string{"gpt-6-sol", "gpt-6-luna", "gpt-6.1-sol", "gpt-6.1-terra", "gpt-6.2-sol", "gpt-6.2-astra", "openai/gpt-6.2-sol-max"} {
		require.True(t, shouldAutoInjectPromptCacheKeyForCompat(model), model)
		require.False(t, useLegacyOpenAICompatReplayPolicy(model), model)
		require.False(t, openAICompatContinuationEnabled(apiKeyAccount, model), model)
	}
	for _, model := range []string{"gpt-6.2-terra", "gpt-6.2-astra-pro", "gpt-6.2-sol-codex", "gpt-6.2-sol-2026-11-17"} {
		require.False(t, shouldAutoInjectPromptCacheKeyForCompat(model), model)
		require.False(t, openAICompatContinuationEnabled(apiKeyAccount, model), model)
	}
	for _, model := range []string{"gpt-5.4", "gpt-6-astra"} {
		require.True(t, useLegacyOpenAICompatReplayPolicy(model), model)
		require.True(t, openAICompatContinuationEnabled(apiKeyAccount, model), model)
		require.False(t, openAICompatContinuationEnabled(&Account{Type: AccountTypeOAuth}, model), model)
	}
}

func TestGPT62LiveAccessProgramsRemainAccountSpecific(t *testing.T) {
	for _, access := range []string{`{"cyber":[],"daybreak_availability":"enrollment_required"}`, `{"cyber":["standard"],"daybreak_availability":"available","future":false}`, `null`} {
		body := []byte(fmt.Sprintf(`{"models":[{"slug":"gpt-6.2-sol","available_access_programs":%s,"service_tiers":[],"input_modalities":["text"],"supports_image_detail_original":false,"supports_reasoning_effort_updates":false}]}`, access))
		account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://api.openai.com/v1"}}
		out, err := completeAPIKeyCodexModelsManifestMetadata(body, true, account)
		require.NoError(t, err)
		for _, field := range []string{"available_access_programs", "service_tiers", "input_modalities", "supports_image_detail_original", "supports_reasoning_effort_updates"} {
			require.JSONEq(t, gjson.GetBytes(body, "models.0."+field).Raw, gjson.GetBytes(out, "models.0."+field).Raw)
		}
	}
}

func TestGPT62LiveVisionCapabilitiesDoNotGainDefaults(t *testing.T) {
	for _, tc := range []struct{ input, detail, wantInput, wantDetail string }{
		{`["text"]`, "false", `["text"]`, "false"},
		{`[]`, "false", `[]`, "false"},
		{`null`, "null", `[]`, "false"},
	} {
		body := []byte(fmt.Sprintf(`{"models":[{"slug":"gpt-6.2-sol","input_modalities":%s,"supports_image_detail_original":%s}]}`, tc.input, tc.detail))
		account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		out, err := completeAPIKeyCodexModelsManifestMetadata(body, true, account)
		require.NoError(t, err)
		require.JSONEq(t, tc.wantInput, gjson.GetBytes(out, "models.0.input_modalities").Raw)
		require.JSONEq(t, tc.wantDetail, gjson.GetBytes(out, "models.0.supports_image_detail_original").Raw)
	}
}

func TestGPT6OfflineDefaultPriorityMatchesClientCatalog(t *testing.T) {
	models := []string{"gpt-6.3-astra", "gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.1-terra", "gpt-6.1-sol", "gpt-6-astra", "gpt-6-sol", "gpt-6-luna"}
	body, err := BuildCodexModelsManifest(models)
	require.NoError(t, err)
	for i, model := range models {
		path := fmt.Sprintf(`models.#(slug==%q).priority`, model)
		require.EqualValues(t, i+1, gjson.GetBytes(body, path).Int(), model)
	}
	live := []byte(`{"models":[{"slug":"gpt-6.1-sol","priority":1}]}`)
	out, err := completeAPIKeyCodexModelsManifestMetadata(live, true, &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey})
	require.NoError(t, err)
	require.EqualValues(t, 1, gjson.GetBytes(out, "models.0.priority").Int(), "explicit live/operator priority wins")
}

func TestGPT62CompatMessagesCacheKeyKeepsFullHistoryAndInstructions(t *testing.T) {
	for _, model := range []string{"gpt-6.2-sol", "gpt-6.2-astra"} {
		for _, typ := range []string{AccountTypeOAuth, AccountTypeAPIKey} {
			t.Run(model+"/"+typ, func(t *testing.T) {
				s := newAstraOAuthSetup(t, false)
				s.account.Type = typ
				s.account.Credentials["api_key"] = "test-only"
				s.account.Extra["openai_responses_supported"] = true
				s.upstream.resp = openAICompatSSECompletedResponse("resp_cache_key", model)
				var messages []map[string]string
				for i := range 30 {
					role := "user"
					if i%2 == 1 {
						role = "assistant"
					}
					messages = append(messages, map[string]string{"role": role, "content": fmt.Sprintf("history-marker-%02d", i)})
				}
				body, err := json.Marshal(map[string]any{"model": model, "system": "caller-owned-instructions", "max_tokens": 32, "messages": messages})
				require.NoError(t, err)
				s.c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(body)))
				_, err = s.svc.ForwardAsAnthropic(context.Background(), s.c, s.account, body, "", "")
				require.NoError(t, err)
				require.NotContains(t, string(s.upstream.lastBody), openAICompatClaudeCodeTodoGuardMarker)
				require.Contains(t, string(s.upstream.lastBody), "caller-owned-instructions")
				for i := range 30 {
					require.Contains(t, string(s.upstream.lastBody), fmt.Sprintf("history-marker-%02d", i))
				}
				if typ == AccountTypeAPIKey {
					cacheKey := gjson.GetBytes(s.upstream.lastBody, "prompt_cache_key").String()
					require.NotEmpty(t, cacheKey)
					require.Empty(t, s.svc.getOpenAICompatSessionResponseID(context.Background(), s.c, s.account, cacheKey))

					// Even an existing binding (for example after a model switch)
					// must not turn cache-key support into incremental continuation.
					s.svc.bindOpenAICompatSessionResponseID(context.Background(), s.c, s.account, cacheKey, "resp_legacy")
					messages = append(messages, map[string]string{"role": "user", "content": "next-turn-marker"})
					nextBody, err := json.Marshal(map[string]any{"model": model, "system": "caller-owned-instructions", "max_tokens": 32, "messages": messages})
					require.NoError(t, err)
					nextCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
					nextCtx.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(string(nextBody)))
					require.Equal(t, "resp_legacy", s.svc.getOpenAICompatSessionResponseID(context.Background(), nextCtx, s.account, cacheKey))
					s.upstream.resp = openAICompatSSECompletedResponse("resp_next", model)
					_, err = s.svc.ForwardAsAnthropic(context.Background(), nextCtx, s.account, nextBody, cacheKey, "")
					require.NoError(t, err)
					require.False(t, gjson.GetBytes(s.upstream.lastBody, "previous_response_id").Exists())
					require.NotContains(t, string(s.upstream.lastBody), openAICompatClaudeCodeTodoGuardMarker)
					require.Contains(t, string(s.upstream.lastBody), "caller-owned-instructions")
					require.Contains(t, string(s.upstream.lastBody), "next-turn-marker")
					for i := range 30 {
						require.Contains(t, string(s.upstream.lastBody), fmt.Sprintf("history-marker-%02d", i))
					}
				}
			})
		}
	}
}

func TestCodex171TerminalPolicyCodesOverrideRetryHeuristics(t *testing.T) {
	for _, code := range []string{"cyber_policy", "bio_policy", "misalignment_policy_violation", "invalid_prompt"} {
		for _, typ := range []string{"server_error", "rate_limit_error", "authentication_error"} {
			message := "temporary failure; rate limit exceeded, please retry: websocket unsupported"
			errBody := fmt.Sprintf(`{"code":%q,"type":%q,"message":%q}`, code, typ, message)
			for _, payload := range []string{`{"type":"error","error":` + errBody + `}`, `{"type":"response.failed","response":{"error":` + errBody + `}}`} {
				require.False(t, openAIStreamFailedEventShouldFailover([]byte(payload), message))
				require.False(t, openAIStreamErrorEventShouldFailover([]byte(payload), message))
				require.False(t, shouldFailoverOpenAIPassthroughResponse(nil, http.StatusTooManyRequests, []byte(payload)))
				require.Zero(t, openAIWSPayloadTransientStatus([]byte(payload)))
			}
			require.False(t, isOpenAIWSRateLimitError(code, typ, message))
			_, retry := classifyOpenAIWSErrorEventFromRaw(code, typ, message)
			require.False(t, retry)
		}
	}
	for _, code := range []string{"policy_capacity_unavailable", "server_is_overloaded", "insufficient_quota", "rate_limit_exceeded"} {
		require.False(t, isOpenAIRequestPolicyCode(code), "capacity/quota are not content-policy denials")
	}
	require.True(t, isOpenAIWSRateLimitError("insufficient_quota", "", ""))
}

func TestCodex171SynthesizedFailureMetadataAllowlist(t *testing.T) {
	for _, source := range []string{
		`{"error":{"code":"policy_capacity_unavailable","param":"input","misalignment":{"reason":"detail"},"headers":{"retry-after":"17","authorization":"private-account"}}}`,
		`{"response":{"error":{"code":"policy_capacity_unavailable","param":"input","misalignment":{"reason":"detail"},"headers":{"Retry-After":"17","Cookie":"private-account"}}}}`,
	} {
		sse := buildOpenAIResponseFailedSSE("resp_test", "gpt-6.2-sol", 1, []byte(source), "capacity")
		for _, out := range []string{strings.TrimSpace(strings.SplitN(sse, "data: ", 2)[1]), string(buildOpenAIWSHTTPBridgeFailedEvent("resp_test", "gpt-6.2-sol", 1, []byte(source), "capacity"))} {
			require.Equal(t, "17", gjson.Get(out, "response.error.headers.Retry-After").String())
			require.Equal(t, "input", gjson.Get(out, "response.error.param").String())
			require.Equal(t, "detail", gjson.Get(out, "response.error.misalignment.reason").String())
			require.NotContains(t, out, "private-account")
		}
	}
	for _, hint := range []string{"17\r\nX-Injected: 1", strings.Repeat("9", 129)} {
		encoded, err := json.Marshal(hint)
		require.NoError(t, err)
		out := buildOpenAIResponseFailedSSE("resp_test", "gpt-6.2-sol", 1, []byte(`{"headers":{"Retry-After":`+string(encoded)+`}}`), "capacity")
		require.NotContains(t, out, "Retry-After")
	}
}

func TestCodex171StatuslessPolicyStreamPreservesErrorAndHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, code := range []string{"bio_policy", "misalignment_policy_violation", "invalid_prompt"} {
		for _, passthrough := range []bool{false, true} {
			t.Run(fmt.Sprint(code, passthrough), func(t *testing.T) {
				payload := fmt.Sprintf(`{"type":"error","error":{"code":%q,"type":"server_error","message":"temporary; please retry","param":"input","misalignment":{"reason":"test-detail"},"headers":{"retry-after":"17","authorization":"private-test-only"}}}`, code)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + payload + "\n\n"))}
				svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}}
				account := &Account{ID: 123, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
				var err error
				if passthrough {
					_, err = svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "gpt-6.2-sol", "gpt-6.2-sol")
				} else {
					_, err = svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "gpt-6.2-sol", "gpt-6.2-sol")
				}
				require.Error(t, err)
				var failover *UpstreamFailoverError
				require.False(t, errors.As(err, &failover))
				require.Contains(t, rec.Body.String(), code)
				require.Contains(t, rec.Body.String(), "test-detail")
				require.Contains(t, rec.Body.String(), "Retry-After")
				require.NotContains(t, rec.Body.String(), "private-test-only")
				require.Nil(t, GetOpsCyberPolicy(c), "other policies must not be recorded as cyber")
			})
		}
	}
}

func TestCodex171HTTPToWSPolicyErrorDoesNotFallBackOrReplay(t *testing.T) {
	for _, code := range []string{"cyber_policy", "bio_policy", "misalignment_policy_violation", "invalid_prompt"} {
		t.Run(code, func(t *testing.T) {
			cfg := newOpenAIWSV2TestConfig()
			cfg.Gateway.OpenAIWS.MinIdlePerAccount = 0
			cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			payload := []byte(fmt.Sprintf(`{"type":"error","error":{"code":%q,"type":"server_error","message":"websocket unsupported, please retry","headers":{"retry-after":"17"}}}`, code))
			conn := &openAIWSCaptureConn{events: [][]byte{payload}}
			dialer := &openAIWSCaptureDialer{conn: conn}
			pool := newOpenAIWSConnPool(cfg)
			pool.setClientDialerForTest(dialer)
			t.Cleanup(pool.Close)
			upstream := &httpUpstreamRecorder{}
			svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, cache: &stubGatewayCache{},
				openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(), openaiWSPool: pool}
			account := &Account{ID: 5885, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive,
				Schedulable: true, Concurrency: 1, Credentials: map[string]any{"access_token": "test-only"},
				Extra: map[string]any{"responses_websockets_v2_enabled": true}}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			_, err := svc.Forward(t.Context(), c, account, []byte(`{"model":"gpt-6.2-sol","stream":true,"input":"hi"}`))
			require.Error(t, err)
			require.Equal(t, 1, dialer.DialCount())
			require.Empty(t, upstream.requests)
			require.Contains(t, rec.Body.String(), code)
			require.Contains(t, rec.Body.String(), "retry-after")
			conn.mu.Lock()
			writes, closed := len(conn.writes), conn.closed
			conn.mu.Unlock()
			require.Equal(t, 1, writes)
			require.True(t, closed)
		})
	}
}
