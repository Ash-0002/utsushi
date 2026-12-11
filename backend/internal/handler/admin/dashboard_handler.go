package admin

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type DashboardHandler struct {
	base
	svc *service.DashboardService
}

func NewDashboardHandler(s *service.DashboardService, l *slog.Logger) *DashboardHandler {
	return &DashboardHandler{base: base{log: l}, svc: s}
}

// Get renders the admin home screen: one handler, one query per widget.
func (h *DashboardHandler) Get(c *gin.Context) {
	summary, err := h.svc.Summary(c.Request.Context())
	if err != nil {
		h.fail(c, "dashboard", err)
		return
	}
	response.OK(c, summary)
}
