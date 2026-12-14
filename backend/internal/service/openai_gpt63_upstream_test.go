//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGPT63PublicPersistentReasoning(t *testing.T) {
	body := []byte(`{"model":"gpt-6.3-astra","tools":[{"type":"clock"}],"reasoning":{"summary":"auto","experimental":{"persistent":{"deadline":"24h"}}}}`)
	const capped = `{"model":"gpt-6.3-astra","tools":[{"type":"clock"}],"reasoning":{"summary":"auto","effort":"high"}}`
	unbounded, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "", nil, ReasoningEffortOverLimitDeny)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, body, unbounded)

	denied, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "max", nil, ReasoningEffortOverLimitDeny)
	require.True(t, IsReasoningEffortPolicyDenied(err))
	require.False(t, changed)
	require.Equal(t, body, denied)

	result, changed, err := ApplyOpenAIReasoningEffortPolicy(body, "high", nil, ReasoningEffortOverLimitDowngrade)
	require.NoError(t, err)
	require.True(t, changed)
	require.JSONEq(t, capped, string(result))
	again, changed, err := ApplyOpenAIReasoningEffortPolicy(result, "high", nil, ReasoningEffortOverLimitDowngrade)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, result, again)
}

func TestGPT63NativeResponsesOutbound(t *testing.T) {
	const dated = "gpt-6.3-astra-2026-12-11"
	for _, route := range []string{"native", "relay", "passthrough"} {
		for _, effort := range []string{"none", "minimal", "high", "disabled"} {
			t.Run(route+"/"+effort, func(t *testing.T) {
				account := rawChatCompletionsTestAccount()
				model := dated
				switch route {
				case "native":
					account.Credentials["base_url"] = "https://api.openai.com"
				case "relay":
					model = "public"
					account.Credentials["model_mapping"] = map[string]any{model: dated}
				case "passthrough":
					account.Extra = map[string]any{"openai_passthrough": true}
				}
				body := []byte(fmt.Sprintf(`{"model":%q,"input":"hi","reasoning":{"effort":%q},"temperature":0.4,"top_p":0.8,"logprobs":true,"top_logprobs":2,"include":["message.output_text.logprobs","reasoning.encrypted_content"]}`, model, effort))
				capture := &httpUpstreamRecorder{err: errors.New("capture outbound request")}
				gateway := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: capture}
				request := adaptiveProtocolTestContext("/v1/responses", body)
				_, _ = gateway.Forward(context.Background(), request, account, body)
				want := effort
				if effort == "none" || effort == "minimal" {
					want = "low"
				}
				require.NotNil(t, capture.lastReq)
				var outbound map[string]any
				require.NoError(t, json.Unmarshal(capture.lastBody, &outbound))
				require.Equal(t, dated, outbound["model"])
				require.Equal(t, want, outbound["reasoning"].(map[string]any)["effort"])
				require.Equal(t, []any{"reasoning.encrypted_content"}, outbound["include"])
				for _, key := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
					require.NotContains(t, outbound, key)
				}
			})
		}
	}
}

func TestGPT63PinnedUpstreamModel(t *testing.T) {
	const dated = "gpt-6.3-astra-2026-12-11"
	for _, accountType := range []string{AccountTypeOAuth, AccountTypeAPIKey} {
		account := &Account{Platform: PlatformOpenAI, Type: accountType, Credentials: map[string]any{
			"model_mapping": map[string]any{"public": dated},
		}}
		billing, upstream := resolveOpenAIForwardMappedModels(account, "public", false)
		require.Equal(t, dated, billing, accountType)
		require.Equal(t, dated, upstream, accountType)
		require.Equal(t, dated, normalizeOpenAIModelForUpstream(account, dated), accountType)
	}
}

