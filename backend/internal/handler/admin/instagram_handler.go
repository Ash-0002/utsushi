package admin

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type InstagramHandler struct {
	base
	svc *service.InstagramService
}

func NewInstagramHandler(s *service.InstagramService, l *slog.Logger) *InstagramHandler {
	return &InstagramHandler{base: base{log: l}, svc: s}
}

type instagramRequest struct {
	ImageURL *string `json:"imageUrl"`
	LinkURL  *string `json:"linkUrl"`
	Caption  *string `json:"caption"`
	Position *int    `json:"position"`
	IsActive *bool   `json:"isActive"`
}

func (r instagramRequest) toInput() models.InstagramInput {
	return models.InstagramInput{
		ImageURL: r.ImageURL, LinkURL: r.LinkURL, Caption: r.Caption,
		Position: r.Position, IsActive: r.IsActive,
	}
}

func (h *InstagramHandler) List(c *gin.Context) {
	posts, err := h.svc.List(c.Request.Context())
	if err != nil {
		h.fail(c, "list instagram posts", err)
		return
	}
	response.OK(c, posts)
}

func (h *InstagramHandler) Create(c *gin.Context) {
	var req instagramRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}
	p, err := h.svc.Create(c.Request.Context(), req.toInput())
	if err != nil {
		h.fail(c, "create instagram post", err)
		return
	}
	response.Created(c, p)
}

func (h *InstagramHandler) Update(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req instagramRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}
	p, err := h.svc.Update(c.Request.Context(), id, req.toInput())
	if err != nil {
		h.fail(c, "update instagram post", err)
		return
	}
	response.OK(c, p)
}

func (h *InstagramHandler) Delete(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		h.fail(c, "delete instagram post", err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}
