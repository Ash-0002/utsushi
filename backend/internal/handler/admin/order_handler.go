package admin

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type OrderHandler struct {
	base
	svc *service.AdminOrderService
}

func NewOrderHandler(s *service.AdminOrderService, l *slog.Logger) *OrderHandler {
	return &OrderHandler{base: base{log: l}, svc: s}
}

// List is the work queue. The default sort is oldest unfulfilled first; this
// screen is a to-do list, not a feed, so the order that has waited longest is
// the one at the top.
func (h *OrderHandler) List(c *gin.Context) {
	page, limit := pageParams(c)
	list, err := h.svc.List(c.Request.Context(), models.OrderFilter{
		Status:        strings.TrimSpace(c.Query("status")),
		PaymentStatus: strings.TrimSpace(c.Query("paymentStatus")),
		Query:         strings.TrimSpace(c.Query("q")),
		Page:          page,
		Limit:         limit,
	})
	if err != nil {
		h.fail(c, "list orders", err)
		return
	}
	response.Paginated(c, list.Orders, response.Meta{
		Page: list.Page, Limit: list.Limit, Total: list.Total,
	})
}

// Get is the pick-and-pack screen: items, events and the full address.
func (h *OrderHandler) Get(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	order, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, "get order", err)
		return
	}
	response.OK(c, orderEnvelope(order))
}

// orderEnvelope is what every admin order endpoint returns: the order, plus
// the moves now legal from its status.
//
// All four of GET, status, payment and note answer with this same shape. They
// did not always: GET and status were nested while payment and note returned
// the bare order, and the admin detail page -- written against the flat
// shape -- read `order.items` off the envelope and crashed with "Cannot read
// properties of undefined". Three shapes on one resource means every caller
// has to remember which endpoint is which, and eventually one of them does
// not.
//
// allowedTransitions is included even where a change cannot affect it, such
// as a payment or a note. It costs one map lookup, and it means the caller
// never has to decide whether this particular response carries it.
func orderEnvelope(order *models.Order) gin.H {
	return gin.H{
		"order": order,
		// The screen renders only the moves the state machine allows, so an
		// illegal transition is not offered in the first place. The 409
		// elsewhere is the backstop for a stale tab.
		"allowedTransitions": service.AllowedTransitions(order.Status),
	}
}

type statusRequest struct {
	To   string `json:"to"`
	Note string `json:"note"`
}

// Status moves an order. An illegal move is 409 INVALID_TRANSITION, with the
// legal moves listed so a stale admin tab can correct itself.
func (h *OrderHandler) Status(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req statusRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}

	order, err := h.svc.SetStatus(c.Request.Context(), id,
		req.To, req.Note, middleware.AdminIDOf(c))
	if err != nil {
		var fe *service.FieldError
		if errors.Is(err, service.ErrConflict) && !errors.As(err, &fe) {
			response.ConflictCode(c, response.CodeInvalidTransition,
				"That status change is not allowed from where this order is now.")
			return
		}
		h.fail(c, "set order status", err)
		return
	}
	response.OK(c, orderEnvelope(order))
}

type paymentRequest struct {
	PaymentStatus string `json:"paymentStatus"`
	PaymentRef    string `json:"paymentRef"`
}

// Payment is how a manual UPI transfer is marked paid.
//
// PAYMENTS.md: the owner confirms the transfer in the bank app, never from a
// screenshot the customer sent. Nothing here can enforce that, which is why
// the reference is required for "paid" — writing it down is the closest a
// form can get to asking "did you actually look?".
func (h *OrderHandler) Payment(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req paymentRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}

	order, err := h.svc.SetPayment(c.Request.Context(), id,
		req.PaymentStatus, req.PaymentRef, middleware.AdminIDOf(c))
	if err != nil {
		h.fail(c, "set order payment", err)
		return
	}
	response.OK(c, orderEnvelope(order))
}

type noteRequest struct {
	Note string `json:"note"`
}

// Note stores the internal note. It is not an event: a note is not a
// transition and the timeline stays readable without it.
func (h *OrderHandler) Note(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req noteRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}

	order, err := h.svc.SetAdminNote(c.Request.Context(), id, req.Note)
	if err != nil {
		h.fail(c, "set order note", err)
		return
	}
	response.OK(c, orderEnvelope(order))
}