func TestGPT63RawChatSampling(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		model    string
		fallback bool
		keep     bool
	}{
		{name: "direct", model: "gpt-6.3-astra"},
		{name: "fallback", model: "gpt-6.3-astra-2026-12-11", fallback: true},
		{name: "unrelated", model: "gpt-4o", keep: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			body := []byte(`{"model":"public","messages":[{"role":"user","content":"hi"}],"reasoning_effort":"high","temperature":0.3,"top_p":0.8,"logprobs":true,"top_logprobs":2}`)
			account := rawChatCompletionsTestAccount()
			account.Credentials["model_mapping"] = map[string]any{"public": testCase.model}
			captured := &httpUpstreamRecorder{}
			if testCase.fallback {
				captured.responses = append(captured.responses, &http.Response{
					StatusCode: http.StatusNotFound,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"not found"}}`)),
				})
			}
			captured.responses = append(captured.responses, &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"id":"chatcmpl_1","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`)),
			})
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: captured}
			request := adaptiveProtocolTestContext("/v1/chat/completions", body)
			var err error
			if testCase.fallback {
				_, err = svc.ForwardAsChatCompletions(context.Background(), request, account, body, "", "")
				require.Len(t, captured.requests, 2)
				require.Equal(t, "/v1/responses", captured.requests[0].URL.Path)
			} else {
				_, err = svc.forwardAsRawChatCompletions(context.Background(), request, account, body, "")
			}
			require.NoError(t, err)
			require.Equal(t, "/v1/chat/completions", captured.lastReq.URL.Path)
			var outbound map[string]any
			require.NoError(t, json.Unmarshal(captured.lastBody, &outbound))
			require.Equal(t, testCase.model, outbound["model"])
			require.Equal(t, "high", outbound["reasoning_effort"])
			for _, key := range []string{"temperature", "top_p", "logprobs", "top_logprobs"} {
				_, present := outbound[key]
				require.Equal(t, testCase.keep, present, key)
			}
		})
	}
}

func TestGPT63ResponsesToChatDropsSamplingAfterMapping(t *testing.T) {
	account := passthroughArgsFallbackAccount()
	account.Credentials["model_mapping"] = map[string]any{"public": "gpt-6.3-astra"}
	body := []byte(`{"model":"public","input":"hi","temperature":0.3,"top_p":0.8,"reasoning":{"effort":"max"}}`)
	captured := &httpUpstreamRecorder{err: errors.New("capture outbound request")}
	svc := &OpenAIGatewayService{cfg: passthroughArgsTestConfig(), httpUpstream: captured}
	_, err := svc.forwardResponsesViaRawChatCompletions(context.Background(), adaptiveProtocolTestContext("/v1/responses", body), account, body, time.Now())
	require.Error(t, err)
	var outbound map[string]any
	require.NoError(t, json.Unmarshal(captured.lastBody, &outbound))
	require.Equal(t, "gpt-6.3-astra", outbound["model"])
	require.Equal(t, "max", outbound["reasoning_effort"])
	require.NotContains(t, outbound, "temperature")
	require.NotContains(t, outbound, "top_p")
}

func TestGPT63ChatFallbackRejectsToolCalls(t *testing.T) {
	const model = "gpt-6.3-astra"
	for _, body := range []string{
		`{"model":"public","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"ping","parameters":{"type":"object","properties":{}}}}]}`,
		`{"model":"public","messages":[{"role":"user","content":"hi"}],"functions":[{"name":"ping","parameters":{"type":"object","properties":{}}}]}`,
	} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"public": model}}}
		svc := &OpenAIGatewayService{cfg: &config.Config{}}
		_, err := svc.forwardAsRawChatCompletions(context.Background(), c, account, []byte(body), "")
		require.ErrorContains(t, err, "requires a Responses-capable account")
		require.Equal(t, http.StatusBadRequest, recorder.Code)
	}
}

