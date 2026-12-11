// Package router wires every route in one readable file. If an endpoint is not
// listed here it does not exist.
package router

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/handler/admin"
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
		middleware.CORS(cfg.CORSOrigins, log),
	)

	r.NoRoute(func(c *gin.Context) {
		response.NotFound(c, "No such endpoint.")
	})

	// Dependencies, built once at boot.
	adminRepo := repository.NewAdminRepo(database)
	categoryRepo := repository.NewCategoryRepo(database)
	productRepo := repository.NewProductRepo(database)
	orderRepo := repository.NewOrderRepo(database)
	quoteRepo := repository.NewQuoteRepo(database)
	settingsRepo := repository.NewSettingsRepo(database)
	dashboardRepo := repository.NewDashboardRepo(database)

	authSvc := service.NewAuthService(adminRepo, cfg.JWTSecret,
		cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	catalogueSvc := service.NewCatalogueService(productRepo, categoryRepo)
	orderSvc := service.NewOrderService(orderRepo, productRepo, settingsRepo, cfg.WhatsAppNumber)
	quoteSvc := service.NewQuoteService(quoteRepo)
	settingsSvc := service.NewSettingsService(settingsRepo)
	dashboardSvc := service.NewDashboardService(dashboardRepo, quoteRepo)
	adminOrderSvc := service.NewAdminOrderService(orderRepo)
	adminProductSvc := service.NewAdminProductService(productRepo, categoryRepo)
	adminCategorySvc := service.NewAdminCategoryService(categoryRepo, productRepo)

	catalogue := public.NewCatalogueHandler(catalogueSvc, log)
	orders := public.NewOrderHandler(orderSvc, log)
	quotes := public.NewQuoteHandler(quoteSvc, log)
	shopConfig := public.NewConfigHandler(settingsSvc, log)
	health := public.NewHealthHandler(func(c *gin.Context) error {
		return database.Health(c.Request.Context())
	})

	adminAuth := admin.NewAuthHandler(authSvc, cfg.IsProduction(), log)
	adminDashboard := admin.NewDashboardHandler(dashboardSvc, log)
	adminProducts := admin.NewProductHandler(adminProductSvc, log)
	adminCategories := admin.NewCategoryHandler(adminCategorySvc, log)
	adminOrders := admin.NewOrderHandler(adminOrderSvc, log)
	adminQuotes := admin.NewQuoteHandler(quoteSvc, log)
	adminSettings := admin.NewSettingsHandler(settingsSvc, log)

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

			// Only the settings the storefront needs, as an explicit struct.
			read.GET("/shop-config", shopConfig.Get)
		}

		// Public writes. Each gets its own tighter bucket, keyed by IP.
		v1.POST("/orders",
			middleware.RateLimit(5, 10*time.Minute),
			orders.Create)

		v1.GET("/orders/:orderNumber",
			middleware.RateLimit(20, time.Hour),
			orders.Track)

		v1.POST("/quotes",
			middleware.RateLimit(3, time.Hour),
			quotes.Create)

		// Still to come: POST /uploads/sign.
	}

	adminGroup := r.Group("/api/v1/admin")
	{
		// Login, refresh and logout sit outside RequireAdmin, and they have
		// to: login has no token yet, and refresh and logout are reached
		// precisely when the access token has expired. Each is guarded by
		// what it holds instead — a password, or a refresh cookie that must
		// hash to a live row.
		adminGroup.POST("/auth/login",
			middleware.RateLimit(5, 15*time.Minute),
			adminAuth.Login)
		adminGroup.POST("/auth/refresh",
			middleware.RateLimit(60, time.Hour),
			adminAuth.Refresh)
		adminGroup.POST("/auth/logout", adminAuth.Logout)

		// Everything below needs a valid access token and an active account.
		// The rate limit is keyed on the account rather than the IP, because
		// both owners may share one office connection.
		authed := adminGroup.Group("")
		authed.Use(
			middleware.RequireAdmin(authSvc, log),
			middleware.RateLimitBy(600, time.Minute, func(c *gin.Context) string {
				if u := middleware.AdminUserOf(c); u != nil {
					return u.ID
				}
				return ""
			}),
		)
		{
			authed.GET("/auth/me", adminAuth.Me)
			authed.POST("/auth/password", adminAuth.Password)

			authed.GET("/dashboard", adminDashboard.Get)

			authed.GET("/products", adminProducts.List)
			authed.POST("/products", adminProducts.Create)
			authed.GET("/products/:id", adminProducts.Get)
			authed.PATCH("/products/:id", adminProducts.Update)
			authed.DELETE("/products/:id", adminProducts.Delete)
			authed.POST("/products/:id/restore", adminProducts.Restore)

			authed.GET("/categories", adminCategories.List)
			authed.POST("/categories", adminCategories.Create)
			authed.GET("/categories/:id", adminCategories.Get)
			authed.PATCH("/categories/:id", adminCategories.Update)
			authed.DELETE("/categories/:id", adminCategories.Delete)

			authed.GET("/orders", adminOrders.List)
			authed.GET("/orders/:id", adminOrders.Get)
			authed.PATCH("/orders/:id/status", adminOrders.Status)
			authed.PATCH("/orders/:id/payment", adminOrders.Payment)
			authed.PATCH("/orders/:id/note", adminOrders.Note)

			authed.GET("/quotes", adminQuotes.List)
			authed.GET("/quotes/:id", adminQuotes.Get)
			authed.PATCH("/quotes/:id", adminQuotes.Update)

			authed.GET("/settings", adminSettings.Get)
			authed.PUT("/settings", adminSettings.Put)
		}
	}

	return r
}
