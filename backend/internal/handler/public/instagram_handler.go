package public

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type InstagramHandler struct {
	svc *service.InstagramService
	log *slog.Logger
}

func NewInstagramHandler(s *service.InstagramService, l *slog.Logger) *InstagramHandler {
	return &InstagramHandler{svc: s, log: l}
}

// publicPost is the storefront's view: no ids' internals, no timestamps, no
// is_active (inactive posts are never returned).
type publicPost struct {
	ID       string  `json:"id"`
	ImageURL string  `json:"imageUrl"`
	LinkURL  string  `json:"linkUrl"`
	Caption  *string `json:"caption,omitempty"`
}

func (h *InstagramHandler) List(c *gin.Context) {
	posts, err := h.svc.Public(c.Request.Context())
	if err != nil {
		h.log.Error("list instagram posts failed",
			"request_id", middleware.RequestIDOf(c), "error", err)
		response.Internal(c)
		return
	}
	out := make([]publicPost, 0, len(posts))
	for _, p := range posts {
		out = append(out, publicPost{ID: p.ID, ImageURL: p.ImageURL, LinkURL: p.LinkURL, Caption: p.Caption})
	}
	response.OK(c, out)
}