func TestGPT63MappedAliasPersistentCeilingEnforcedAcrossHTTPFallbacks(t *testing.T) {
	const model = "gpt-6.3-astra"
	denyCtx := context.WithValue(context.Background(), ctxkey.Group, &Group{
		ID: 1, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true,
		MaxReasoningEffort: "high", MaxReasoningEffortOverLimit: ReasoningEffortOverLimitDeny,
	})
	account := &Account{
		ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"model_mapping": map[string]any{"public": model}},
	}
	svc := &OpenAIGatewayService{cfg: &config.Config{}}

	t.Run("raw chat completions deny", func(t *testing.T) {
		body := `{"model":"public","reasoning_effort":"disabled","messages":[{"role":"user","content":"hi"}]}`
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		_, err := svc.forwardAsRawChatCompletions(denyCtx, c, account, []byte(body), "")
		require.True(t, IsReasoningEffortPolicyDenied(err))
		require.Equal(t, http.StatusForbidden, recorder.Code)
	})

	t.Run("responses chat fallback deny", func(t *testing.T) {
		body := `{"model":"public","reasoning":{"effort":"disabled"},"input":"hi"}`
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
		_, err := svc.forwardResponsesViaRawChatCompletions(denyCtx, c, account, []byte(body), time.Now())
		require.True(t, IsReasoningEffortPolicyDenied(err))
		require.Equal(t, http.StatusForbidden, recorder.Code)
		require.True(t, IsResponseCommitted(c))
		var respBody map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &respBody))
	})

	t.Run("passthrough deny on channel-mapped GPT-6.3 persistent", func(t *testing.T) {
		body := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}}]}`)
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(body)))
		passthroughAcct := &Account{
			ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://api.openai.com/v1"},
			Extra:       map[string]any{"openai_passthrough": true},
		}
		_, err := svc.forwardOpenAIPassthrough(denyCtx, c, passthroughAcct, body, body, "public", false, nil, false, time.Now())
		require.True(t, IsReasoningEffortPolicyDenied(err))
		require.Equal(t, http.StatusForbidden, recorder.Code)
		require.True(t, IsResponseCommitted(c))
		var respBody map[string]any
		require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &respBody))
	})

	t.Run("passthrough downgrade rewrites disabled effort before upstream", func(t *testing.T) {
		downgradeCtx := context.WithValue(context.Background(), ctxkey.Group, &Group{
			ID: 1, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true,
			MaxReasoningEffort: "high", MaxReasoningEffortOverLimit: ReasoningEffortOverLimitDowngrade,
		})
		body := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"disabled"},"input":"hi"}`)
		captured := &httpUpstreamRecorder{err: errors.New("capture passthrough outbound")}
		passthroughSvc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: captured}
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(string(body)))
		passthroughAcct := &Account{
			ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://api.openai.com/v1"},
			Extra:       map[string]any{"openai_passthrough": true},
		}
		_, err := passthroughSvc.forwardOpenAIPassthrough(downgradeCtx, c, passthroughAcct, body, body, "public", false, nil, false, time.Now())
		require.Error(t, err)
		require.NotEmpty(t, captured.lastBody)
		var outbound map[string]any
		require.NoError(t, json.Unmarshal(captured.lastBody, &outbound))
		require.Equal(t, "high", outbound["reasoning"].(map[string]any)["effort"])
	})

	t.Run("policy denied writer handles nil gin context and committed SSE stream safely", func(t *testing.T) {
		require.NotPanics(t, func() {
			writeOpenAIReasoningEffortPolicyDeniedResponse(nil, &ReasoningEffortOverLimitError{Requested: "disabled", Max: "high"})
		})
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		c.Writer.WriteHeader(http.StatusOK)
		_, _ = c.Writer.Write([]byte(": keepalive\n\n"))
		writeOpenAIReasoningEffortPolicyDeniedResponse(c, &ReasoningEffortOverLimitError{Requested: "disabled", Max: "high"})
		require.True(t, IsResponseCommitted(c))
		require.Contains(t, recorder.Body.String(), "event: response.failed")
		require.Contains(t, recorder.Body.String(), "permission_error")
	})
}

func TestGPT63RelayManifestTemplate(t *testing.T) {
	const model = "gpt-6.3-astra"
	legacy := openai.CodexBaseInstructionsForModel("gpt-5.5")
	official := newConfiguredCodexModelDescriptor(model).ModelMessages.InstructionsTemplate
	require.NotEqual(t, legacy, official)
	for _, tc := range []struct{ name, slug, target, input, want string }{
		{"旧模板", model, model, legacy, official},
		{"公开别名", "public", model, legacy, official},
		{"别名缺少模板", "public", model, "", official},
		{"保留自定义模板", model, model, legacy + " 自定义", legacy + " 自定义"},
		{"其他型号", "gpt-5.5", "gpt-5.5", legacy, legacy},
		{"映射到旧型号", model, "gpt-5.5", legacy, legacy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := rawGPT56ResponsesAPIKeyAccount(tc.slug, tc.target)
			messages := map[string]any{"custom": true}
			if tc.input != "" {
				messages["instructions_template"] = tc.input
			}
			body, err := json.Marshal(map[string]any{"models": []any{map[string]any{"slug": tc.slug, "model_messages": messages}}})
			require.NoError(t, err)
			response := &OpenAIModelsResponse{Body: body}
			require.NoError(t, (&OpenAIGatewayService{}).CompleteAPIKeyCodexModelsManifestForClient(response, account))
			entry := decodeCodexManifestModels(t, response.Body)[0]
			require.Equal(t, tc.slug, entry["slug"])
			got := entry["model_messages"].(map[string]any)
			require.Equal(t, true, got["custom"])
			require.True(t, tc.want == got["instructions_template"], "清单模板不符")
			require.Equal(t, CodexModelsManifestETag(response.Body), response.ETag)
		})
	}
}
