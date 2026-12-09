//go:build unit

package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestV028GuardianDeferredToolsRemainInactive(t *testing.T) {
	for _, children := range []string{`[]`, `[{"type":"function","name":"read","defer_loading":true,"parameters":{"type":"object"}}]`} {
		body := []byte(`{"tools":[{"type":"namespace","name":"mcp","tools":` + children + `}],"input":[{"type":"additional_tools","id":"at_empty","role":"developer","tools":[]},{"type":"function_call","namespace":"mcp","name":"read","call_id":"opaque-id","arguments":"ciphertext","encrypted_function_args":true}],"stream_options":{"reasoning_summary_delivery":"auto"}}`)
		var req map[string]any
		require.NoError(t, json.Unmarshal(body, &req))
		tools, _ := json.Marshal(req["tools"])
		input, _ := json.Marshal(req["input"])
		_, err := normalizeOpenAIResponsesLiteTools(req)
		require.NoError(t, err)
		gotTools, _ := json.Marshal(req["tools"])
		gotInput, _ := json.Marshal(req["input"])
		require.JSONEq(t, string(tools), string(gotTools))
		require.JSONEq(t, string(input), string(gotInput))
		require.Equal(t, "auto", req["stream_options"].(map[string]any)["reasoning_summary_delivery"])
	}
}

func TestV028GuardianHTTPAndWSNormalization(t *testing.T) {
	body := []byte(`{"model":"gpt-6.2-astra","stream":true,"tools":[{"type":"namespace","name":"mcp","tools":[{"type":"function","name":"read","defer_loading":true,"parameters":{"type":"object"}}]}],"input":[{"type":"additional_tools","id":"at_empty","role":"developer","tools":[]},{"type":"function_call","namespace":"mcp","name":"read","call_id":"opaque-id","arguments":"ciphertext","encrypted_function_args":true}],"stream_options":{"reasoning_summary_delivery":"auto"}}`)
	require.True(t, hasOpenAIProtectedEncryptedContextInput(body))
	for _, passthrough := range []bool{false, true} {
		t.Run(fmt.Sprint(passthrough), func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			c.Request.Header.Set("User-Agent", CodexCanonicalUserAgent())
			c.Request.Header.Set(responsesLiteHeader, "true")
			upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_guardian\",\"usage\":{\"input_tokens\":1,\"output_tokens\":1}}}\n\n"))}}
			account := &Account{ID: 501, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"access_token": "fixture"}, Extra: map[string]any{"openai_passthrough": passthrough}}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			_, err := svc.Forward(context.Background(), c, account, body)
			require.NoError(t, err)
			for _, path := range []string{"tools", "input.0", "input.1.encrypted_function_args", "input.1.arguments", "input.1.call_id", "input.1.namespace", "stream_options"} {
				require.JSONEq(t, gjson.GetBytes(body, path).Raw, gjson.GetBytes(upstream.lastBody, path).Raw, path)
			}
			wsBody, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBodyWithConfig(svc.cfg, body, account, true)
			require.NoError(t, err)
			require.JSONEq(t, gjson.GetBytes(body, "tools").Raw, gjson.GetBytes(wsBody, "tools").Raw)
			require.JSONEq(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(wsBody, "input").Raw)
		})
	}
}

func TestV028ValidatedJSONIsBoundToExactBody(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	body := []byte(`{"input":[]}`)
	MarkOpenAIRequestBodyJSONValidated(c, body)
	require.True(t, isOpenAIRequestBodyJSONValidated(c, bytes.Clone(body)))
	require.False(t, isOpenAIRequestBodyJSONValidated(c, []byte(`{"input":[]} false`)))
	body[0] = '['
	require.False(t, isOpenAIRequestBodyJSONValidated(c, body))
}

