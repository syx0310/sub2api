package apicompat

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestChatToolSlotsSparseMixedAndInterleavedIDs(t *testing.T) {
	state := NewChatCompletionsToResponsesStreamState("compatible")
	events := feedChatChunks(t, state, []string{
		`{"choices":[{"delta":{"tool_calls":[{"index":900000,"id":"A","function":{"name":"a","arguments":"{\"v\":"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"id":"B","function":{"name":"b","arguments":"{}"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"id":"A","function":{"arguments":"1"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":900000,"function":{"arguments":"}"}}]},"finish_reason":"tool_calls"}]}`,
	})
	require.NoError(t, state.ValidateToolCallArguments())
	events = append(events, FinalizeChatCompletionsResponsesStream(state)...)
	calls := doneFunctionCalls(events)
	require.Len(t, calls, 2)
	require.Equal(t, "A", calls[0].CallID)
	require.JSONEq(t, `{"v":1}`, calls[0].Arguments)
	require.Equal(t, "B", calls[1].CallID)
	require.JSONEq(t, `{}`, calls[1].Arguments)
}

func TestChatToolSlotsRejectAmbiguousIdentity(t *testing.T) {
	for _, fragment := range []string{
		`{"function":{"arguments":"bad"}}`,
		`{"index":1,"id":"A","function":{"arguments":"bad"}}`,
		`{"index":-1,"id":"C","function":{}}`,
	} {
		state := NewChatCompletionsToResponsesStreamState("compatible")
		events := feedChatChunks(t, state, []string{
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"A","function":{"name":"a","arguments":"{}"}},{"index":1,"id":"B","function":{"name":"b","arguments":"{}"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[` + fragment + `]}}]}`,
		})
		require.Error(t, state.ValidateToolCallArguments())
		require.Equal(t, "response.failed", events[len(events)-1].Type)
		require.Empty(t, FinalizeChatCompletionsResponsesStream(state))
		require.Equal(t, "{}", state.ToolCalls[0].Function.Arguments)
		require.Equal(t, "{}", state.ToolCalls[1].Function.Arguments)
	}
}

func TestAppendAssistantPreservesStructuredContent(t *testing.T) {
	left := json.RawMessage(`[{"type":"image_url","image_url":{"url":"https://example.test/image"}},{"type":"refusal","refusal":"no"}]`)
	right := json.RawMessage(`"commentary"`)
	messages := appendAssistantMessage([]ChatMessage{{Role: "assistant", Content: left}}, ChatMessage{Role: "assistant", Content: right})
	require.Len(t, messages, 1)
	require.JSONEq(t, `[{"type":"image_url","image_url":{"url":"https://example.test/image"}},{"type":"refusal","refusal":"no"},{"type":"text","text":"commentary"}]`, string(messages[0].Content))
	for _, role := range []string{"user", "tool"} {
		require.Len(t, appendAssistantMessage([]ChatMessage{{Role: role, Content: left}}, ChatMessage{Role: "assistant", Content: right}), 2)
	}
}

func TestResponsesArgumentsPreserveObjectNumbersRejectScalars(t *testing.T) {
	var item ResponsesInputItem
	require.NoError(t, json.Unmarshal([]byte(`{"type":"function_call","arguments":{"id":9007199254740993}}`), &item))
	require.Equal(t, `{"id":9007199254740993}`, item.Arguments)
	for _, args := range []string{`[]`, `42`, `true`} {
		require.Error(t, json.Unmarshal([]byte(`{"type":"function_call","arguments":`+args+`}`), &item))
	}
}

func TestResponsesNamespaceExplicitChoiceSurvivesChatConversion(t *testing.T) {
	var req ResponsesRequest
	require.NoError(t, json.Unmarshal([]byte(`{"model":"compatible","input":[{"type":"additional_tools","tools":[{"type":"namespace","name":"shell","tools":[{"type":"function","name":"echo","parameters":{"type":"object"}}]}]},{"role":"user","content":"hi"}],"tool_choice":{"type":"function","namespace":"shell","name":"echo"}}`), &req))
	converted, err := ResponsesToChatCompletionsRequest(&req)
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"function","function":{"name":"shell__echo"}}`, string(converted.ToolChoice))
}
