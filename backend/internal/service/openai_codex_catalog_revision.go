package service

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const codexCatalogRevisionContextKey = "codex_final_catalog_revision"
const maxCodexCatalogRevisions = 512

type codexCatalogRevisionKey struct {
	keyID, groupID    int64
	groupUpdatedAt    int64
	version, platform string
}
type codexCatalogRevision struct {
	etag    string
	expires time.Time
}
type codexCatalogRevisionCache struct {
	mu      sync.Mutex
	entries map[codexCatalogRevisionKey]codexCatalogRevision
}

// Bind the connection to immutable IDs, not the caller's mutable key/group.
type codexCatalogRevisionBinding struct {
	cache *codexCatalogRevisionCache
	scope codexCatalogRevisionKey
}

// Only final, group-filtered catalog revisions enter this bounded hint cache.
// No bodies, credentials, per-account ETags or upstream I/O are involved.
func codexCatalogRevisionScope(key *APIKey, version, platform string) (codexCatalogRevisionKey, bool) {
	version = NormalizeCodexClientVersion(version)
	if key == nil || key.ID <= 0 || key.Group == nil || version == "" {
		return codexCatalogRevisionKey{}, false
	}
	if platform == "" {
		platform = key.Group.Platform
	}
	return codexCatalogRevisionKey{key.ID, key.Group.ID, key.Group.UpdatedAt.UnixNano(), version, platform}, true
}

func (s *OpenAIGatewayService) RememberCodexCatalogRevision(key *APIKey, version, platform, etag string) {
	scope, ok := codexCatalogRevisionScope(key, version, platform)
	if s == nil || !ok || len(etag) == 0 || len(etag) > 256 || strings.ContainsAny(etag, "\r\n") {
		return
	}
	_, seconds := codexModelsCacheSeconds(key.Group.CodexModelsManifestConfig)
	if seconds <= 0 {
		return
	}
	// This is a hint, not another directory cache. Do not advertise an old
	// revision indefinitely even when administrators extend the source TTL.
	if seconds > 300 {
		seconds = 300
	}
	now := time.Now()
	c := &s.codexCatalogRevisions
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[codexCatalogRevisionKey]codexCatalogRevision)
	}
	for k, v := range c.entries {
		if !now.Before(v.expires) {
			delete(c.entries, k)
		}
	}
	if _, exists := c.entries[scope]; !exists && len(c.entries) >= maxCodexCatalogRevisions {
		var oldest codexCatalogRevisionKey
		var expiry time.Time
		for k, v := range c.entries {
			if expiry.IsZero() || v.expires.Before(expiry) {
				oldest, expiry = k, v.expires
			}
		}
		delete(c.entries, oldest)
	}
	c.entries[scope] = codexCatalogRevision{strings.Clone(etag), now.Add(time.Duration(seconds) * time.Second)}
}

func (s *OpenAIGatewayService) CachedCodexCatalogRevision(key *APIKey, version, platform string) string {
	scope, ok := codexCatalogRevisionScope(key, version, platform)
	if s == nil || !ok {
		return ""
	}
	return s.codexCatalogRevisions.lookup(scope)
}

func (c *codexCatalogRevisionCache) lookup(scope codexCatalogRevisionKey) string {
	if c == nil {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, exists := c.entries[scope]
	if !exists || !time.Now().Before(v.expires) {
		delete(c.entries, scope)
		return ""
	}
	return v.etag
}

// BindCodexCatalogRevisionHint keeps the handshake header fixed, while each
// metadata event reads the latest unexpired final ETag within that same scope.
// The lookup is bounded local memory only: no database or upstream requests.
func (s *OpenAIGatewayService) BindCodexCatalogRevisionHint(c *gin.Context, key *APIKey, version, platform string) {
	if c == nil {
		return
	}
	scope, ok := codexCatalogRevisionScope(key, version, platform)
	if s == nil || !ok {
		SetCodexCatalogRevisionHint(c, "")
		return
	}
	binding := codexCatalogRevisionBinding{cache: &s.codexCatalogRevisions, scope: scope}
	SetCodexCatalogRevisionHint(c, binding.cache.lookup(binding.scope))
	c.Set(codexCatalogRevisionContextKey, binding)
}

// Capture once for the HTTP response / downstream WS handshake. A new
// connection may observe a new revision; reusing one never changes its scope.
func SetCodexCatalogRevisionHint(c *gin.Context, etag string) {
	if c == nil {
		return
	}
	c.Set(codexCatalogRevisionContextKey, etag)
	c.Writer.Header().Del("x-models-etag")
	if etag != "" {
		c.Header("x-models-etag", etag)
	}
}

func CodexCatalogClientVersion(r *http.Request) string {
	if r == nil {
		return ""
	}
	if version := NormalizeCodexClientVersion(r.Header.Get("version")); version != "" {
		return version
	}
	return NormalizeCodexClientVersion(openai.CodexUserAgentVersion(r.UserAgent()))
}

// Strip account-scoped hints, including when an administrator's response
// header allowlist includes x-models-etag. The local hint already on dst stays.
func withoutUpstreamCodexCatalogRevision(headers http.Header) http.Header {
	for name := range headers {
		if strings.EqualFold(name, "x-models-etag") {
			copy := headers.Clone()
			for k := range copy {
				if strings.EqualFold(k, "x-models-etag") {
					delete(copy, k)
				}
			}
			return copy
		}
	}
	return headers
}

func normalizeCodexCatalogMetadataEvent(c *gin.Context, data []byte) []byte {
	if gjson.GetBytes(data, "type").String() != "codex.response.metadata" {
		return data
	}
	headers := gjson.GetBytes(data, "headers")
	if !headers.IsObject() {
		return data
	}
	var names []string
	headers.ForEach(func(k, _ gjson.Result) bool {
		if strings.EqualFold(k.String(), "x-models-etag") {
			names = append(names, k.String())
		}
		return true
	})
	if len(names) == 0 {
		return data
	}
	etag := ""
	if c != nil {
		value, _ := c.Get(codexCatalogRevisionContextKey)
		switch hint := value.(type) {
		case codexCatalogRevisionBinding:
			etag = hint.cache.lookup(hint.scope)
		case string:
			etag = hint
		}
	}
	for _, name := range names {
		updated, err := sjson.DeleteBytes(data, "headers."+name)
		if err != nil {
			return []byte(`{"type":"codex.response.metadata","headers":{}}`)
		}
		data = updated
	}
	if etag != "" {
		if updated, err := sjson.SetBytes(data, "headers.x-models-etag", etag); err == nil {
			data = updated
		}
	}
	return data
}
