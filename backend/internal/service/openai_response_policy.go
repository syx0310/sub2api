package service

import (
	"encoding/json"
	"net/http"
	"strconv"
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
	copyOpenAIResponseRetryHeaders(errorBody, source, nil)
}

func validOpenAIRetryAfter(raw string) bool {
	if len(raw) == 0 || len(raw) > 128 || strings.IndexFunc(raw, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return false
	}
	raw = strings.TrimSpace(raw)
	if _, err := strconv.ParseUint(raw, 10, 32); err == nil {
		return true
	}
	_, err := http.ParseTime(raw)
	return err == nil
}

// Only the public continuation contract is allowed through the structured
// error envelope. In particular, never forward arbitrary debug/token fields.
func copyOpenAIPublicMisalignmentDetails(dst map[string]any, source []byte) {
	value := gjson.GetBytes(source, "error.misalignment")
	if !value.IsObject() || len(value.Raw) > 32768 {
		return
	}
	details := map[string]any{}
	for _, field := range []string{"error_type", "detailed_explanation", "review_target"} {
		if v := value.Get(field); v.Type == gjson.String {
			details[field] = v.String()
		}
	}
	if message := value.Get("steer.message"); message.Type == gjson.String {
		details["steer"] = map[string]string{"message": message.String()}
	}
	if len(details) > 0 {
		dst["misalignment"] = details
	}
}

func copyOpenAIResponseRetryHeaders(errorBody map[string]any, source []byte, headers http.Header) {
	for _, path := range []string{"error.headers", "response.error.headers", "headers"} {
		var retryAfter string
		gjson.GetBytes(source, path).ForEach(func(key, value gjson.Result) bool {
			if strings.EqualFold(key.String(), "Retry-After") && value.Type == gjson.String &&
				validOpenAIRetryAfter(value.String()) {
				retryAfter = value.String()
			}
			return true
		})
		if retryAfter != "" {
			errorBody["headers"] = map[string]string{"Retry-After": retryAfter}
			return
		}
	}
	for name, values := range headers {
		if !strings.EqualFold(name, "Retry-After") {
			continue
		}
		for _, value := range values {
			if validOpenAIRetryAfter(value) {
				errorBody["headers"] = map[string]string{"Retry-After": value}
				return
			}
		}
	}
}
