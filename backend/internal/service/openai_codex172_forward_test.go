//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Drive both HTTP transform and passthrough, plus the HTTP->WS bridge. Native
// ctx_pool uses the same byte normalizer covered by the companion tests.
func TestCodex172ForwardPreservesNativeContextAndCompactSchema(t *testing.T) {
	for _, route := range []string{"transform", "passthrough", "http to ws"} {
		for _, lite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/lite=%v", route, lite), func(t *testing.T) {
				s := newAstraOAuthSetup(t, route == "passthrough")
				if lite {
					s.c.Request.Header.Set(responsesLiteHeader, "true")
				}
				body := []byte(`{"model":"gpt-6.2-sol","stream":true,"input":[{"type":"function_call_output","namespace":"agent","name":"ide_context","output":"IDE"},{"type":"function_call_output","namespace":"agent","name":"proposed_plan","output":"  "},{"type":"function_call_output","id":"fco_reply","namespace":"guardian","name":"subagent_reply","output":[{"type":"input_text","text":"[assistant:/root/subagent → /root]\nresult"},{"type":"encrypted_content","encrypted_content":"sealed"}]},{"type":"function_call_output","id":"fco_world","namespace":"agent","name":"custom_source","output":""},{"type":"function_call_output","namespace":"mcp__memory","name":"restore","output":[{"type":"encrypted_content","encrypted_content":"sealed"}]},{"type":"configuration_update","text":{"format":{"type":"json_schema","name":"plan","strict":true,"schema":{"type":"object","properties":{},"additionalProperties":false}}}},{"type":"compaction_trigger"}],"text":{"format":{"type":"json_schema","name":"plan","strict":true,"schema":{"type":"object","properties":{},"additionalProperties":false}}}}`)
				inner := `{"id":"resp_compact","model":"gpt-6.2-sol","output":[{"type":"compaction","encrypted_content":"summary"}],"usage":{"input_tokens":1,"output_tokens":1}}`
				s.upstream.resp = &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(codexCompletedSSE(inner)))}
				var capture *openAIWSCaptureConn
				if route == "http to ws" {
					s.svc.cfg = openAIWSThreadTestConfig()
					capture = &openAIWSCaptureConn{events: [][]byte{[]byte(`{"type":"response.completed","response":` + inner + `}`)}}
					pool := newOpenAIWSConnPool(s.svc.cfg)
					pool.setClientDialerForTest(&openAIWSCaptureDialer{conn: capture})
					t.Cleanup(pool.Close)
					s.svc.openaiWSPool = pool
				} else {
					SetOpenAIClientTransport(s.c, OpenAIClientTransportHTTP)
				}
				result, err := s.svc.Forward(context.Background(), s.c, s.account, body)
				require.NoError(t, err)
				require.NotNil(t, result)
				forwarded := s.upstream.lastBody
				if capture != nil {
					capture.mu.Lock()
					writes := append([]map[string]any(nil), capture.writes...)
					capture.mu.Unlock()
					require.Len(t, writes, 1)
					forwarded = []byte(requestToJSONString(writes[0]))
				}
				require.JSONEq(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(forwarded, "input").Raw)
				require.JSONEq(t, gjson.GetBytes(body, "text.format").Raw, gjson.GetBytes(forwarded, "text.format").Raw)
			})
		}
	}
}

