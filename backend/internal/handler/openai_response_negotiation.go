package handler

import (
	"net/http"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *OpenAIGatewayHandler) validateCodexResponseNegotiation(c *gin.Context) bool {
	if c == nil || c.Request == nil {
		return true
	}
	if err := service.ValidateCodexResponseExclusionHeaders(c.Request.Header); err != nil {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", err.Error())
		return false
	}
	if key, ok := middleware2.GetAPIKeyFromContext(c); ok {
		platform, _ := middleware2.GetForcePlatformFromContext(c)
		etag := h.gatewayService.CachedCodexCatalogRevision(key, service.CodexCatalogClientVersion(c.Request), platform)
		service.SetCodexCatalogRevisionHint(c, etag)
	}
	return true
}
