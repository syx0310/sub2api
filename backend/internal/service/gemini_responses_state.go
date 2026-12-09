package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
	"go.uber.org/zap"
)

const (
	geminiResponsesStateDefaultTTL      = 24 * time.Hour
	geminiResponsesStateWriteTimeout    = 5 * time.Second
	geminiResponsesStateMaxPayloadBytes = 4 * 1024 * 1024 // 4 MiB
	geminiResponsesStateMaxIDBytes      = 256
	geminiResponsesLocalCacheMaxEntries = 256
	geminiResponsesLocalCacheMaxBytes   = 64 << 20
)

// ErrGeminiResponsesStateNotFound indicates no stored Responses state exists for
// the given previous_response_id (or it belongs to another tenant).
var ErrGeminiResponsesStateNotFound = errors.New("gemini responses state not found")

// GeminiResponsesStateCache is an optional GatewayCache capability backed by Redis
// in production. It persists conversation state across stateless Gemini /v1beta
// turns so /v1/responses requests with previous_response_id can replay history.
type GeminiResponsesStateCache interface {
	SetGeminiResponsesState(ctx context.Context, responseID string, payload []byte, ttl time.Duration) error
	GetGeminiResponsesState(ctx context.Context, responseID string) ([]byte, error)
}

type geminiResponsesStoredState struct {
	UserID   int64             `json:"user_id,omitempty"`
	APIKeyID int64             `json:"api_key_id,omitempty"`
	GroupID  int64             `json:"group_id"`
	Platform string            `json:"platform"`
	Items    []json.RawMessage `json:"items"`
}

type geminiResponsesLocalStateEntry struct {
	payload   []byte
	expiresAt time.Time
}

type geminiResponsesLocalStateStore struct {
	mu      sync.Mutex
	entries map[string]geminiResponsesLocalStateEntry
	bytes   int
	timer   *time.Timer
	closed  bool
}

func (s *geminiResponsesLocalStateStore) removeLocked(id string) {
	if entry, ok := s.entries[id]; ok {
		s.bytes -= len(entry.payload)
		delete(s.entries, id)
	}
}

func (s *geminiResponsesLocalStateStore) expireLocked(now time.Time) {
	for id, entry := range s.entries {
		if !now.Before(entry.expiresAt) {
			s.removeLocked(id)
		}
	}
}

func (s *geminiResponsesLocalStateStore) scheduleLocked() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.closed || len(s.entries) == 0 {
		return
	}
	var deadline time.Time
	for _, entry := range s.entries {
		if deadline.IsZero() || entry.expiresAt.Before(deadline) {
			deadline = entry.expiresAt
		}
	}
	delay := time.Until(deadline)
	if delay < time.Millisecond {
		delay = time.Millisecond
	}
	s.timer = time.AfterFunc(delay, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed {
			return
		}
		s.expireLocked(time.Now())
		s.scheduleLocked()
	})
}

func (s *geminiResponsesLocalStateStore) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	clear(s.entries)
	s.bytes = 0
}

func (s *GeminiMessagesCompatService) CloseResponsesState() {
	if s != nil {
		s.localResponsesState.Close()
	}
}

