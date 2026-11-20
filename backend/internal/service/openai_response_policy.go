package service

import (
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"
)

// Codex classifies these request-scoped provider rejections as terminal even
// without an HTTP status. A misleading generic error type/message must not
// turn them into a transport retry or an account rate-limit failover. Capacity
// and quota errors deliberately remain under their existing retry policies.
func isOpenAIRequestPolicyCode(code string) bool {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "cyber_policy", "bio_policy", "misalignment_policy_violation", "invalid_prompt":
		return true
	default:
		return false
	}
}

func isOpenAIRequestPolicyError(payload []byte) bool {
	return isOpenAIRequestPolicyCode(gjson.GetBytes(payload, "error.code").String()) ||
		isOpenAIRequestPolicyCode(gjson.GetBytes(payload, "response.error.code").String())
}

// Share the bridge's public retry hint allowlist with HTTP terminal synthesis.
// Error details are protocol data; arbitrary headers can expose credentials.
func copyOpenAIResponseFailureMetadata(errorBody map[string]any, source []byte) {
	if !gjson.ValidBytes(source) {
		return
	}
	for _, field := range []string{"param", "misalignment"} {
		for _, prefix := range []string{"error.", "response.error."} {
			if value := gjson.GetBytes(source, prefix+field); value.Exists() {
				errorBody[field] = json.RawMessage(value.Raw)
				break
			}
		}
	}
	for _, path := range []string{"error.headers", "response.error.headers", "headers"} {
		var retryAfter string
		gjson.GetBytes(source, path).ForEach(func(key, value gjson.Result) bool {
			if strings.EqualFold(key.String(), "Retry-After") && value.Type == gjson.String &&
				len(value.String()) <= 128 && !strings.ContainsAny(value.String(), "\r\n") {
				retryAfter = value.String()
			}
			return true
		})
		if retryAfter != "" {
			errorBody["headers"] = map[string]string{"Retry-After": retryAfter}
			break
		}
	}
}
