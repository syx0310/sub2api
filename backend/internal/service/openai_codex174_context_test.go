package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const guardianReplyFixture = `{"type":"function_call_output","id":"fco_opaque","namespace":"guardian","name":"subagent_reply","output":[{"type":"input_text","text":"[assistant:/root/worker → /root]\nresult"},{"type":"encrypted_content","encrypted_content":"sealed"},{"type":"input_text","text":"after"}]}`

func TestCodex174NativeContextShapeAndReplay(t *testing.T) {
	for _, item := range []string{
		guardianReplyFixture,
		strings.Replace(guardianReplyFixture, `"sealed"`, fmt.Sprintf("%q", strings.Repeat("x", 48_000)), 1),
		`{"type":"function_call_output","id":"fco_world","namespace":"agent","name":"terminal_info","output":""}`,
		`{"type":"function_call_output","namespace":"agent","name":"automation_info","output":"context"}`,
		`{"type":"function_call_output","namespace":"agent","name":"custom_source","output":""}`,
	} {
		body := []byte(`{"model":"gpt-6.2-sol","input":[` + item + `]}`)
		var request map[string]any
		require.NoError(t, json.Unmarshal(body, &request))
		require.False(t, ValidateFunctionCallOutputContextBytes(body).HasFunctionCallOutput)
		require.Equal(t, ValidateFunctionCallOutputContext(request), ValidateFunctionCallOutputContextBytes(body))
		require.True(t, hasNativeCodexChatIncompatibleInput(body))
		for _, typ := range []string{AccountTypeOAuth, AccountTypeAPIKey} {
			out, _, err := normalizeOpenAIResponsesWebSocketCompatibilityBody(body, &Account{Platform: PlatformOpenAI, Type: typ}, true)
			require.NoError(t, err)
			require.JSONEq(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(out, "input").Raw)
		}
		if strings.Contains(item, `"guardian"`) {
			require.True(t, hasOpenAIProtectedEncryptedContextInput(body))
			require.Empty(t, collectOpenAIEncryptedContentDigestsRaw(body))
		}
	}
	for _, item := range []string{
		strings.Replace(guardianReplyFixture, `"output":`, `"call_id":"","output":`, 1),
		strings.Replace(guardianReplyFixture, `"output":`, `"call_id":null,"output":`, 1),
		strings.Replace(guardianReplyFixture, `"subagent_reply"`, `"anything"`, 1),
		strings.Replace(guardianReplyFixture, `"sealed"`, `""`, 1),
		strings.Replace(guardianReplyFixture, `/root/worker`, `/other`, 1),
		strings.Replace(guardianReplyFixture, `/root/worker`, `/root/../worker`, 1),
		`{"type":"function_call_output","namespace":"agent","name":"custom_source","call_id":"","output":"x"}`,
		`{"type":"function_call_output","namespace":"agent","name":"custom_source","call_id":"call_real","output":"x"}`,
		`{"type":"function_call_output","namespace":"agent","name":"custom_source","output":[]}`,
		`{"type":"function_call_output","namespace":"agent","name":123,"output":"x"}`,
		`{"type":"function_call_output","namespace":"agent","name":true,"output":"x"}`,
		`{"type":"function_call_output","namespace":"agent","name":{},"output":"x"}`,
		`{"type":"function_call_output","namespace":"other","name":"terminal_info","output":"x"}`,
	} {
		require.False(t, isCodexExternalContextItem(gjson.Parse(item)), item)
		var parsed map[string]any
		require.NoError(t, json.Unmarshal([]byte(item), &parsed))
		require.False(t, isCodexExternalContextMap(parsed), item)
	}
}
