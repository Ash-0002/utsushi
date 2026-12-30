package admin

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

// PaymentHandler is the owner's "ask PayU again" button.
type PaymentHandler struct {
	base
	payments *service.PaymentService // nil when PayU is not configured
	orders   *service.AdminOrderService
}

func NewPaymentHandler(p *service.PaymentService, o *service.AdminOrderService, l *slog.Logger) *PaymentHandler {
	return &PaymentHandler{base: base{log: l}, payments: p, orders: o}
}

// Recheck asks PayU about the order's unsettled attempts and answers with the
// order as it now stands, in the same envelope every other order action uses.
func (h *PaymentHandler) Recheck(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if h.payments == nil {
		response.NotImplemented(c, "Online payment is not set up.")
		return
	}
	if _, err := h.orders.Get(c.Request.Context(), id); err != nil {
		h.fail(c, "recheck payment", err)
		return
	}
	if err := h.payments.Recheck(c.Request.Context(), id); err != nil {
		if errors.Is(err, service.ErrUnavailable) {
			response.Error(c, http.StatusServiceUnavailable, response.CodeUnavailable,
				"PayU could not be reached. Try again in a minute.")
			return
		}
		h.fail(c, "recheck payment", err)
		return
	}
	order, err := h.orders.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, "recheck payment", err)
		return
	}
	response.OK(c, orderEnvelope(order))
}
