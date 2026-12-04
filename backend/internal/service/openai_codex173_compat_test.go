//go:build unit

package service

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// These optional catalog fields are present in the newer client source, not
// a reason to enable alpha capabilities or replace its explicit empty values.
func TestCodexCatalogPreservesForwardClientMetadata(t *testing.T) {
	body := []byte(`{"models":[{"slug":"gpt-6.2-sol","visibility":"list","permission_messages":{"writable_root":"","writable_roots":""},"code_mode_all_tools_schema":false,"tool_messages":{"send_message_to_user_async":"request_user_input_async"},"future_metadata":{"enabled":false}}]}`)
	out, changed, err := mergeConfiguredCodexModelsManifest(body, nil, []string{"gpt-6.2-sol"}, true, false)
	require.NoError(t, err)
	require.False(t, changed)
	require.Equal(t, body, out)
	require.True(t, gjson.GetBytes(out, "models.0.permission_messages.writable_root").Exists())
	require.Empty(t, gjson.GetBytes(out, "models.0.permission_messages.writable_root").String())
	require.True(t, gjson.GetBytes(out, "models.0.code_mode_all_tools_schema").Exists())
	require.False(t, gjson.GetBytes(out, "models.0.code_mode_all_tools_schema").Bool())
}

func TestCodexGeneratedCatalogWeakETagMatchesProxyConditionalRequest(t *testing.T) {
	body := []byte(`{"models":[{"slug":"gpt-6.2-sol"}]}`)
	etag := CodexModelsManifestETag(body)
	require.True(t, strings.HasPrefix(etag, `W/"`))
	require.True(t, codexModelsManifestETagMatches(etag, etag))
	require.True(t, codexModelsManifestETagMatches(strings.TrimPrefix(etag, "W/"), etag))
	require.False(t, codexModelsManifestETagMatches(`W/"unrelated"`, etag))
}

func TestCodexLongConnectionRevisionRefreshExpiryAndScope(t *testing.T) {
	svc := &OpenAIGatewayService{}
	key := &APIKey{ID: 5, Group: &Group{ID: 7, Platform: PlatformOpenAI, UpdatedAt: time.Now()}}
	svc.RememberCodexCatalogRevision(key, codexCLIVersion, "", `W/"first"`)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	svc.BindCodexCatalogRevisionHint(c, key, codexCLIVersion, "")
	frame := []byte(`{"type":"codex.response.metadata","headers":{"x-models-etag":"private-upstream"}}`)
	current := func() gjson.Result {
		return gjson.GetBytes(normalizeCodexCatalogMetadataEvent(c, frame), "headers.x-models-etag")
	}
	require.Equal(t, `W/"first"`, current().String())
	svc.RememberCodexCatalogRevision(key, codexCLIVersion, "", `W/"refreshed"`)
	require.Equal(t, `W/"refreshed"`, current().String())
	require.Equal(t, `W/"first"`, c.Writer.Header().Get("x-models-etag"), "the handshake is not rewritten later")

	scope, ok := codexCatalogRevisionScope(key, codexCLIVersion, "")
	require.True(t, ok)
	key.ID++
	key.Group.UpdatedAt = key.Group.UpdatedAt.Add(time.Second)
	svc.RememberCodexCatalogRevision(key, codexCLIVersion, "", `W/"another-scope"`)
	require.Equal(t, `W/"refreshed"`, current().String(), "the connection must not adopt a mutated caller scope")

	svc.codexCatalogRevisions.mu.Lock()
	svc.codexCatalogRevisions.entries[scope] = codexCatalogRevision{etag: `W/"expired"`, expires: time.Now().Add(-time.Second)}
	svc.codexCatalogRevisions.mu.Unlock()
	require.False(t, current().Exists(), "a long-lived connection must not advertise expired catalog hints")
}
