package public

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
	svc *service.OrderService
	log *slog.Logger
}

func NewOrderHandler(s *service.OrderService, l *slog.Logger) *OrderHandler {
	return &OrderHandler{svc: s, log: l}
}

// createOrderRequest is the wire shape. Note what is absent: no prices, no
// totals, no status. Those are the server's to decide.
type createOrderRequest struct {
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
		ProductID string `json:"productId"`
		VariantID string `json:"variantId"`
		Quantity  int    `json:"quantity"`
	} `json:"items"`
	Note      string `json:"note"`
	Channel   string `json:"channel"`
	PromoCode string `json:"promoCode"`
	// PaymentMethod is "upi_manual" (the default) or "payu".
	PaymentMethod string `json:"paymentMethod"`
}

func (h *OrderHandler) Create(c *gin.Context) {
	var req createOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}

	in := models.NewOrder{
		Name:           req.Customer.Name,
		Phone:          req.Customer.Phone,
		Email:          req.Customer.Email,
		AddressLine1:   req.Customer.AddressLine1,
		AddressLine2:   req.Customer.AddressLine2,
		City:           req.Customer.City,
		State:          req.Customer.State,
		Pincode:        req.Customer.Pincode,
		Note:           req.Note,
		Channel:        req.Channel,
		PromoCode:      req.PromoCode,
		PaymentMethod:  req.PaymentMethod,
		IdempotencyKey: strings.TrimSpace(c.GetHeader("Idempotency-Key")),
		Lines:          make([]models.NewOrderLine, 0, len(req.Items)),
	}
	for _, it := range req.Items {
		in.Lines = append(in.Lines, models.NewOrderLine{
			ProductID: it.ProductID,
			VariantID: it.VariantID,
			Quantity:  it.Quantity,
		})
	}

	created, err := h.svc.Create(c.Request.Context(), in)
	if err != nil {
		h.fail(c, "create order", err)
		return
	}

	o := created.Order
	response.Created(c, gin.H{
		"orderNumber":   o.OrderNumber,
		"subtotalPaise": o.SubtotalPaise,
		"shippingPaise": o.ShippingPaise,
		"discountPaise": o.DiscountPaise,
		"promoCode":     o.PromoCode,
		"totalPaise":    o.TotalPaise,
		"status":        o.Status,
		"paymentStatus": o.PaymentStatus,
		"paymentMethod": o.PaymentMethod,
		"dispatchBy":    o.DispatchBy,
		"items":         o.Items,
		"whatsappUrl":   created.WhatsAppURL,
		"upiUri":        created.UPIURI,
	})
}

// Track serves the public tracking page. The phone number is required and is
// checked against the order; a mismatch is a 404, never a 403.
func (h *OrderHandler) Track(c *gin.Context) {
	number := c.Param("orderNumber")
	phone := c.Query("phone")

	order, err := h.svc.Track(c.Request.Context(), number, phone)
	if err != nil {
		h.fail(c, "track order", err)
		return
	}
	response.OK(c, order)
}

func (h *OrderHandler) fail(c *gin.Context, op string, err error) {
	var fe *service.FieldError
	switch {
	case errors.As(err, &fe):
		response.ValidationFailed(c, fe.Fields)
	case errors.Is(err, service.ErrNotFound):
		response.NotFound(c, "We could not find that order. Check the number and phone.")
	case errors.Is(err, service.ErrOrdersClosed):
		response.ConflictCode(c, response.CodeOrdersClosed,
			"We have paused new orders for the moment. Nothing was charged.")
	case errors.Is(err, service.ErrConflict):
		response.Conflict(c, "That clashed with the current state. Try again.")
	default:
		h.log.Error(op+" failed",
			"request_id", middleware.RequestIDOf(c),
			"error", err,
		)
		response.Internal(c)
	}
}
