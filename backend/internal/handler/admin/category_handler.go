package admin

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type CategoryHandler struct {
	base
	svc *service.AdminCategoryService
}

func NewCategoryHandler(s *service.AdminCategoryService, l *slog.Logger) *CategoryHandler {
	return &CategoryHandler{base: base{log: l}, svc: s}
}

type categoryRequest struct {
	Slug        *string `json:"slug"`
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Position    *int    `json:"position"`
	IsActive    *bool   `json:"isActive"`
}

func (r categoryRequest) toInput() models.CategoryInput {
	return models.CategoryInput{
		Slug:        r.Slug,
		Name:        r.Name,
		Description: r.Description,
		Position:    r.Position,
		IsActive:    r.IsActive,
	}
}

// List includes inactive categories, unlike the public endpoint.
func (h *CategoryHandler) List(c *gin.Context) {
	cats, err := h.svc.List(c.Request.Context())
	if err != nil {
		h.fail(c, "list categories", err)
		return
	}
	response.OK(c, cats)
}

func (h *CategoryHandler) Get(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	cat, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, "get category", err)
		return
	}
	response.OK(c, cat)
}

func (h *CategoryHandler) Create(c *gin.Context) {
	var req categoryRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}
	cat, err := h.svc.Create(c.Request.Context(), req.toInput())
	if err != nil {
		h.fail(c, "create category", err)
		return
	}
	response.Created(c, cat)
}

func (h *CategoryHandler) Update(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req categoryRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}
	cat, err := h.svc.Update(c.Request.Context(), id, req.toInput())
	if err != nil {
		h.fail(c, "update category", err)
		return
	}
	response.OK(c, cat)
}

// Delete is refused with 409 while live products still reference the
// category: reassign them first.
func (h *CategoryHandler) Delete(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		h.fail(c, "delete category", err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}
