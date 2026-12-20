package admin

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

// UploadHandler signs product-image uploads. It sits behind RequireAdmin, so
// the public bucket can only ever be written by a signed-in owner.
type UploadHandler struct {
	base
	svc *service.UploadService
}

func NewUploadHandler(s *service.UploadService, l *slog.Logger) *UploadHandler {
	return &UploadHandler{base: base{log: l}, svc: s}
}

type signRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
	Purpose     string `json:"purpose"`
}

func (h *UploadHandler) Sign(c *gin.Context) {
	var req signRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}
	out, err := h.svc.SignProductImage(service.SignRequest{
		Filename: req.Filename, ContentType: req.ContentType, SizeBytes: req.SizeBytes,
		Purpose: req.Purpose,
	})
	if err != nil {
		h.fail(c, "sign product image", err)
		return
	}
	response.OK(c, out)
}
