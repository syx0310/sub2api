//go:build unit

package service

import (
	"fmt"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGPT63PersistentRenewalPolicy(t *testing.T) {
	const renewal = `{"experimental":{"persistent":{"deadline":"24h"},"other":true},"summary":"auto"}`
	for _, top := range []string{`{}`, renewal} {
		body := []byte(fmt.Sprintf(`{"model":"gpt-6.3-astra","reasoning":%s,"tools":[{"type":"clock"}],"input":[{"type":"configuration_update","reasoning":{"effort":"low"}},{"type":"function_call_output","call_id":"call_1","output":"done"},{"type":"configuration_update","reasoning":%s,"text":{"format":{"type":"json_object"}}}]}`, top, renewal))
		unlimited, changed, err := ApplyReasoningEffortPolicy(body, "", nil, "deny")
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, body, unlimited)
		denied, changed, err := ApplyReasoningEffortPolicy(body, "max", nil, "deny")
		require.True(t, IsReasoningEffortPolicyDenied(err))
		require.False(t, changed)
		require.Equal(t, body, denied)
		out, changed, err := ApplyReasoningEffortPolicy(body, "high", nil, "downgrade")
		require.NoError(t, err)
		require.True(t, changed)
		require.NotContains(t, string(out), "persistent")
		require.Equal(t, "high", gjson.GetBytes(out, "input.2.reasoning.effort").String())
		for _, path := range []string{"input.0", "input.1", "input.2.text", "input.2.reasoning.experimental.other", "input.2.reasoning.summary", "tools"} {
			require.Equal(t, gjson.GetBytes(body, path).Raw, gjson.GetBytes(out, path).Raw, path)
		}
		again, changed, err := ApplyReasoningEffortPolicy(out, "high", nil, "downgrade")
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, out, again)
	}
}

func TestGPT63HTTPMappedConfigurationPolicy(t *testing.T) {
	ctx := WithOpenAIReasoningEffortPolicy(t.Context(), "medium", nil, "downgrade")
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	preset := []byte(`{"model":"public","reasoning":{"effort":"ultra"}}`)
	out, changed, err := enforceOpenAIGPT63PersistentCeilingFromContext(ctx, account, openai.GPT63AstraModelID, preset)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, "medium", gjson.GetBytes(out, "reasoning.effort").Str)
	// A superseded update must not rewrite the pinned baseline, trigger
	// denial or affect the next compacted window.
	for _, last := range []string{`{"type":"configuration_update","reasoning":{"effort":"low"}}`, `{"type":"compaction","encrypted_content":"opaque"}`} {
		history := []byte(`{"model":"gpt-6.3-astra","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":{"effort":"disabled"}},{"role":"user","content":"next"},` + last + `]}`)
		after, changed, err := ApplyReasoningEffortPolicy(history, "high", nil, "deny")
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, history, after)
	}
	for _, raw := range []string{`{"effort":"disabled"}`, `{"experimental":{"persistent":{"deadline":"24h"}}}`} {
		body := []byte(fmt.Sprintf(`{"model":"public","input":[{"type":"configuration_update","reasoning":%s}]}`, raw))
		in, changed, err := ApplyOpenAIIngressEffortPolicy(body, "medium", nil, "downgrade")
		require.NoError(t, err)
		require.False(t, changed)
		out, changed, err := enforceOpenAIGPT63PersistentCeilingFromContext(ctx, account, openai.GPT63AstraModelID, in)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, "medium", gjson.GetBytes(out, "input.0.reasoning.effort").Str)
		_, _, err = enforceOpenAIGPT63PersistentCeilingFromContext(ctx, account, "gpt-6-astra", in)
		require.True(t, IsReasoningEffortPolicyDenied(err))
	}
}

func TestGPT63MappedWSContinuationAndCeiling(t *testing.T) {
	const model = openai.GPT63AstraModelID
	for _, update := range []string{`{"effort":"disabled"}`, `{"experimental":{"persistent":{"deadline":"24h"}}}`} {
		s := reasoningTestSession()
		frame := []byte(fmt.Sprintf(`{"model":"public","reasoning":{"effort":"low"},"input":[{"type":"configuration_update","reasoning":%s},{"role":"user","content":"task"}]}`, update))
		out, state, err := s.prepare(frame, "public", nil, model)
		require.NoError(t, err)
		require.Equal(t, frame, out)
		s.activate(state, out, model, "public")
		completeReasoningTestFrame(s, "resp_parent")
		next := []byte(`{"previous_response_id":"resp_parent","reasoning":{"effort":"low"},"input":[{"role":"user","content":"continue"}]}`)
		hooks := &OpenAIWSIngressHooks{MaxReasoningEffort: "high", MaxReasoningEffortOverLimit: "deny"}
		_, _, err = s.prepare(next, "public", hooks, model)
		require.True(t, IsReasoningEffortPolicyDenied(err))
		hooks.MaxReasoningEffortOverLimit = "downgrade"
		for _, input := range [][]byte{frame, next} {
			out, state, err = s.prepare(input, "public", hooks, model)
			require.NoError(t, err)
			require.Equal(t, "low", gjson.GetBytes(out, "reasoning.effort").String())
			require.Equal(t, "high", gjson.GetBytes(out, "input.0.reasoning.effort").String())
			require.Equal(t, gjson.GetBytes(input, "previous_response_id").Str, gjson.GetBytes(out, "previous_response_id").Str)
			s.activate(state, out, model, "public")
			require.Equal(t, "high", s.active.Load().effective)
		}
	}
}
