package public

import (
	"errors"
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

// UploadHandler signs customer uploads for the custom-print page. No login is
// needed (there are no buyer accounts), so the route is rate limited and the
// service only ever signs quote/ keys.
type UploadHandler struct {
	svc *service.UploadService
	log *slog.Logger
}

func NewUploadHandler(s *service.UploadService, l *slog.Logger) *UploadHandler {
	return &UploadHandler{svc: s, log: l}
}

type signRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	SizeBytes   int64  `json:"sizeBytes"`
}

func (h *UploadHandler) Sign(c *gin.Context) {
	var req signRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}
	out, err := h.svc.SignQuoteFile(service.SignRequest{
		Filename: req.Filename, ContentType: req.ContentType, SizeBytes: req.SizeBytes,
	})
	if err != nil {
		var fe *service.FieldError
		switch {
		case errors.As(err, &fe):
			response.ValidationFailed(c, fe.Fields)
		case errors.Is(err, service.ErrUnavailable):
			response.Error(c, 503, response.CodeUnavailable,
				"File upload is not available right now. Describe what you need and we will ask for the file on WhatsApp.")
		default:
			h.log.Error("sign quote upload failed",
				"request_id", middleware.RequestIDOf(c), "error", err)
			response.Internal(c)
		}
		return
	}
	response.OK(c, out)
}
