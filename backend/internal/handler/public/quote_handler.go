package public

import (
	"errors"
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

type QuoteHandler struct {
	svc *service.QuoteService
	log *slog.Logger
}

func NewQuoteHandler(s *service.QuoteService, l *slog.Logger) *QuoteHandler {
	return &QuoteHandler{svc: s, log: l}
}

// createQuoteRequest carries both json and form tags.
//
// API_FLOW.md describes this endpoint as multipart/form-data because the
// custom page has a file on it, while also noting that the file is PUT
// straight to R2 and only its key is posted here. Binding both shapes costs
// one extra struct tag per field and means the form can post either way.
type createQuoteRequest struct {
	Name          string `json:"name"          form:"name"`
	Phone         string `json:"phone"         form:"phone"`
	Email         string `json:"email"         form:"email"`
	Description   string `json:"description"   form:"description"`
	Material      string `json:"material"      form:"material"`
	ColourName    string `json:"colourName"    form:"colourName"`
	Finish        string `json:"finish"        form:"finish"`
	Quantity      int    `json:"quantity"      form:"quantity"`
	NeededBy      string `json:"neededBy"      form:"neededBy"`
	FileKey       string `json:"fileKey"       form:"fileKey"`
	FileName      string `json:"fileName"      form:"fileName"`
	FileSizeBytes int64  `json:"fileSizeBytes" form:"fileSizeBytes"`
	// Photo keys. A form posts the field once per photo; JSON sends an array.
	ReferenceKeys []string `json:"referenceKeys" form:"referenceKeys"`
}

// Create accepts a custom print request from /custom.
func (h *QuoteHandler) Create(c *gin.Context) {
	var req createQuoteRequest
	// ShouldBind picks JSON or form by Content-Type, so the one handler
	// serves both shapes the doc describes.
	if err := c.ShouldBind(&req); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}

	quote, err := h.svc.Create(c.Request.Context(), models.NewQuote{
		Name:          req.Name,
		Phone:         req.Phone,
		Email:         req.Email,
		Description:   req.Description,
		Material:      req.Material,
		ColourName:    req.ColourName,
		Finish:        req.Finish,
		Quantity:      req.Quantity,
		NeededBy:      req.NeededBy,
		FileKey:       req.FileKey,
		FileName:      req.FileName,
		FileSizeBytes: req.FileSizeBytes,
		ReferenceKeys: req.ReferenceKeys,
	})
	if err != nil {
		h.fail(c, "create quote", err)
		return
	}

	// The phone number is masked to its last four digits. SECURITY.md
	// requires it, and it is still enough to tie this line to a customer.
	h.log.Info("quote received",
		"request_id", middleware.RequestIDOf(c),
		"reference", quote.Reference,
		"phone", validator.MaskPhone(quote.Phone),
	)

	// Only the reference goes back. The customer quotes it; there is nothing
	// else on this record a public caller needs.
	response.Created(c, gin.H{"reference": quote.Reference})
}

func (h *QuoteHandler) fail(c *gin.Context, op string, err error) {
	var fe *service.FieldError
	switch {
	case errors.As(err, &fe):
		response.ValidationFailed(c, fe.Fields)
	case errors.Is(err, service.ErrNotFound):
		response.NotFound(c, "We could not find that request.")
	case errors.Is(err, service.ErrConflict):
		response.Conflict(c, "That conflicts with something that already exists.")
	default:
		h.log.Error(op+" failed",
			"request_id", middleware.RequestIDOf(c),
			"error", err,
		)
		response.Internal(c)
	}
}
