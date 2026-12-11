package public

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

// ConfigHandler serves GET /shop-config: the handful of settings the
// storefront needs in order to render a checkout screen.
//
// It returns a fixed struct and never a filtered map. A map would mean the
// next internal setting is public by default and private only if somebody
// remembers to exclude it; a struct means a new field has to be added here on
// purpose, which is a line in a diff a reviewer can see.
type ConfigHandler struct {
	svc *service.SettingsService
	log *slog.Logger
}

func NewConfigHandler(s *service.SettingsService, l *slog.Logger) *ConfigHandler {
	return &ConfigHandler{svc: s, log: l}
}

func (h *ConfigHandler) Get(c *gin.Context) {
	cfg, err := h.svc.PublicConfig(c.Request.Context())
	if err != nil {
		h.log.Error("shop config failed",
			"request_id", middleware.RequestIDOf(c),
			"error", err,
		)
		response.Internal(c)
		return
	}
	response.OK(c, cfg)
}
