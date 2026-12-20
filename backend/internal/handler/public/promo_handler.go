package public

import (
	"errors"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

type PromoHandler struct {
	svc *service.PromoService
	log *slog.Logger
}

func NewPromoHandler(s *service.PromoService, l *slog.Logger) *PromoHandler {
	return &PromoHandler{svc: s, log: l}
}

type promoPreviewRequest struct {
	Code          string `json:"code"`
	SubtotalPaise int    `json:"subtotalPaise"`
	Phone         string `json:"phone"`
}

// Preview answers "what would this code take off a basket of this size?" so
// the checkout can show the saving before the order is placed.
//
// The subtotal comes from the browser, which is fine here because the answer
// is only a number to display. The order itself ignores it and re-prices
// from the catalogue. The route is tightly rate-limited because, like any
// "is this code valid" endpoint, it can be used to guess codes.
func (h *PromoHandler) Preview(c *gin.Context) {
	var req promoPreviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}
	if req.SubtotalPaise < 0 || req.SubtotalPaise > 100_000_000 {
		response.BadRequest(c, "We could not read that request.")
		return
	}

	out, err := h.svc.Evaluate(c.Request.Context(), req.Code, req.SubtotalPaise,
		validator.NormalisePhone(req.Phone), time.Now())
	if err != nil {
		var fe *service.FieldError
		if errors.As(err, &fe) {
			response.ValidationFailed(c, fe.Fields)
			return
		}
		h.log.Error("promo preview failed",
			"request_id", middleware.RequestIDOf(c), "error", err)
		response.Internal(c)
		return
	}
	response.OK(c, gin.H{
		"code":          out.Applied.Code,
		"discountPaise": out.Applied.DiscountPaise,
		"message":       out.Message,
	})
}
