package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCodexEncryptedHookContextPreserved(t *testing.T) {
	// Private connector metadata authorization remains a separate check; a
	// recognized hook is not permission to forward arbitrary private metadata.
	hook := `{"type":"function_call_output","namespace":"mcp__memory","name":"restore","output":[{"type":"encrypted_content","encrypted_content":"sealed"}]}`
	for _, item := range []string{hook,
		`{"type":"function_call_output","namespace":"agent","name":"untrusted_content","output":""}`,
		`{"type":"function_call_output","namespace":"agent","name":"proposed_plan","output":"  \n"}`,
	} {
		body := []byte(`{"model":"gpt-6.2-sol","input":[` + item + `]}`)
		var request map[string]any
		require.NoError(t, json.Unmarshal(body, &request))
		require.False(t, ValidateFunctionCallOutputContextBytes(body).HasFunctionCallOutput)
		require.Equal(t, ValidateFunctionCallOutputContext(request), ValidateFunctionCallOutputContextBytes(body))
		for _, typ := range []string{AccountTypeOAuth, AccountTypeAPIKey} {
			out, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(body, &Account{Platform: PlatformOpenAI, Type: typ}, true)
			require.NoError(t, err)
			require.JSONEq(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(out, "input").Raw)
		}
	}
	body := []byte(`{"input":[` + hook + `,{"type":"reasoning","encrypted_content":"ambiguous"}]}`)
	require.True(t, hasOpenAIProtectedEncryptedContextInput(body))
	require.Empty(t, collectOpenAIEncryptedContentDigestsRaw(body))
	for _, item := range []string{
		strings.Replace(hook, `"mcp__memory"`, `"untrusted"`, 1),
		strings.Replace(hook, `"sealed"`, `""`, 1),
		strings.Replace(hook, `"sealed"`, fmt.Sprintf("%q", strings.Repeat("x", 40001)), 1),
		strings.Replace(hook, `"output":`, `"call_id":null,"output":`, 1),
		strings.Replace(hook, `"output":`, `"call_id":"","output":`, 1),
		`{"type":"function_call_output","namespace":"mcp__memory","name":"restore","output":"plaintext orphan"}`,
	} {
		input := gjson.Parse(item)
		require.False(t, isCodexExternalContextItem(input))
		var parsed map[string]any
		require.NoError(t, json.Unmarshal([]byte(item), &parsed))
		require.False(t, isCodexExternalContextMap(parsed))
	}
}

func TestCodexExclusionsAllBuildersAndPoolScope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, typ := range []string{AccountTypeOAuth, AccountTypeAPIKey} {
		t.Run(typ, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			c.Request.Header.Set(codexExcludeHeader, "usage.attribution, tools,tools")
			c.Request.Header.Set(codexExcludeStreamFieldsHeader, "reasoning.added.encrypted_content,delta.sequence_number")
			s := &OpenAIGatewayService{}
			a := &Account{ID: 1, Platform: PlatformOpenAI, Type: typ}
			httpReq, err := s.buildUpstreamRequest(context.Background(), c, a, []byte(`{"model":"gpt-6.2-sol","input":"test"}`), "token", true, "", true)
			require.NoError(t, err)
			passReq, err := s.buildUpstreamRequestOpenAIPassthrough(context.Background(), c, a, []byte(`{}`), "token")
			require.NoError(t, err)
			ws, _, err := s.buildOpenAIWSHeaders(context.Background(), c, a, "token", OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2}, true, "", "", "", "", "")
			require.NoError(t, err)
			for _, headers := range []http.Header{httpReq.Header, passReq.Header, ws} {
				require.Equal(t, "tools,usage.attribution", headers.Get(codexExcludeHeader))
				require.Equal(t, "delta.sequence_number,reasoning.added.encrypted_content", headers.Get(codexExcludeStreamFieldsHeader))
			}
			base := normalizeOpenAIWSHandshakeCompatibility(a, http.Header{})
			with := normalizeOpenAIWSHandshakeCompatibility(a, ws)
			require.NotEqual(t, base, with)
			reordered := ws.Clone()
			reordered.Set(codexExcludeHeader, "usage.attribution,tools")
			require.Equal(t, with, normalizeOpenAIWSHandshakeCompatibility(a, reordered))
			c.Request.Header.Del(codexExcludeHeader)
			c.Request.Header.Del(codexExcludeStreamFieldsHeader)
			old, _, err := s.buildOpenAIWSHeaders(context.Background(), c, a, "token", OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2}, true, "", "", "", "", "")
			require.NoError(t, err)
			require.Empty(t, old.Get(codexExcludeHeader))
			require.Empty(t, old.Get(codexExcludeStreamFieldsHeader))
		})
	}
	for _, value := range []string{"usage", "output", "tools\r\nX-Evil: yes", strings.Repeat(" ", 513), "tools\t"} {
		headers := http.Header{"X-CODEX-EXCLUDE": []string{value}}
		require.Error(t, ValidateCodexResponseExclusionHeaders(headers))
	}
}

