package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// openAIWSMaxMessageBytesHeader is the WebSocket handshake response header the
// ChatGPT Codex backend uses to announce the largest message it accepts. The
// official Codex client reads the same header to decide when a request is too
// large for WebSocket.
const openAIWSMaxMessageBytesHeader = "x-codex-websocket-max-message-bytes"

const (
	// openAIWSUpstreamMessageLimitTTL bounds how long an announced limit is
	// trusted without a fresh handshake from the same account.
	openAIWSUpstreamMessageLimitTTL        = 24 * time.Hour
	openAIWSUpstreamMessageLimitMaxEntries = 4096
	// openAIWSUpstreamMessageLimitMargin leaves room for fields the gateway adds
	// to a client message before forwarding it upstream.
	openAIWSUpstreamMessageLimitMargin int64 = 1024 * 1024
	// openAIWSUpstreamMessageLimitMax rejects implausible header values.
	openAIWSUpstreamMessageLimitMax int64 = 1 << 30
)

// HTTP bridge threshold sources, reported in bridge logs.
const (
	openAIWSBridgeThresholdSourceDefault  = "default"
	openAIWSBridgeThresholdSourceConfig   = "config"
	openAIWSBridgeThresholdSourceUpstream = "upstream"
)

type openAIWSUpstreamMessageLimit struct {
	bytes      int64
	observedAt time.Time
	identity   string
}

// openAIWSUpstreamMessageLimitRegistry remembers the message limit announced
// by the most recent upstream handshake of each account. The HTTP bridge
// decision is made before an upstream connection is acquired, so it relies on
// limits observed by earlier handshakes.
type openAIWSUpstreamMessageLimitRegistry struct {
	mu     sync.RWMutex
	limits map[int64]openAIWSUpstreamMessageLimit
	timer  *time.Timer
	epoch  uint64
}

var openAIWSUpstreamMessageLimits = &openAIWSUpstreamMessageLimitRegistry{
	limits: make(map[int64]openAIWSUpstreamMessageLimit),
}

// parseOpenAIWSMaxMessageBytes returns the limit announced in handshake
// response headers, or false when the header is missing or invalid.
func parseOpenAIWSMaxMessageBytes(headers http.Header) (int64, bool) {
	if headers == nil {
		return 0, false
	}
	raw := strings.TrimSpace(headers.Get(openAIWSMaxMessageBytesHeader))
	if raw == "" {
		return 0, false
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 || value > openAIWSUpstreamMessageLimitMax {
		return 0, false
	}
	return value, true
}

// record stores the limit announced by a successful handshake. A handshake
// without a valid limit clears the stored value so the account falls back to
// the configured threshold.
func (r *openAIWSUpstreamMessageLimitRegistry) record(accountID int64, headers http.Header, now time.Time, identity ...string) {
	if r == nil || accountID <= 0 {
		return
	}
	limit, ok := parseOpenAIWSMaxMessageBytes(headers)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !ok {
		delete(r.limits, accountID)
		return
	}
	r.purgeLocked(now)
	if r.limits == nil {
		r.limits = make(map[int64]openAIWSUpstreamMessageLimit)
	}
	if _, exists := r.limits[accountID]; !exists && len(r.limits) >= openAIWSUpstreamMessageLimitMaxEntries {
		var oldestID int64
		var oldest time.Time
		for id, entry := range r.limits {
			if oldestID == 0 || entry.observedAt.Before(oldest) {
				oldestID, oldest = id, entry.observedAt
			}
		}
		delete(r.limits, oldestID)
	}
	entry := openAIWSUpstreamMessageLimit{bytes: limit, observedAt: now}
	if len(identity) > 0 {
		entry.identity = identity[0]
	}
	r.limits[accountID] = entry
	r.scheduleLocked()
}

func (r *openAIWSUpstreamMessageLimitRegistry) lookup(accountID int64, now time.Time, identity ...string) (int64, bool) {
	if r == nil || accountID <= 0 {
		return 0, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.limits[accountID]
	if !ok || now.Sub(entry.observedAt) >= openAIWSUpstreamMessageLimitTTL ||
		(len(identity) > 0 && entry.identity != identity[0]) {
		delete(r.limits, accountID)
		return 0, false
	}
	return entry.bytes, true
}

func recordOpenAIWSUpstreamMessageLimit(accountID int64, headers http.Header, identity ...string) {
	openAIWSUpstreamMessageLimits.record(accountID, headers, time.Now(), identity...)
}

// Hash configuration only; never store raw credentials in the capability cache.
func openAIWSMessageLimitIdentity(account *Account) string {
	if account == nil {
		return ""
	}
	// Type can change the default endpoint even with unchanged credentials.
	// UpdatedAt also changes on passive quota observations, so it is not a
	// configuration revision. Keep the identity stable across those observations.
	raw, err := json.Marshal(struct {
		Platform    string
		Type        string
		ProxyID     *int64
		Credentials map[string]any
	}{account.Platform, account.Type, account.ProxyID, account.Credentials})
	if err != nil {
		return "invalid"
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (r *openAIWSUpstreamMessageLimitRegistry) purgeLocked(now time.Time) {
	for id, entry := range r.limits {
		if now.Sub(entry.observedAt) >= openAIWSUpstreamMessageLimitTTL {
			delete(r.limits, id)
		}
	}
}

func (r *openAIWSUpstreamMessageLimitRegistry) scheduleLocked() {
	if r.timer != nil || len(r.limits) == 0 {
		return
	}
	epoch := r.epoch
	r.timer = time.AfterFunc(time.Minute, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.epoch != epoch {
			return
		}
		r.timer = nil
		r.purgeLocked(time.Now())
		r.scheduleLocked()
	})
}

func (r *openAIWSUpstreamMessageLimitRegistry) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.epoch++
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	clear(r.limits)
}

// openAIWSHTTPBridgeThreshold returns the first-message size from which an
// account's WebSocket session is bridged to HTTP, and where the value came
// from. A limit announced by the upstream handshake raises the threshold to
// just below that limit; an explicit http_bridge_threshold_bytes setting caps
// it. Without either, the historical default applies.
func (s *OpenAIGatewayService) openAIWSHTTPBridgeThreshold(account *Account) (int64, string) {
	configured := int64(0)
	if s != nil && s.cfg != nil {
		configured = s.cfg.Gateway.OpenAIWS.HTTPBridgeThresholdBytes
	}

	upstream := int64(0)
	if account != nil {
		if limit, ok := openAIWSUpstreamMessageLimits.lookup(account.ID, time.Now(), openAIWSMessageLimitIdentity(account)); ok {
			upstream = limit - openAIWSUpstreamMessageLimitMargin
			if upstream <= 0 {
				upstream = limit
			}
		}
	}

	switch {
	case upstream > 0 && (configured <= 0 || upstream < configured):
		return upstream, openAIWSBridgeThresholdSourceUpstream
	case configured > 0:
		return configured, openAIWSBridgeThresholdSourceConfig
	default:
		return openAIWSHTTPBridgeThresholdBytesDefault, openAIWSBridgeThresholdSourceDefault
	}
}

// SetOpenAIWSClientMaxMessageBytesHeader announces the gateway's client read
// limit in the WebSocket handshake response, so Codex clients stop before
// uploading a message the gateway would reject. It must be called before the
// connection is accepted.
func SetOpenAIWSClientMaxMessageBytesHeader(headers http.Header, readLimit int64) {
	if headers == nil || readLimit <= 0 {
		return
	}
	headers.Set(openAIWSMaxMessageBytesHeader, strconv.FormatInt(readLimit, 10))
}
