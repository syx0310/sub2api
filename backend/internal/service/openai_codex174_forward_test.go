//go:build unit

package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestCodexGuardianInvalidCipherNeverRetriesWithLessHistory(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		s := newAstraOAuthSetup(t, passthrough)
		SetOpenAIClientTransport(s.c, OpenAIClientTransportHTTP)
		s.upstream.resp = &http.Response{StatusCode: 400, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"invalid_encrypted_content","type":"invalid_request_error","message":"Invalid encrypted content"}}`))}
		body := []byte(`{"model":"gpt-6.2-sol","input":[` + guardianReplyFixture + `,{"type":"reasoning","summary":[],"encrypted_content":"ambiguous"}]}`)
		_, err := s.svc.Forward(context.Background(), s.c, s.account, body)
		require.Error(t, err)
		require.Len(t, s.upstream.requests, 1)
		require.JSONEq(t, gjson.GetBytes(body, "input").Raw, gjson.GetBytes(s.upstream.lastBody, "input").Raw)
	}
}

func TestResponsesCapabilityPreservesForkEffortAndThirdParties(t *testing.T) {
	for _, model := range []string{"gpt-6.1-sol", "gpt-6.1-terra", "gpt-6.2-sol", "gpt-6.2-astra"} {
		for _, effort := range []string{"none", "minimal"} {
			for _, official := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/official=%v", model, effort, official), func(t *testing.T) {
					body := []byte(fmt.Sprintf(`{"model":%q,"input":"hi","reasoning":{"effort":%q},"tools":[{"type":"function","name":"f","parameters":{"type":"object"}}]}`, model, effort))
					account := forceChatResponsesFallbackAccount()
					if official {
						account.Credentials["base_url"] = "https://api.openai.com"
					}
					upstream := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"c1","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))}}
					svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), accountRepo: &accountRepoStub{}, httpUpstream: upstream}
					c, _ := newSolToolsFallbackContext(string(body))
					_, err := svc.forwardResponsesViaRawChatCompletions(context.Background(), c, account, body, time.Now())
					if official {
						var failure *UpstreamFailoverError
						require.ErrorAs(t, err, &failure)
						require.False(t, failure.ShouldReportAccountScheduleFailure())
						require.Empty(t, upstream.requests)
					} else {
						require.NoError(t, err)
						require.Equal(t, "low", gjson.GetBytes(upstream.lastBody, "reasoning_effort").String())
						require.Len(t, gjson.GetBytes(upstream.lastBody, "tools").Array(), 1)
					}
				})
			}
		}
	}
}

func TestResponsesExplicitChoiceConflictDoesNotFailover(t *testing.T) {
	body := `{"model":"gpt-6.2-sol","input":"hi","tool_choice":{"type":"function","name":"missing"},"tools":[{"type":"function","name":"f"}]}`
	c, rec := newSolToolsFallbackContext(body)
	svc := &OpenAIGatewayService{accountRepo: &accountRepoStub{}, httpUpstream: &httpUpstreamRecorder{}}
	_, err := svc.forwardResponsesViaRawChatCompletions(context.Background(), c, officialToolsFallbackTestAccount(), []byte(body), time.Now())
	require.ErrorContains(t, err, "explicit tool_choice")
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestResponsesNativeContextAndAllowedToolsFailOverBeforeConversion(t *testing.T) {
	for _, body := range []string{
		`{"model":"compatible","input":[` + guardianReplyFixture + `]}`,
		`{"model":"compatible","input":"hi","tools":[{"type":"function","name":"f"}],"tool_choice":{"type":"allowed_tools","mode":"auto","tools":[{"type":"function","name":"f"}]}}`,
	} {
		c, _ := newSolToolsFallbackContext(body)
		upstream := &httpUpstreamRecorder{}
		svc := &OpenAIGatewayService{accountRepo: &accountRepoStub{}, httpUpstream: upstream}
		_, err := svc.forwardResponsesViaRawChatCompletions(context.Background(), c, forceChatResponsesFallbackAccount(), []byte(body), time.Now())
		var failover *UpstreamFailoverError
		require.ErrorAs(t, err, &failover)
		require.False(t, failover.ShouldReportAccountScheduleFailure())
		require.False(t, c.Writer.Written())
		require.Empty(t, upstream.requests)
	}
}

func TestResponsesInvalidAllowedToolsIsNotCapabilityFailover(t *testing.T) {
	for _, selection := range []string{`null`, `{}`, `{"type":"allowed_tools"}`, `{"type":"function","name":"missing"}`} {
		body := `{"model":"gpt-6.2-sol","input":"hi","tools":[{"type":"function","name":"f"}],"tool_choice":{"type":"allowed_tools","mode":"auto","tools":[` + selection + `]}}`
		c, rec := newSolToolsFallbackContext(body)
		svc := &OpenAIGatewayService{accountRepo: &accountRepoStub{}, httpUpstream: &httpUpstreamRecorder{}}
		_, err := svc.forwardResponsesViaRawChatCompletions(context.Background(), c, officialToolsFallbackTestAccount(), []byte(body), time.Now())
		require.Error(t, err)
		require.True(t, c.Writer.Written())
		require.Equal(t, http.StatusBadRequest, rec.Code)
	}
}
