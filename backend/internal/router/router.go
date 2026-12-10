// Package router wires every route in one readable file. If an endpoint is not
// listed here it does not exist.
package router

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/handler/public"
	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

func New(cfg *config.Config, database *db.DB, log *slog.Logger) *gin.Engine {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()

	// The platform terminates TLS and forwards; trust only its header.
	_ = r.SetTrustedProxies(nil)
	r.RedirectTrailingSlash = true

	// Order matters: an id before anything that logs, recover before anything
	// that can panic, CORS before the preflight short-circuits.
	r.Use(
		middleware.RequestID(),
		middleware.Recover(log),
		middleware.Logger(log),
		middleware.SecurityHeaders(cfg.IsProduction()),
		middleware.CORS(cfg.CORSOrigins),
	)

	r.NoRoute(func(c *gin.Context) {
		response.NotFound(c, "No such endpoint.")
	})

	// Dependencies, built once at boot.
	categoryRepo := repository.NewCategoryRepo(database)
	productRepo := repository.NewProductRepo(database)
	orderRepo := repository.NewOrderRepo(database)
	settingsRepo := repository.NewSettingsRepo(database)

	catalogueSvc := service.NewCatalogueService(productRepo, categoryRepo)
	orderSvc := service.NewOrderService(orderRepo, productRepo, settingsRepo, cfg.WhatsAppNumber)

	catalogue := public.NewCatalogueHandler(catalogueSvc, log)
	orders := public.NewOrderHandler(orderSvc, log)
	health := public.NewHealthHandler(func(c *gin.Context) error {
		return database.Health(c.Request.Context())
	})

	r.GET("/health", health.Health)

	v1 := r.Group("/api/v1")
	{
		// Public reads. Generous limit: these are cached by the frontend and
		// a crawler hitting every product page is legitimate traffic.
		read := v1.Group("")
		read.Use(middleware.RateLimit(120, time.Minute))
		{
			read.GET("/categories", catalogue.ListCategories)
			read.GET("/products", catalogue.ListProducts)
			read.GET("/products/:slug", catalogue.GetProduct)
		}

		// Public writes. Each gets its own tighter bucket, keyed by IP.
		v1.POST("/orders",
			middleware.RateLimit(5, 10*time.Minute),
			orders.Create)

		v1.GET("/orders/:orderNumber",
			middleware.RateLimit(20, time.Hour),
			orders.Track)

		// Still to come: POST /quotes, POST /uploads/sign.
	}

	return r
}