func (s *geminiResponsesLocalStateStore) Set(responseID string, payload []byte, ttl time.Duration) {
	if s == nil || responseID == "" || len(payload) == 0 || len(payload) > geminiResponsesStateMaxPayloadBytes {
		return
	}
	if ttl <= 0 {
		ttl = geminiResponsesStateDefaultTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if s.entries == nil {
		s.entries = make(map[string]geminiResponsesLocalStateEntry)
	}
	s.expireLocked(time.Now())
	s.removeLocked(responseID)
	for len(s.entries) >= geminiResponsesLocalCacheMaxEntries || s.bytes+len(payload) > geminiResponsesLocalCacheMaxBytes {
		var oldestKey string
		var oldest time.Time
		for key, entry := range s.entries {
			if oldestKey == "" || entry.expiresAt.Before(oldest) {
				oldestKey, oldest = key, entry.expiresAt
			}
		}
		if oldestKey == "" {
			return
		}
		s.removeLocked(oldestKey)
	}
	s.entries[responseID] = geminiResponsesLocalStateEntry{payload: bytes.Clone(payload), expiresAt: time.Now().Add(ttl)}
	s.bytes += len(payload)
	s.scheduleLocked()
}

func (s *geminiResponsesLocalStateStore) Get(responseID string) ([]byte, bool) {
	if s == nil || responseID == "" {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(time.Now())
	entry, ok := s.entries[responseID]
	if !ok || s.closed {
		return nil, false
	}
	return bytes.Clone(entry.payload), true
}

func geminiResponsesOwnerFromContext(c *gin.Context) openAIHTTPResponseOwner {
	if c == nil {
		return openAIHTTPResponseOwner{}
	}
	if raw, ok := c.Get(openAIHTTPResponseOwnerContextKey); ok {
		if owner, ok := raw.(openAIHTTPResponseOwner); ok && (owner.userID > 0 || owner.apiKeyID > 0) {
			return owner
		}
	}
	if raw, ok := c.Get("api_key"); ok {
		if key, ok := raw.(*APIKey); ok && key != nil {
			return openAIHTTPResponseOwner{userID: key.UserID, apiKeyID: key.ID}
		}
	}
	return openAIHTTPResponseOwner{}
}

func geminiResponsesOwnerAuthorized(stored geminiResponsesStoredState, caller openAIHTTPResponseOwner) bool {
	if stored.UserID > 0 {
		return caller.userID == stored.UserID
	}
	if stored.APIKeyID > 0 {
		return caller.apiKeyID == stored.APIKeyID
	}
	return false
}

func geminiResponsesStateScope(ctx context.Context, c *gin.Context) (int64, string) {
	if c != nil {
		if raw, ok := c.Get("api_key"); ok {
			if key, ok := raw.(*APIKey); ok && key != nil && key.GroupID != nil {
				platform := PlatformGemini
				if key.Group != nil {
					platform = key.Group.Platform
				}
				if ctx != nil {
					if resolved, ok := ResolvedTargetPlatformFromContext(ctx); ok {
						platform = resolved
					}
				}
				return *key.GroupID, platform
			}
		}
	}
	return 0, PlatformGemini
}

func (s *GeminiMessagesCompatService) loadGeminiResponsesState(
	ctx context.Context,
	c *gin.Context,
	responseID string,
) (*geminiResponsesStoredState, error) {
	responseID = strings.TrimSpace(responseID)
	if responseID == "" || len(responseID) > geminiResponsesStateMaxIDBytes {
		return nil, ErrGeminiResponsesStateNotFound
	}

	var payload []byte
	// Includes a possible local Get clone and JSON decoding. Held by this
	// request while the loaded items participate in replay, not just cache I/O.
	reserved := int64(geminiResponsesStateMaxPayloadBytes)
	if err := httputil.ReserveRequestBodyMemory(ctx, reserved); err != nil {
		return nil, err
	}
	retained := false
	defer func() {
		if !retained {
			httputil.ReleaseRequestBodyMemory(ctx, reserved)
		}
	}()
	if stateCache, ok := s.cache.(GeminiResponsesStateCache); ok && stateCache != nil {
		var err error
		payload, err = stateCache.GetGeminiResponsesState(ctx, responseID)
		if err != nil {
			if errors.Is(err, ErrGeminiResponsesStateNotFound) {
				return nil, ErrGeminiResponsesStateNotFound
			}
			logger.L().Warn("gemini_responses: failed to read state cache",
				zap.String("response_id", responseID),
				zap.Error(err),
			)
			return nil, err
		}
	} else {
		var found bool
		payload, found = s.localResponsesState.Get(responseID)
		if !found {
			return nil, ErrGeminiResponsesStateNotFound
		}
	}

	if len(payload) == 0 || len(payload) > geminiResponsesStateMaxPayloadBytes {
		return nil, ErrGeminiResponsesStateNotFound
	}
	httputil.ReleaseRequestBodyMemory(ctx, reserved-int64(len(payload)))
	reserved = int64(len(payload))
	if err := httputil.ReserveRequestBodyMemory(ctx, 5*int64(len(payload))); err != nil {
		return nil, err
	}
	reserved += 5 * int64(len(payload))

	var stored geminiResponsesStoredState
	if err := json.Unmarshal(payload, &stored); err != nil {
		return nil, ErrGeminiResponsesStateNotFound
	}

	caller := geminiResponsesOwnerFromContext(c)
	groupID, platform := geminiResponsesStateScope(ctx, c)
	if !geminiResponsesOwnerAuthorized(stored, caller) || stored.GroupID != groupID || stored.Platform != platform {
		return nil, ErrGeminiResponsesStateNotFound
	}
	retained = true
	return &stored, nil
}

func (s *GeminiMessagesCompatService) saveGeminiResponsesState(
	ctx context.Context,
	c *gin.Context,
	responseID string,
	resolvedInputItems []json.RawMessage,
	outputs []apicompat.ResponsesOutput,
) {
	responseID = strings.TrimSpace(responseID)
	if responseID == "" || len(responseID) > geminiResponsesStateMaxIDBytes {
		return
	}

	owner := geminiResponsesOwnerFromContext(c)
	if owner.userID <= 0 && owner.apiKeyID <= 0 {
		return
	}
	// Check raw history before serialization, and bound escaped output strings.
	estimate := int64(512 + 32*len(resolvedInputItems))
	for _, item := range resolvedInputItems {
		estimate += int64(len(item) + 5*(bytes.Count(item, []byte("<"))+bytes.Count(item, []byte(">"))+bytes.Count(item, []byte("&"))) + 3*(bytes.Count(item, []byte("\u2028"))+bytes.Count(item, []byte("\u2029"))))
		if estimate > geminiResponsesStateMaxPayloadBytes {
			return
		}
	}
	estimate += geminiResponsesJSONBound(reflect.ValueOf(outputs), geminiResponsesStateMaxPayloadBytes-estimate)
	if estimate > geminiResponsesStateMaxPayloadBytes {
		return
	}
	bufferCtx, release := httputil.WithRequestBodyMemoryScope(ctx)
	defer release()
	if err := httputil.ReserveRequestBodyMemory(bufferCtx, 4*estimate); err != nil {
		logger.L().Warn("gemini_responses: state write skipped: memory budget exhausted")
		return
	}
	outputItems := responsesOutputToInputItems(outputs)
	combined := make([]json.RawMessage, 0, len(resolvedInputItems)+len(outputItems))
	combined = append(combined, resolvedInputItems...)
	combined = append(combined, outputItems...)
	if len(combined) == 0 {
		return
	}

	groupID, platform := geminiResponsesStateScope(ctx, c)
	payload, err := json.Marshal(geminiResponsesStoredState{
		UserID:   owner.userID,
		APIKeyID: owner.apiKeyID,
		GroupID:  groupID,
		Platform: platform,
		Items:    combined,
	})
	if err != nil {
		return
	}
	if len(payload) > geminiResponsesStateMaxPayloadBytes {
		logger.L().Debug("gemini_responses: skipping state cache write because payload exceeds limit",
			zap.String("response_id", responseID),
			zap.Int("payload_bytes", len(payload)),
		)
		return
	}

	if stateCache, ok := s.cache.(GeminiResponsesStateCache); ok && stateCache != nil {
		// Detach from request cancellation so clients closing the connection right
		// after receiving response.completed do not abort Redis persistence.
		writeBaseCtx := context.Background()
		if ctx != nil {
			writeBaseCtx = context.WithoutCancel(ctx)
		}
		writeCtx, cancel := context.WithTimeout(writeBaseCtx, geminiResponsesStateWriteTimeout)
		defer cancel()
		if err := stateCache.SetGeminiResponsesState(writeCtx, responseID, payload, geminiResponsesStateDefaultTTL); err != nil {
			logger.L().Warn("gemini_responses: failed to write state cache",
				zap.String("response_id", responseID),
				zap.Error(err),
			)
		}
		return
	}
	s.localResponsesState.Set(responseID, payload, geminiResponsesStateDefaultTTL)
}

func (s *GeminiMessagesCompatService) resolveGeminiResponsesPreviousHistory(
	ctx context.Context,
	c *gin.Context,
	body []byte,
) (rewrittenBody []byte, resolvedInputItems []json.RawMessage, shouldStore bool, prevID string, err error) {
	shouldStore = true
	if storeVal := gjson.GetBytes(body, "store"); storeVal.Exists() && storeVal.Type == gjson.False {
		shouldStore = false
	}

	var currentInputRaw json.RawMessage
	if inputVal := gjson.GetBytes(body, "input"); inputVal.Exists() {
		currentInputRaw = json.RawMessage(inputVal.Raw)
	}
	currentItems, err := normalizeResponsesInputToItems(currentInputRaw)
	if err != nil {
		return nil, nil, shouldStore, "", err
	}

	prevID = strings.TrimSpace(gjson.GetBytes(body, "previous_response_id").String())
	if prevID == "" {
		return body, currentItems, shouldStore, "", nil
	}

	stored, err := s.loadGeminiResponsesState(ctx, c, prevID)
	if err != nil {
		return nil, nil, shouldStore, prevID, err
	}

	combined := make([]json.RawMessage, 0, len(stored.Items)+len(currentItems))
	combined = append(combined, stored.Items...)
	combined = append(combined, currentItems...)
	// The new input already belongs to ingress, but marshaling/patching replay
	// needs additional copies. Reserve before those allocations.
	if err := httputil.ReserveRequestBodyMemory(ctx, 8*int64(len(body)+ResponsesWSBridgeReplayItemsBytes(stored.Items))); err != nil {
		return nil, nil, shouldStore, prevID, err
	}

	combinedJSON, err := json.Marshal(combined)
	if err != nil {
		return nil, nil, shouldStore, prevID, err
	}

	updated, err := sjson.SetRawBytes(body, "input", combinedJSON)
	if err != nil {
		return nil, nil, shouldStore, prevID, err
	}
	updated, err = sjson.DeleteBytes(updated, "previous_response_id")
	if err != nil {
		return nil, nil, shouldStore, prevID, err
	}

	return updated, combined, shouldStore, prevID, nil
}

func normalizeResponsesInputToItems(inputRaw json.RawMessage) ([]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(inputRaw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	switch trimmed[0] {
	case '"':
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return nil, err
		}
		itemBytes, err := json.Marshal(map[string]any{
			"type":    "message",
			"role":    "user",
			"content": text,
		})
		if err != nil {
			return nil, err
		}
		return []json.RawMessage{itemBytes}, nil
	case '[':
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, err
		}
		return items, nil
	case '{':
		return []json.RawMessage{append([]byte(nil), trimmed...)}, nil
	default:
		return nil, errors.New("invalid responses input format")
	}
}

func responsesOutputToInputItems(outputs []apicompat.ResponsesOutput) []json.RawMessage {
	items := make([]json.RawMessage, 0, len(outputs))
	for _, out := range outputs {
		switch out.Type {
		case "message":
			if out.Role == "" {
				out.Role = "assistant"
			}
			if len(out.Content) == 0 {
				continue
			}
		case "function_call", "custom_tool_call", "tool_search_call", "web_search_call", "reasoning":
		default:
			continue
		}
		// Reuse the wire encoder so IDs, namespaces and grounding annotations are
		// retained verbatim rather than rebuilding a lossy subset of the output.
		if raw, err := json.Marshal(out); err == nil {
			items = append(items, raw)
		}
	}
	return items
}

// The strongly typed output tree has no cycles. Count before MarshalJSON's
// temporary buffer, including JSON escaping and container overhead.
func geminiResponsesJSONBound(v reflect.Value, limit int64) int64 {
	if !v.IsValid() {
		return 4
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return 4
		}
		return geminiResponsesJSONBound(v.Elem(), limit)
	case reflect.String:
		n := int64(2)
		for _, r := range v.String() {
			switch {
			case r == '"' || r == '\\':
				n += 2
			case r < 0x20 || r == '<' || r == '>' || r == '&' || r == '\u2028' || r == '\u2029' || r == utf8.RuneError:
				n += 6
			default:
				n += int64(utf8.RuneLen(r))
			}
			if n > limit {
				return n
			}
		}
		return n
	case reflect.Slice, reflect.Array:
		n := int64(2)
		for i := 0; i < v.Len(); i++ {
			n += geminiResponsesJSONBound(v.Index(i), limit-n) + 1
			if n > limit {
				return n
			}
		}
		return n
	case reflect.Struct:
		n := int64(2)
		for i := 0; i < v.NumField(); i++ {
			n += int64(len(v.Type().Field(i).Name)+8) + geminiResponsesJSONBound(v.Field(i), limit-n)
			if n > limit {
				return n
			}
		}
		return n
	default:
		return 32
	}
}