func TestV028EmptyCompletionDoesNotRetryPrivateHistoryOrControl(t *testing.T) {
	require.False(t, openAIResponsesCompletedEventIsEmpty([]byte(`{"type":"response.completed","response":{"output":[{"type":"reasoning","encrypted_content":"opaque"}]}}`), nil))
	for _, body := range []string{`{"generate":false}`, `{"input":[{"type":"compaction_trigger"}]}`, `{"client_metadata":{"x-codex-turn-metadata":"{\"request_kind\":\"compaction\"}"}}`} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		markOpenAIEmptyCompletionSemantics(c, []byte(body))
		require.False(t, openAIEmptyCompletionCanFailover(c))
		markOpenAIEmptyCompletionSemantics(c, []byte(`{"input":[]}`))
		require.True(t, openAIEmptyCompletionCanFailover(c), "never inherit prior turn intent")
	}
}

func TestV028CompressionUsesSharedBudgetAndPreservesReplay(t *testing.T) {
	body := codexCompressionTestBody()
	budget := httputil.NewBodyMemoryBudget(1)
	ctx, release := httputil.WithRequestBodyMemoryBudget(context.Background(), budget)
	defer release()
	req := newCodexUpstreamTestRequest(t, chatgptCodexURL, body).WithContext(ctx)
	require.NoError(t, applyCodexRequestCompression(req, codexCompressionEnabledAccount()), "optional compression skips under memory pressure")
	require.Empty(t, req.Header.Get("Content-Encoding"))
	require.Equal(t, body, readRequestBody(t, req.Body))
	ctx, releaseOK := httputil.WithRequestBodyMemoryBudget(context.Background(), httputil.NewBodyMemoryBudget(4<<20))
	defer releaseOK()
	req = newCodexUpstreamTestRequest(t, chatgptCodexURL, body).WithContext(ctx)
	require.NoError(t, applyCodexRequestCompression(req, codexCompressionEnabledAccount()))
	replay, err := req.GetBody()
	require.NoError(t, err)
	defer func() { _ = replay.Close() }()
	require.Equal(t, body, decodeZstd(t, readRequestBody(t, replay)))
}

func TestV028MessageLimitCacheBoundAndIdentity(t *testing.T) {
	a := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	identity := openAIWSMessageLimitIdentity(a)
	a.UpdatedAt = time.Now()
	require.Equal(t, identity, openAIWSMessageLimitIdentity(a), "passive observations must not invalidate capability evidence")
	a.Type = AccountTypeAPIKey
	require.NotEqual(t, identity, openAIWSMessageLimitIdentity(a), "account type changes default endpoint")
	identity = openAIWSMessageLimitIdentity(a)
	proxy := int64(2)
	a.ProxyID = &proxy
	require.NotEqual(t, identity, openAIWSMessageLimitIdentity(a))
	r := &openAIWSUpstreamMessageLimitRegistry{}
	defer r.Close()
	now := time.Now()
	for i := int64(1); i <= openAIWSUpstreamMessageLimitMaxEntries+10; i++ {
		r.record(i, openAIWSLimitHeader("33554432"), now.Add(time.Duration(i)), "old")
	}
	require.Len(t, r.limits, openAIWSUpstreamMessageLimitMaxEntries)
	_, ok := r.lookup(openAIWSUpstreamMessageLimitMaxEntries+10, now, "new")
	require.False(t, ok)
	r.record(1, openAIWSLimitHeader("33554432"), now, "old")
	_, ok = r.lookup(1, now.Add(openAIWSUpstreamMessageLimitTTL), "old")
	require.False(t, ok)
	_, retained := r.limits[1]
	require.False(t, retained)
}

func geminiV028Caller(user, key, group int64) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Set("api_key", &APIKey{ID: key, UserID: user, GroupID: &group, Group: &Group{ID: group, Platform: PlatformGemini}})
	return c
}