func TestCodexCatalogRevisionIsolationAndBounds(t *testing.T) {
	s := &OpenAIGatewayService{}
	key := &APIKey{ID: 1, Group: &Group{ID: 10, Platform: PlatformOpenAI, UpdatedAt: time.Now()}}
	require.Empty(t, s.CachedCodexCatalogRevision(key, "0.172.0", ""))
	s.RememberCodexCatalogRevision(key, "0.172.0", "", `"final-group"`)
	require.Equal(t, `"final-group"`, s.CachedCodexCatalogRevision(key, "0.172.0", ""))
	require.Empty(t, s.CachedCodexCatalogRevision(key, "0.171.0", ""))
	require.Empty(t, s.CachedCodexCatalogRevision(key, "0.172.0", PlatformAnthropic))
	other := *key
	other.ID++
	require.Empty(t, s.CachedCodexCatalogRevision(&other, "0.172.0", ""))
	key.Group.UpdatedAt = key.Group.UpdatedAt.Add(time.Second)
	require.Empty(t, s.CachedCodexCatalogRevision(key, "0.172.0", ""))
	for i := int64(1); i <= maxCodexCatalogRevisions+5; i++ {
		key.ID = i
		s.RememberCodexCatalogRevision(key, "0.172.0", "", `"group"`)
	}
	require.Len(t, s.codexCatalogRevisions.entries, maxCodexCatalogRevisions)
	scope, _ := codexCatalogRevisionScope(key, "0.172.0", "")
	s.codexCatalogRevisions.entries[scope] = codexCatalogRevision{`"expired"`, time.Now().Add(-time.Second)}
	require.Empty(t, s.CachedCodexCatalogRevision(key, "0.172.0", ""))
}

func TestCodexCatalogMetadataUsesOnlyFinalLocalRevision(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	input := []byte(`{"type":"codex.response.metadata","headers":{"x-models-etag":"account-private","x-other":"keep"}}`)
	require.False(t, gjson.GetBytes(restoreCodexToolNamesFromContext(c, input), "headers.x-models-etag").Exists())
	SetCodexCatalogRevisionHint(c, `"final-group"`)
	require.Equal(t, `"final-group"`, c.Writer.Header().Get("x-models-etag"))
	output := restoreCodexToolNamesFromContext(c, input)
	require.Equal(t, `"final-group"`, gjson.GetBytes(output, "headers.x-models-etag").String())
	require.Equal(t, "keep", gjson.GetBytes(output, "headers.x-other").String())
	require.NotContains(t, string(output), "account-private")
	upstream := http.Header{"X-Models-Etag": []string{"account-private"}, "X-Request-Id": []string{"request"}}
	filtered := withoutUpstreamCodexCatalogRevision(upstream)
	require.Empty(t, filtered.Get("x-models-etag"))
	require.Equal(t, "account-private", upstream.Get("x-models-etag"))
	require.Equal(t, "request", filtered.Get("x-request-id"))
	request := httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
	require.Empty(t, CodexCatalogClientVersion(request))
	request.Header.Set("User-Agent", "codex-tui/0.172.0 (Ubuntu)")
	require.Equal(t, "0.172.0", CodexCatalogClientVersion(request))
}
