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
		Source:        strings.TrimSpace(c.Query("source")),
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

type manualOrderRequest struct {
	Customer struct {
		Name         string `json:"name"`
		Phone        string `json:"phone"`
		Email        string `json:"email"`
		AddressLine1 string `json:"addressLine1"`
		AddressLine2 string `json:"addressLine2"`
		City         string `json:"city"`
		State        string `json:"state"`
		Pincode      string `json:"pincode"`
	} `json:"customer"`
	Items []struct {
		ProductID      string `json:"productId"`
		VariantID      string `json:"variantId"`
		NoCharge       bool   `json:"noCharge"`
		Name           string `json:"name"`
		UnitPricePaise int    `json:"unitPricePaise"`
		Quantity       int    `json:"quantity"`
	} `json:"items"`
	Source         string `json:"source"`
	ShippingPaise  int    `json:"shippingPaise"`
	PaymentStatus  string `json:"paymentStatus"`
	PaymentRef     string `json:"paymentRef"`
	AdminNote      string `json:"adminNote"`
	CustomerNote   string `json:"customerNote"`
	RelatedOrderID string `json:"relatedOrderId"`
	RelationKind   string `json:"relationKind"`
}

// Create saves an order the owner typed in. It answers 201 with the same
// envelope as the other order endpoints.
func (h *OrderHandler) Create(c *gin.Context) {
	var req manualOrderRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}

	in := models.ManualOrder{
		Name:           req.Customer.Name,
		Phone:          req.Customer.Phone,
		Email:          req.Customer.Email,
		AddressLine1:   req.Customer.AddressLine1,
		AddressLine2:   req.Customer.AddressLine2,
		City:           req.Customer.City,
		State:          req.Customer.State,
		Pincode:        req.Customer.Pincode,
		Source:         req.Source,
		ShippingPaise:  req.ShippingPaise,
		PaymentStatus:  req.PaymentStatus,
		PaymentRef:     req.PaymentRef,
		AdminNote:      req.AdminNote,
		CustomerNote:   req.CustomerNote,
		RelatedOrderID: req.RelatedOrderID,
		RelationKind:   req.RelationKind,
		Lines:          make([]models.ManualOrderLine, 0, len(req.Items)),
	}
	for _, it := range req.Items {
		in.Lines = append(in.Lines, models.ManualOrderLine{
			ProductID:      it.ProductID,
			VariantID:      it.VariantID,
			NoCharge:       it.NoCharge,
			Name:           it.Name,
			UnitPricePaise: it.UnitPricePaise,
			Quantity:       it.Quantity,
		})
	}

	order, err := h.svc.CreateManual(c.Request.Context(), in, middleware.AdminIDOf(c))
	if err != nil {
		h.fail(c, "create manual order", err)
		return
	}
	response.Created(c, orderEnvelope(order))
}

// Sources lists the source tags already in use, busiest first.
func (h *OrderHandler) Sources(c *gin.Context) {
	out, err := h.svc.Sources(c.Request.Context())
	if err != nil {
		h.fail(c, "list order sources", err)
		return
	}
	response.OK(c, out)
}

type itemDoneRequest struct {
	IsDone *bool `json:"isDone"`
}

// ItemDone ticks a line on or off the production checklist. A cancelled
// order is 409, an item that is not in this order is 404.
func (h *OrderHandler) ItemDone(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	itemID := strings.TrimSpace(c.Param("itemId"))
	if !isUUID(itemID) {
		response.NotFound(c, "We could not find that.")
		return
	}
	var req itemDoneRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}
	if req.IsDone == nil {
		response.ValidationFailed(c, map[string]string{"isDone": "Send true or false."})
		return
	}

	order, err := h.svc.SetItemDone(c.Request.Context(), id, itemID, *req.IsDone)
	if err != nil {
		h.fail(c, "set order item done", err)
		return
	}
	response.OK(c, orderEnvelope(order))
}
