package admin

import (
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type ProductHandler struct {
	base
	svc *service.AdminProductService
}

func NewProductHandler(s *service.AdminProductService, l *slog.Logger) *ProductHandler {
	return &ProductHandler{base: base{log: l}, svc: s}
}

// productRequest serves both POST and PATCH.
//
// Every field is a pointer, and the two collections are pointers to slices,
// so absent, null and empty are three different things: absent leaves the
// column alone, null clears it where the column is nullable, and an empty
// list replaces the collection with nothing.
type productRequest struct {
	Slug             *string           `json:"slug"`
	CategoryID       *string           `json:"categoryId"`
	Name             *string           `json:"name"`
	Description      *string           `json:"description"`
	Material         *string           `json:"material"`
	LayerHeightMm    *float64          `json:"layerHeightMm"`
	WeightG          *int              `json:"weightG"`
	PrintTimeMinutes *int              `json:"printTimeMinutes"`
	DimensionsMm     *string           `json:"dimensionsMm"`
	HeatLimitC       *int              `json:"heatLimitC"`
	PricePaise       *int              `json:"pricePaise"`
	CompareAtPaise   *int              `json:"compareAtPaise"`
	LeadTimeDays     *int              `json:"leadTimeDays"`
	IsMadeToOrder    *bool             `json:"isMadeToOrder"`
	Status           *string           `json:"status"`
	Position         *int              `json:"position"`
	Variants         *[]variantRequest `json:"variants"`
	Media            *[]mediaRequest   `json:"media"`
}

type variantRequest struct {
	ColourName      string `json:"colourName"`
	ColourHex       string `json:"colourHex"`
	SKU             string `json:"sku"`
	PriceDeltaPaise int    `json:"priceDeltaPaise"`
	IsAvailable     *bool  `json:"isAvailable"`
	Position        int    `json:"position"`
}

type mediaRequest struct {
	URL      string `json:"url"`
	Alt      string `json:"alt"`
	Kind     string `json:"kind"`
	Width    *int   `json:"width"`
	Height   *int   `json:"height"`
	Position int    `json:"position"`
}

// List shows drafts and archived products as well as live ones.
func (h *ProductHandler) List(c *gin.Context) {
	page, limit := pageParams(c)
	list, err := h.svc.List(c.Request.Context(), models.AdminProductFilter{
		Status: strings.TrimSpace(c.Query("status")),
		Query:  strings.TrimSpace(c.Query("q")),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		h.fail(c, "list products", err)
		return
	}
	response.Paginated(c, list.Products, response.Meta{
		Page: list.Page, Limit: list.Limit, Total: list.Total,
	})
}

func (h *ProductHandler) Get(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	product, err := h.svc.Get(c.Request.Context(), id)
	if err != nil {
		h.fail(c, "get product", err)
		return
	}
	response.OK(c, product)
}

func (h *ProductHandler) Create(c *gin.Context) {
	var req productRequest
	keys, ok := patchBody(c, &req)
	if !ok {
		return
	}

	product, err := h.svc.Create(c.Request.Context(), req.toInput(keys))
	if err != nil {
		h.fail(c, "create product", err)
		return
	}
	response.Created(c, product)
}

func (h *ProductHandler) Update(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var req productRequest
	keys, ok := patchBody(c, &req)
	if !ok {
		return
	}

	product, err := h.svc.Update(c.Request.Context(), id, req.toInput(keys))
	if err != nil {
		h.fail(c, "update product", err)
		return
	}
	response.OK(c, product)
}

// Delete is a soft delete. Nothing is removed, so an order placed before the
// product was withdrawn still renders.
func (h *ProductHandler) Delete(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), id); err != nil {
		h.fail(c, "delete product", err)
		return
	}
	response.OK(c, gin.H{"deleted": true})
}

func (h *ProductHandler) Restore(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	product, err := h.svc.Restore(c.Request.Context(), id)
	if err != nil {
		h.fail(c, "restore product", err)
		return
	}
	response.OK(c, product)
}

// toInput converts the wire shape into the service input. keys says which
// JSON keys were actually present, which is how an explicit null becomes a
// "clear this column" instruction rather than being indistinguishable from an
// omitted field.
func (r productRequest) toInput(keys map[string]json.RawMessage) models.ProductInput {
	in := models.ProductInput{
		Slug:             r.Slug,
		CategoryID:       r.CategoryID,
		ClearCategory:    explicitNull(keys, "categoryId"),
		ClearHeatLimit:   explicitNull(keys, "heatLimitC"),
		ClearCompareAt:   explicitNull(keys, "compareAtPaise"),
		Name:             r.Name,
		Description:      r.Description,
		Material:         r.Material,
		LayerHeightMm:    r.LayerHeightMm,
		WeightG:          r.WeightG,
		PrintTimeMinutes: r.PrintTimeMinutes,
		DimensionsMm:     r.DimensionsMm,
		HeatLimitC:       r.HeatLimitC,
		PricePaise:       r.PricePaise,
		CompareAtPaise:   r.CompareAtPaise,
		LeadTimeDays:     r.LeadTimeDays,
		IsMadeToOrder:    r.IsMadeToOrder,
		Status:           r.Status,
		Position:         r.Position,
	}

	if r.Variants != nil {
		in.Variants = make([]models.VariantInput, 0, len(*r.Variants))
		for _, v := range *r.Variants {
			available := true
			if v.IsAvailable != nil {
				available = *v.IsAvailable
			}
			in.Variants = append(in.Variants, models.VariantInput{
				ColourName:      strings.TrimSpace(v.ColourName),
				ColourHex:       strings.TrimSpace(v.ColourHex),
				SKU:             strings.TrimSpace(v.SKU),
				PriceDeltaPaise: v.PriceDeltaPaise,
				IsAvailable:     available,
				Position:        v.Position,
			})
		}
	}

	if r.Media != nil {
		in.Media = make([]models.MediaInput, 0, len(*r.Media))
		for _, m := range *r.Media {
			kind := strings.TrimSpace(m.Kind)
			if kind == "" {
				kind = "plain"
			}
			in.Media = append(in.Media, models.MediaInput{
				URL:      strings.TrimSpace(m.URL),
				Alt:      strings.TrimSpace(m.Alt),
				Kind:     kind,
				Width:    m.Width,
				Height:   m.Height,
				Position: m.Position,
			})
		}
	}

	return in
}
