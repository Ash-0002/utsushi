package admin

import (
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type QuoteHandler struct {
	base
	svc *service.QuoteService
}

func NewQuoteHandler(s *service.QuoteService, l *slog.Logger) *QuoteHandler {
	return &QuoteHandler{base: base{log: l}, svc: s}
}

// List is the quote queue: newest first, because a custom request goes stale
// in a way a print job does not.
func (h *QuoteHandler) List(c *gin.Context) {
	page, limit := pageParams(c)
	list, err := h.svc.List(c.Request.Context(), models.QuoteFilter{
		Status: strings.TrimSpace(c.Query("status")),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		h.fail(c, "list quotes", err)
		return
	}
	response.Paginated(c, list.Quotes, response.Meta{
		Page: list.Page, Limit: list.Limit, Total: list.Total,
	})
}

func (h *QuoteHandler) Get(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	quote, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, "get quote", err)
		return
	}
	response.OK(c, quote)
}

type quotePatchRequest struct {
	Status           *string `json:"status"`
	QuotedPricePaise *int    `json:"quotedPricePaise"`
	AdminNote        *string `json:"adminNote"`
}

// Update is the owner's reply: a status, a price in paise, a private note.
func (h *QuoteHandler) Update(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req quotePatchRequest
	if _, ok := patchBody(c, &req); !ok {
		return
	}

	quote, err := h.svc.Update(c.Request.Context(), id, models.QuotePatch{
		Status:           req.Status,
		QuotedPricePaise: req.QuotedPricePaise,
		AdminNote:        req.AdminNote,
	})
	if err != nil {
		h.fail(c, "update quote", err)
		return
	}
	response.OK(c, quote)
}