func TestV028GeminiStateOwnershipAndAnnotations(t *testing.T) {
	s := &GeminiMessagesCompatService{}
	defer s.CloseResponsesState()
	ctx := context.Background()
	input := []json.RawMessage{json.RawMessage(`{"role":"user","content":"question"}`)}
	output := []apicompat.ResponsesOutput{{Type: "message", ID: "msg_original", Content: []apicompat.ResponsesContentPart{{Type: "output_text", Text: "source", Annotations: []apicompat.ResponsesAnnotation{{Type: "url_citation", URL: "https://example.com/source", StartIndex: 0, EndIndex: 6}}}}}}
	s.saveGeminiResponsesState(ctx, nil, "resp_ownerless", input, output)
	_, exists := s.localResponsesState.Get("resp_ownerless")
	require.False(t, exists)
	require.False(t, geminiResponsesOwnerAuthorized(geminiResponsesStoredState{}, openAIHTTPResponseOwner{userID: 1}))
	s.saveGeminiResponsesState(ctx, geminiV028Caller(1, 2, 3), "resp_owned", input, output)
	stored, err := s.loadGeminiResponsesState(ctx, geminiV028Caller(1, 4, 3), "resp_owned")
	require.NoError(t, err, "same user, same group, another key remains supported")
	require.Equal(t, "msg_original", gjson.GetBytes(stored.Items[1], "id").String())
	require.Equal(t, "https://example.com/source", gjson.GetBytes(stored.Items[1], "content.0.annotations.0.url").String())
	for _, caller := range []*gin.Context{nil, geminiV028Caller(9, 4, 3), geminiV028Caller(1, 4, 9)} {
		_, err := s.loadGeminiResponsesState(ctx, caller, "resp_owned")
		require.ErrorIs(t, err, ErrGeminiResponsesStateNotFound)
	}
}

func TestV028GeminiStateBoundExpiryAndClose(t *testing.T) {
	s := &geminiResponsesLocalStateStore{}
	defer s.Close()
	payload := bytes.Repeat([]byte("a"), 2<<20)
	for i := 0; i < 40; i++ {
		s.Set(fmt.Sprint(i), payload, time.Hour)
	}
	require.LessOrEqual(t, s.bytes, geminiResponsesLocalCacheMaxBytes)
	require.LessOrEqual(t, len(s.entries), geminiResponsesLocalCacheMaxEntries)
	s.Close()
	require.Zero(t, s.bytes)
	require.Empty(t, s.entries)
	s.Set("closed", payload, time.Hour)
	require.Empty(t, s.entries)
	expiring := &geminiResponsesLocalStateStore{}
	defer expiring.Close()
	expiring.Set("short", []byte("state"), 5*time.Millisecond)
	require.Eventually(t, func() bool {
		expiring.mu.Lock()
		defer expiring.mu.Unlock()
		return expiring.bytes == 0 && len(expiring.entries) == 0
	}, time.Second, time.Millisecond)
}

func TestV028GeminiSerializationBudgetAndPrivateInput(t *testing.T) {
	s := &GeminiMessagesCompatService{}
	defer s.CloseResponsesState()
	ctx, release := httputil.WithRequestBodyMemoryBudget(context.Background(), httputil.NewBodyMemoryBudget(128))
	defer release()
	s.saveGeminiResponsesState(ctx, geminiV028Caller(1, 2, 3), "resp_budget", []json.RawMessage{json.RawMessage(`{"content":"hello"}`)}, nil)
	require.Empty(t, s.localResponsesState.entries)
	for _, typ := range []string{"compaction", "compaction_summary", "compaction_trigger"} {
		require.True(t, geminiResponsesHasPrivateHistory([]byte(`{"input":[{"type":"`+typ+`"}]}`)))
		require.True(t, geminiResponsesHasPrivateHistory([]byte(`{"input":{"type":"`+typ+`"}}`)))
	}
	require.True(t, geminiResponsesHasPrivateHistory([]byte(`{"input":[{"type":"function_call","encrypted_function_args":true,"arguments":"opaque"}]}`)))
	for _, marker := range []string{"[]", "null", "false"} {
		require.False(t, geminiResponsesHasPrivateHistory([]byte(`{"input":[{"type":"function_call","encrypted_function_args":`+marker+`,"arguments":"{}"}]}`)))
	}
	s.saveGeminiResponsesState(context.Background(), geminiV028Caller(1, 2, 3), "resp_too_large", nil, []apicompat.ResponsesOutput{{Type: "message", Content: []apicompat.ResponsesContentPart{{Type: "output_text", Text: strings.Repeat("x", 5<<20)}}}})
	require.Empty(t, s.localResponsesState.entries)
}

