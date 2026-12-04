//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestSanitizeOpenAIFailedEventsPreservesSafetyReviewDetails(t *testing.T) {
	const details = `{"error_type":"review","detailed_explanation":"Review this action","review_target":"opaque-review-id","steer":{"message":"User-confirmed continuation"},"future_field":{"value":1}}`
	for _, eventType := range []string{"response.failed", "error"} {
		for _, explicitType := range []bool{false, true} {
			t.Run(eventType+map[bool]string{false: "/event-line", true: "/body-type"}[explicitType], func(t *testing.T) {
				errorBody := `{"type":"invalid_request_error","code":"misalignment_policy_violation","message":"blocked","misalignment":` + details + "}"
				body, path := "{\"error\":"+errorBody+"}", "error.misalignment"
				if eventType == "response.failed" {
					body, path = "{\"response\":{\"id\":\"resp_review\",\"status\":\"failed\",\"error\":"+errorBody+"}}", "response.error.misalignment"
				}
				if explicitType {
					body = "{\"type\":\"" + eventType + "\"," + body[1:]
				}
				out, changed := sanitizeOpenAIResponseFailedEventForClient([]byte(body), eventType, false)
				require.False(t, changed)
				require.JSONEq(t, details, gjson.GetBytes(out, path).Raw)
				require.JSONEq(t, body, string(out))
			})
		}
	}
}
