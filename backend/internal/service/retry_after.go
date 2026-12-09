package service

import (
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// defaultRetryAfterMaxSeconds is the safe default for the downstream
// Retry-After header. Upstream cooldown windows can be hours long; a client
// that sleeps that long after a transient failure is effectively down.
const defaultRetryAfterMaxSeconds = 300

// DownstreamRetryAfterMaxSeconds resolves the configured Retry-After cap,
// falling back to the built-in default when the config is missing or invalid.
func DownstreamRetryAfterMaxSeconds(cfg *config.Config) int {
	if cfg != nil && cfg.Gateway.RetryAfterMaxSeconds > 0 {
		return cfg.Gateway.RetryAfterMaxSeconds
	}
	return defaultRetryAfterMaxSeconds
}

// UpstreamRateLimitRetryAfterSeconds derives an integer Retry-After value from
// an explicit upstream rate-limit response (HTTP 429). The value is rounded up
// to whole seconds and capped at maxSeconds.
//
// The policy is deliberately narrow: only a 429 that is not capacity shedding
// qualifies. Providers advertise multi-minute retry windows for
// server_is_overloaded / capacity-shed responses, and clients that honor them
// sleep through what is usually a short blip (#8560, #8938). Generic 5xx
// responses are ignored for the same reason.
func UpstreamRateLimitRetryAfterSeconds(statusCode int, headers http.Header, body []byte, maxSeconds int) (int, bool) {
	if statusCode != http.StatusTooManyRequests {
		return 0, false
	}
	if isOpenAIRequestScopedCapacityShed(ExtractUpstreamErrorMessage(body), body) {
		return 0, false
	}
	delay, ok := parseUpstreamRetryAfterDelay(headers, body)
	if !ok || delay <= 0 {
		return 0, false
	}
	if maxSeconds <= 0 {
		maxSeconds = defaultRetryAfterMaxSeconds
	}
	seconds := int(math.Ceil(delay.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	if seconds > maxSeconds {
		seconds = maxSeconds
	}
	return seconds, true
}

// SetUpstreamRateLimitRetryAfter mirrors an upstream rate-limit hint onto the
// downstream response headers. It is a no-op for non-rate-limit statuses and
// for capacity-shed responses.
func SetUpstreamRateLimitRetryAfter(c *gin.Context, statusCode int, headers http.Header, body []byte, cfg *config.Config) {
	if c == nil {
		return
	}
	if seconds, ok := UpstreamRateLimitRetryAfterSeconds(statusCode, headers, body, DownstreamRetryAfterMaxSeconds(cfg)); ok {
		c.Header("Retry-After", strconv.Itoa(seconds))
	}
}

// parseUpstreamRetryAfterDelay reads the first usable retry hint from the
// response headers, then from the response body (some OpenAI-compatible
// upstreams only expose it there). Both second and millisecond variants are
// supported.
func parseUpstreamRetryAfterDelay(headers http.Header, body []byte) (time.Duration, bool) {
	type retryAfterValue struct {
		raw          string
		milliseconds bool
	}
	values := make([]retryAfterValue, 0, 6)
	if headers != nil {
		values = append(values,
			retryAfterValue{raw: headers.Get("Retry-After")},
			retryAfterValue{raw: headers.Get("Retry-After-Ms"), milliseconds: true},
		)
	}
	values = append(values,
		retryAfterValue{raw: openAIErrorRetryHeader(body, "error.headers", "Retry-After")},
		retryAfterValue{raw: openAIErrorRetryHeader(body, "response.error.headers", "Retry-After")},
		retryAfterValue{raw: openAIErrorRetryHeader(body, "error.headers", "Retry-After-Ms"), milliseconds: true},
		retryAfterValue{raw: openAIErrorRetryHeader(body, "response.error.headers", "Retry-After-Ms"), milliseconds: true},
	)
	for _, value := range values {
		raw := strings.TrimSpace(value.raw)
		if raw == "" {
			continue
		}
		if value.milliseconds {
			if millis, err := strconv.ParseFloat(raw, 64); err == nil && millis > 0 {
				if delay, ok := openAIRetryDuration(millis, time.Millisecond); ok {
					return delay, true
				}
			}
			continue
		}
		if seconds, err := strconv.ParseFloat(raw, 64); err == nil && seconds > 0 {
			if delay, ok := openAIRetryDuration(seconds, time.Second); ok {
				return delay, true
			}
		}
		if resetAt, err := http.ParseTime(raw); err == nil {
			if delay := time.Until(resetAt); delay > 0 {
				return delay, true
			}
		}
	}
	return 0, false
}

func openAIErrorRetryHeader(body []byte, path, name string) string {
	var value string
	gjson.GetBytes(body, path).ForEach(func(key, val gjson.Result) bool {
		if strings.EqualFold(key.String(), name) {
			if val.IsArray() {
				val = val.Get("0")
			}
			value = val.String()
			return false
		}
		return true
	})
	return value
}

func openAIRetryDuration(value float64, unit time.Duration) (time.Duration, bool) {
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	if value >= float64(math.MaxInt64)/float64(unit) {
		return time.Duration(math.MaxInt64), true
	}
	return time.Duration(value * float64(unit)), true
}

// ceilRetryAfterSeconds converts a recovery duration into whole seconds,
// applying the downstream cap. It returns 0 when the duration is unknown or
// already elapsed, so callers can omit the header instead of guessing.
func ceilRetryAfterSeconds(delay time.Duration, maxSeconds int) int {
	if delay <= 0 {
		return 0
	}
	if maxSeconds <= 0 {
		maxSeconds = defaultRetryAfterMaxSeconds
	}
	seconds := int(math.Ceil(delay.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	if seconds > maxSeconds {
		seconds = maxSeconds
	}
	return seconds
}
