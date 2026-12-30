package public

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

// maxPayUBody caps what PayU's callbacks may send. A real response is a few
// kilobytes of form fields; anything near this is not one.
const maxPayUBody = 64 << 10

// PaymentHandler serves the three public PayU endpoints.
type PaymentHandler struct {
	svc *service.PaymentService
	// siteURL is where the customer's browser is sent after PayU, with no
	// trailing slash. It comes from configuration and nothing the request says.
	siteURL string
	log     *slog.Logger
}

// NewPaymentHandler. A nil service means PayU is not configured: every
// endpoint then answers "not available" and nothing else in the shop changes.
func NewPaymentHandler(s *service.PaymentService, siteURL string, l *slog.Logger) *PaymentHandler {
	return &PaymentHandler{svc: s, siteURL: strings.TrimRight(siteURL, "/"), log: l}
}

type startPaymentRequest struct {
	OrderNumber string `json:"orderNumber"`
	Phone       string `json:"phone"`
}

// Start answers with the signed form the browser posts to PayU.
func (h *PaymentHandler) Start(c *gin.Context) {
	if h.svc == nil {
		response.NotImplemented(c, "Online payment is not available.")
		return
	}
	var req startPaymentRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}

	form, err := h.svc.Start(c.Request.Context(), req.OrderNumber, req.Phone)
	if err != nil {
		var fe *service.FieldError
		switch {
		case errors.As(err, &fe):
			response.ValidationFailed(c, fe.Fields)
		case errors.Is(err, service.ErrNotFound):
			response.NotFound(c, "We could not find that order. Check the number and phone.")
		case errors.Is(err, service.ErrConflict):
			response.Conflict(c, conflictText(err))
		default:
			h.log.Error("start payment failed",
				"request_id", middleware.RequestIDOf(c), "error", err)
			response.Internal(c)
		}
		return
	}
	response.OK(c, form)
}

// Return is where PayU sends the customer's browser, as a form POST, whether
// the payment worked or not. It never shows a page: it settles the result and
// redirects to the order page, which shows it.
func (h *PaymentHandler) Return(c *gin.Context) {
	if h.svc == nil {
		c.Redirect(http.StatusSeeOther, h.siteURL+"/track")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPayUBody)
	if err := c.Request.ParseForm(); err != nil {
		c.Redirect(http.StatusSeeOther, h.siteURL+"/track")
		return
	}

	// Only the POST body is read: a value smuggled in the query string of a
	// forged link must not stand in for a signed field.
	get := func(k string) string { return c.Request.PostForm.Get(k) }
	res := h.svc.HandleReturn(c.Request.Context(), get)

	if res.OrderNumber == "" {
		c.Redirect(http.StatusSeeOther, h.siteURL+"/track")
		return
	}
	target := h.siteURL + "/order/" + url.PathEscape(res.OrderNumber) + "?pay=" + url.QueryEscape(res.Result)
	c.Redirect(http.StatusSeeOther, target)
}

// ReturnPage handles someone opening the return address directly (a GET).
func (h *PaymentHandler) ReturnPage(c *gin.Context) {
	c.Redirect(http.StatusSeeOther, h.siteURL+"/track")
}

// Webhook is PayU's server-to-server notification. It answers 200 for
// anything it could read, because PayU retries on anything else and there is
// nothing useful for a retry to do. Only the transaction id is taken from it;
// the service asks PayU itself what happened.
func (h *PaymentHandler) Webhook(c *gin.Context) {
	if h.svc == nil {
		c.String(http.StatusOK, "ok")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxPayUBody))
	if err != nil {
		c.String(http.StatusBadRequest, "bad request")
		return
	}

	txnid := ""
	if strings.Contains(c.GetHeader("Content-Type"), "json") {
		var p struct {
			TxnID string `json:"txnid"`
		}
		if json.Unmarshal(body, &p) == nil {
			txnid = p.TxnID
		}
	} else if v, err := url.ParseQuery(string(body)); err == nil {
		txnid = v.Get("txnid")
	}

	h.svc.HandleWebhook(c.Request.Context(), txnid)
	c.String(http.StatusOK, "ok")
}

// conflictText lifts the sentence a service wrapped around ErrConflict.
func conflictText(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, "conflict: "); i >= 0 && len(msg) > i+10 {
		detail := msg[i+10:]
		return strings.ToUpper(detail[:1]) + detail[1:] + "."
	}
	return "That clashed with the current state. Try again."
}
