// Package public holds the storefront HTTP handlers. They bind and validate
// input, call a service, and render the envelope. No SQL, no business rules.
package public

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

type CatalogueHandler struct {
	svc *service.CatalogueService
	log *slog.Logger
}

func NewCatalogueHandler(s *service.CatalogueService, l *slog.Logger) *CatalogueHandler {
	return &CatalogueHandler{svc: s, log: l}
}

// ListCategories serves the home page grid and the shop filter rail.
func (h *CatalogueHandler) ListCategories(c *gin.Context) {
	cats, err := h.svc.Categories(c.Request.Context())
	if err != nil {
		h.fail(c, "list categories", err)
		return
	}
	response.OK(c, cats)
}

// ListProducts serves /shop, /c/[category] and the home page "new this week".
func (h *CatalogueHandler) ListProducts(c *gin.Context) {
	f := models.ProductFilter{
		IDs:           c.QueryArray("ids"),
		CategorySlugs: c.QueryArray("category"),
		Materials:     c.QueryArray("material"),
		Colour:        strings.TrimSpace(c.Query("colour")),
		Sort:          strings.TrimSpace(c.Query("sort")),
	}

	if v, ok := parseOptionalInt(c, "minPaise"); ok {
		f.MinPaise = v
	}
	if v, ok := parseOptionalInt(c, "maxPaise"); ok {
		f.MaxPaise = v
	}
	if raw := c.Query("page"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			f.Page = n
		}
	}
	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			response.ValidationFailed(c, map[string]string{"limit": "Limit must be a number."})
			return
		}
		f.Limit = n
	}

	list, err := h.svc.ListProducts(c.Request.Context(), f)
	if err != nil {
		h.fail(c, "list products", err)
		return
	}

	response.Paginated(c, list.Products, response.Meta{
		Page:  list.Page,
		Limit: list.Limit,
		Total: list.Total,
	})
}

// GetProduct serves /p/[slug].
func (h *CatalogueHandler) GetProduct(c *gin.Context) {
	slug := strings.TrimSpace(c.Param("slug"))
	if slug == "" {
		response.NotFound(c, "That product does not exist.")
		return
	}

	detail, err := h.svc.GetProduct(c.Request.Context(), slug)
	if err != nil {
		h.fail(c, "get product", err)
		return
	}

	response.OK(c, gin.H{
		"product": detail.Product,
		"related": detail.Related,
	})
}

// fail maps service errors to HTTP. This is the only place that mapping
// happens, so a new sentinel is handled once.
func (h *CatalogueHandler) fail(c *gin.Context, op string, err error) {
	var fe *service.FieldError
	switch {
	case errors.As(err, &fe):
		response.ValidationFailed(c, fe.Fields)
	case errors.Is(err, service.ErrNotFound):
		response.NotFound(c, "That product does not exist.")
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

func parseOptionalInt(c *gin.Context, key string) (*int, bool) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return nil, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return nil, false
	}
	return &n, true
}

// HealthHandler answers the platform's liveness probe.
type HealthHandler struct {
	ping func(c *gin.Context) error
}

func NewHealthHandler(ping func(c *gin.Context) error) *HealthHandler {
	return &HealthHandler{ping: ping}
}

// Live answers "is the process up" and nothing else. It never touches the
// database, on purpose: the uptime pinger calls it every few minutes, and a
// call that reached Postgres would keep a scale-to-zero database awake all
// month and use up its free compute hours. /health is the deep check.
func (h *HealthHandler) Live(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response.OK(c, gin.H{"status": "ok"})
}

func (h *HealthHandler) Health(c *gin.Context) {
	if err := h.ping(c); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"data": gin.H{"status": "degraded", "db": "down"},
		})
		return
	}
	response.OK(c, gin.H{"status": "ok", "db": "ok"})
}
