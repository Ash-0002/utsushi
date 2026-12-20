package admin

import (
	"encoding/json"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type PromoHandler struct {
	base
	svc *service.AdminPromoService
}

func NewPromoHandler(s *service.AdminPromoService, l *slog.Logger) *PromoHandler {
	return &PromoHandler{base: base{log: l}, svc: s}
}

type promoRequest struct {
	Code             *string    `json:"code"`
	Description      *string    `json:"description"`
	Kind             *string    `json:"kind"`
	Value            *int       `json:"value"`
	MaxDiscountPaise *int       `json:"maxDiscountPaise"`
	MinSubtotalPaise *int       `json:"minSubtotalPaise"`
	StartsAt         *time.Time `json:"startsAt"`
	ExpiresAt        *time.Time `json:"expiresAt"`
	MaxUses          *int       `json:"maxUses"`
	OnePerPhone      *bool      `json:"onePerPhone"`
	IsActive         *bool      `json:"isActive"`
}

// toInput turns an explicit JSON null on an optional field into "clear it".
func (r promoRequest) toInput(keys map[string]bool) models.PromoInput {
	clear := map[string]bool{}
	for _, k := range []string{"startsAt", "expiresAt", "maxUses", "maxDiscountPaise"} {
		if keys[k] {
			clear[k] = true
		}
	}
	return models.PromoInput{
		Code: r.Code, Description: r.Description, Kind: r.Kind, Value: r.Value,
		MaxDiscountPaise: r.MaxDiscountPaise, MinSubtotalPaise: r.MinSubtotalPaise,
		StartsAt: r.StartsAt, ExpiresAt: r.ExpiresAt, MaxUses: r.MaxUses,
		OnePerPhone: r.OnePerPhone, IsActive: r.IsActive, Clear: clear,
	}
}

func (h *PromoHandler) List(c *gin.Context) {
	out, err := h.svc.List(c.Request.Context())
	if err != nil {
		h.fail(c, "list promos", err)
		return
	}
	response.OK(c, out)
}

func (h *PromoHandler) Create(c *gin.Context) {
	var req promoRequest
	keys, ok := patchBody(c, &req)
	if !ok {
		return
	}
	p, err := h.svc.Create(c.Request.Context(), req.toInput(nulls(keys)))
	if err != nil {
		h.fail(c, "create promo", err)
		return
	}
	response.Created(c, p)
}

func (h *PromoHandler) Update(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req promoRequest
	keys, ok := patchBody(c, &req)
	if !ok {
		return
	}
	p, err := h.svc.Update(c.Request.Context(), id, req.toInput(nulls(keys)))
	if err != nil {
		h.fail(c, "update promo", err)
		return
	}
	response.OK(c, p)
}

func (h *PromoHandler) Delete(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		h.fail(c, "delete promo", err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

// nulls reports which keys the caller sent as an explicit null.
func nulls(keys map[string]json.RawMessage) map[string]bool {
	out := map[string]bool{}
	for k, v := range keys {
		if string(v) == "null" {
			out[k] = true
		}
	}
	return out
}