func TestV028RetryAdviceParsingKeepsClientDeadline(t *testing.T) {
	for _, body := range []string{`{"error":{"headers":{"Retry-After":"60"}}}`, `{"response":{"error":{"headers":{"RETRY-AFTER-MS":["60000"]}}}}`} {
		delay, ok := parseUpstreamRetryAfterDelay(nil, []byte(body))
		require.True(t, ok)
		require.Equal(t, time.Minute, delay)
	}
	_, ok := parseUpstreamRetryAfterDelay(http.Header{"Retry-After": []string{"Inf"}}, nil)
	require.False(t, ok)
}

func TestV028CatalogFallbackDoesNotInventServability(t *testing.T) {
	group := &Group{Platform: PlatformOpenAI, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"unserved"}}}
	require.Empty(t, localCodexFallbackModelIDs(group, nil))
	require.Empty(t, localCodexFallbackModelIDs(group, []Account{newCodexFallbackAPIKeyAccount(map[string]any{"only-this": "real-model"})}))
}

type v028FallbackCountingRepo struct {
	AccountRepository
	calls atomic.Int64
}

func (r *v028FallbackCountingRepo) ListSchedulableByGroupID(context.Context, int64) ([]Account, error) {
	r.calls.Add(1)
	return []Account{newCodexFallbackAPIKeyAccount(nil)}, nil
}
func (r *v028FallbackCountingRepo) ListModelAvailabilityCandidates(context.Context, *int64, []string, bool) ([]Account, error) {
	return []Account{newCodexFallbackAPIKeyAccount(nil)}, nil
}

func TestV028CatalogFallbackDeduplicatesAndIsolatesConfiguration(t *testing.T) {
	repo := &v028FallbackCountingRepo{}
	s := &OpenAIGatewayService{accountRepo: repo}
	group := &Group{ID: 19, Platform: PlatformOpenAI, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"gpt-6.2-sol"}}}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ok, err := s.BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")
			if err == nil && !ok {
				err = fmt.Errorf("missing local catalog")
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.Equal(t, int64(1), repo.calls.Load())
	group.ModelAllowlist.Models = []string{"gpt-6.2-astra"}
	manifest, ok, err := s.BuildLocalCodexModelsFallbackManifest(context.Background(), group, "")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, int64(2), repo.calls.Load())
	require.Contains(t, string(manifest.Body), "gpt-6.2-astra")
	require.NotContains(t, string(manifest.Body), "gpt-6.2-sol")
}

func TestV028StandaloneContextRequiresNativeShape(t *testing.T) {
	for _, raw := range []string{
		`{"type":"function_call_output","name":"create_thread","output":"context"}`,
		`{"type":"function_call_output","namespace":"agent","name":"browser","call_id":null,"output":"context"}`,
		`{"type":"function_call_output","namespace":"agent","namespace":null,"name":"browser","output":"context"}`,
	} {
		require.False(t, isCodexExternalContextItem(gjson.Parse(raw)))
	}
	for _, ns := range []string{"agent", "codex_app"} {
		require.True(t, isCodexExternalContextItem(gjson.Parse(`{"type":"function_call_output","namespace":"`+ns+`","name":"create_thread","output":"context"}`)))
	}
}

func BenchmarkV028ZstdAndCanonicalHash(b *testing.B) {
	for _, size := range []int{64 << 10, 1 << 20, 4 << 20} {
		body := []byte(`{"model":"gpt-6.2-astra","input":"` + strings.Repeat("abcdefgh", size/8) + `"}`)
		b.Run(fmt.Sprintf("zstd/%d", size), func(b *testing.B) {
			budget := httputil.NewBodyMemoryBudget(128 << 20)
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				ctx, release := httputil.WithRequestBodyMemoryBudget(context.Background(), budget)
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, chatgptCodexURL, bytes.NewReader(body))
				if err != nil {
					b.Fatal(err)
				}
				if err := applyCodexRequestCompression(req, codexCompressionEnabledAccount()); err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(req.ContentLength), "wire-bytes/op")
				release()
			}
		})
		b.Run(fmt.Sprintf("canonical/%d", size), func(b *testing.B) {
			raw := string(body)
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				h := sha256.New()
				if !writeCanonicalSeedJSON(h, raw) {
					b.Fatal("invalid canonical JSON")
				}
			}
		})
	}
}