func TestCodex172LiveCatalogDenialsBeatSyncedDefaults(t *testing.T) {
	for _, protocol := range []string{"", "force_chat_completions"} {
		account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Extra: map[string]any{"openai_responses_mode": protocol}}
		account.SetUpstreamModelMetadataSnapshot(UpstreamModelMetadataSnapshot{Models: map[string]UpstreamModelMetadata{
			"gpt-6.2-sol": {InputModalities: []string{"text", "image", "audio"}},
		}})
		for _, modalities := range []string{`[]`, `null`, `["text"]`, `["text","image","audio"]`} {
			for _, list := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/list=%v", protocol, modalities, list), func(t *testing.T) {
					source := []byte(`{"models":[{"slug":"gpt-6.2-sol","input_modalities":` + modalities + `,"supports_image_detail_original":false}]}`)
					manifest := &OpenAIModelsResponse{Body: source}
					if list {
						source = []byte(`{"data":[{"id":"gpt-6.2-sol","input_modalities":` + modalities + `,"supports_image_detail_original":false}]}`)
						manifest = &OpenAIModelsResponse{Body: convertOpenAIModelListToCodexManifestForAccount(source, account), upstreamSourceBody: source, convertedFromOpenAIModelList: true}
					}
					require.NoError(t, (&OpenAIGatewayService{}).CompleteAPIKeyCodexModelsManifestForClient(manifest, account))
					var expected []string
					require.NoError(t, json.Unmarshal([]byte(modalities), &expected))
					if protocol != "" {
						expected = codexAudioInputModalities(expected, false)
					}
					if expected == nil {
						expected = []string{}
					}
					var actual []string
					require.NoError(t, json.Unmarshal([]byte(gjson.GetBytes(manifest.Body, "models.0.input_modalities").Raw), &actual))
					require.Equal(t, expected, actual)
					require.False(t, gjson.GetBytes(manifest.Body, "models.0.supports_image_detail_original").Bool())
				})
			}
		}
	}
}

func TestCodex172InvalidEncryptedHookDoesNotReplayMissingContext(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		s := newAstraOAuthSetup(t, passthrough)
		SetOpenAIClientTransport(s.c, OpenAIClientTransportHTTP)
		s.upstream.resp = &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"invalid_encrypted_content","type":"invalid_request_error","message":"Invalid encrypted content"}}`))}
		body := []byte(`{"model":"gpt-6.2-sol","input":[{"type":"function_call_output","id":"fco_reply","namespace":"guardian","name":"subagent_reply","output":[{"type":"input_text","text":"[assistant:/root/subagent → /root]\nresult"},{"type":"encrypted_content","encrypted_content":"sealed"}]},{"type":"function_call_output","id":"fco_world","namespace":"agent","name":"custom_source","output":""},{"type":"function_call_output","namespace":"mcp__memory","name":"restore","output":[{"type":"encrypted_content","encrypted_content":"sealed"}]},{"type":"reasoning","summary":[],"encrypted_content":"reasoning"}]}`)
		_, err := s.svc.Forward(context.Background(), s.c, s.account, body)
		require.Error(t, err)
		require.Len(t, s.upstream.requests, 1)
		require.Equal(t, 400, s.rec.Code)
		require.JSONEq(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(s.upstream.lastBody, "input").Raw)
	}
}

func TestCodex172CompactFailureKeepsOnlyRealRetryAdvice(t *testing.T) {
	for _, code := range []string{"server_is_overloaded", "slow_down", "policy_capacity_unavailable", "workspace_spend_limit_reached"} {
		for _, hint := range []string{"", "3", "Wed, 25 Nov 2026 01:00:00 GMT", "invalid", "1\r\nAuthorization: secret"} {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			body, err := json.Marshal(map[string]any{"error": map[string]any{"code": code, "type": "rate_limit_error", "param": "model", "message": "capacity", "headers": map[string]string{"retry-after": hint, "Authorization": "secret"}}})
			require.NoError(t, err)
			writeOpenAICompactSSEFailure(c, 503, body)
			data := strings.TrimSpace(strings.SplitN(rec.Body.String(), "data: ", 2)[1])
			require.Equal(t, code, gjson.Get(data, "response.error.code").String())
			require.Equal(t, "model", gjson.Get(data, "response.error.param").String())
			require.Equal(t, validOpenAIRetryAfter(hint), gjson.Get(data, "response.error.headers.Retry-After").Exists())
			require.NotContains(t, data, "Authorization")
		}
	}
}
