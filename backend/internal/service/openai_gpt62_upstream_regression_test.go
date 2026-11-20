//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

// Upstream v0.2.23 regressions, using the fork's frozen pricing helper.
func TestGPT62RecordUsageUsesRequestPricingAt(t *testing.T) {
	for _, withResolver := range []bool{false, true} {
		for _, at := range []time.Time{time.Date(2027, 3, 1, 7, 59, 59, 0, time.UTC), time.Date(2027, 3, 1, 8, 0, 0, 0, time.UTC)} {
			repo := &openAIRecordUsageLogRepoStub{inserted: true}
			svc := newOpenAIRecordUsageServiceForTest(repo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
			if withResolver {
				svc.resolver = NewModelPricingResolver(nil, svc.billingService)
			} else {
				svc.resolver = nil
			}
			tier := "ultrafast"
			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result: &OpenAIForwardResult{RequestID: fmt.Sprint(at.Unix(), withResolver), Model: "gpt-6.2-sol", UpstreamModel: "gpt-6.2-sol", ServiceTier: &tier, Usage: OpenAIUsage{InputTokens: 1000, OutputTokens: 500}},
				APIKey: &APIKey{ID: 1007, GroupID: i64p(17), Group: &Group{ID: 17, RateMultiplier: 1, SubscriptionType: SubscriptionTypeSubscription}},
				User:   &User{ID: 2007}, Account: &Account{ID: 3007, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}, PricingAt: at,
			})
			require.NoError(t, err)
			require.NotNil(t, repo.lastLog)
			require.InDelta(t, (1000*2e-6+500*10e-6)*openAIUltrafastMultiplierAt("gpt-6.2-sol", at), repo.lastLog.TotalCost, 1e-12)
			require.WithinDuration(t, time.Now(), repo.lastLog.CreatedAt, time.Minute)
		}
	}
}

func TestGPT62ResponsesToChatDropsSamplingAfterMapping(t *testing.T) {
	account := passthroughArgsFallbackAccount()
	account.Credentials["model_mapping"] = map[string]any{"public": "gpt-6.2-astra"}
	body := []byte(`{"model":"public","input":"hi","temperature":0.3,"top_p":0.8,"reasoning":{"effort":"max"}}`)
	captured := &httpUpstreamRecorder{err: errors.New("capture outbound request")}
	svc := &OpenAIGatewayService{cfg: passthroughArgsTestConfig(), httpUpstream: captured}
	_, err := svc.forwardResponsesViaRawChatCompletions(context.Background(), adaptiveProtocolTestContext("/v1/responses", body), account, body, time.Now())
	require.Error(t, err)
	var outbound map[string]any
	require.NoError(t, json.Unmarshal(captured.lastBody, &outbound))
	require.Equal(t, "gpt-6.2-astra", outbound["model"])
	require.Equal(t, "max", outbound["reasoning_effort"])
	require.NotContains(t, outbound, "temperature")
	require.NotContains(t, outbound, "top_p")
}
