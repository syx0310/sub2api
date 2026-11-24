package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCodexInvalidExclusionRejectedBeforeForwardOrUpgrade(t *testing.T) {
	h := &OpenAIGatewayHandler{}
	for _, handle := range []func(*gin.Context){h.Responses, h.Messages, h.ChatCompletions, h.ResponsesWebSocket} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.Header.Set("x-codex-exclude", "usage")
		handle(c)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Contains(t, rec.Body.String(), "unsupported exclusion")
	}
}
