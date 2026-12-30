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
	"github.com/Ash-0002/utsushi/backend/internal/notify"
	"github.com/Ash-0002/utsushi/backend/internal/payu"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
	"github.com/Ash-0002/utsushi/backend/internal/storage"
)

func New(cfg *config.Config, database *db.DB, log *slog.Logger) *gin.Engine {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()

	// Gin's own proxy trust stays off: it needs the proxy's address range,
	// which a host like Render does not publish. The client address behind a
	// platform proxy comes from TrustedProxyHops below instead.
	_ = r.SetTrustedProxies(nil)
	r.RedirectTrailingSlash = true

	// Order matters: an id before anything that logs, recover before anything
	// that can panic, CORS before the preflight short-circuits.
	r.Use(
		middleware.TrustedProxyHops(cfg.TrustedProxyHops),
		middleware.SiteProxy(cfg.SiteProxySecret),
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

	// The owner's order alert email. Built once, and the one place that says
	// out loud whether it is switched on: a line per order would be noise,
	// and a server that quietly sends nothing is how the owner misses a sale.
	alertSender := notify.New(notify.Config{
		APIKey:   cfg.OrderAlert.APIKey,
		From:     cfg.OrderAlert.From,
		To:       cfg.OrderAlert.To,
		Endpoint: cfg.OrderAlert.Endpoint,
		Timeout:  cfg.OrderAlert.Timeout,
	})
	if alertSender.Enabled() {
		log.Info("order alert emails enabled", "to", cfg.OrderAlert.To)
	} else {
		log.Info("order alert emails disabled",
			"reason", "RESEND_API_KEY is not set",
			"effect", "orders are taken as before and nothing is emailed")
	}

	// Object storage. Built once; says out loud whether it is on, and warns
	// about the two mistakes that fail silently (a private API address as
	// the public URL, and customer files in the public bucket).
	signer := storage.New(storage.Config{
		AccountID:       cfg.R2.AccountID,
		AccessKeyID:     cfg.R2.AccessKeyID,
		SecretAccessKey: cfg.R2.SecretAccessKey,
		Bucket:          cfg.R2.Bucket,
		PrivateBucket:   cfg.R2.PrivateBucket,
		PublicBaseURL:   cfg.R2.PublicBaseURL,
		Endpoint:        cfg.R2.Endpoint,
	})
	if signer.Enabled() {
		log.Info("image and file uploads enabled", "bucket", cfg.R2.Bucket)
		for _, w := range signer.Warnings() {
			log.Warn("storage config", "warning", w)
		}
	} else {
		log.Info("image and file uploads disabled",
			"reason", "one of R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY, R2_BUCKET is empty",
			"effect", "uploads answer 503; paste image URLs by hand")
	}
	uploadSvc := service.NewUploadService(signer)

	authSvc := service.NewAuthService(adminRepo, cfg.JWTSecret,
		cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	catalogueSvc := service.NewCatalogueService(productRepo, categoryRepo)
	promoRepo := repository.NewPromoRepo(database)
	instagramRepo := repository.NewInstagramRepo(database)
	promoSvc := service.NewPromoService(promoRepo)
	orderSvc := service.NewOrderService(orderRepo, productRepo, settingsRepo, promoSvc,
		cfg.WhatsAppNumber, alertSender, cfg.OrderAlert.AdminBaseURL, log)
	quoteSvc := service.NewQuoteService(quoteRepo, uploadSvc, alertSender, cfg.OrderAlert.AdminBaseURL, log)
	settingsSvc := service.NewSettingsService(settingsRepo)
	dashboardSvc := service.NewDashboardService(dashboardRepo, quoteRepo)
	adminOrderSvc := service.NewAdminOrderService(orderRepo, productRepo)

	// Online payment through PayU. Dormant without PAYU_KEY and PAYU_SALT:
	// the service stays nil, the endpoints answer "not available", checkout
	// does not offer it, and the manual UPI flow carries on exactly as before.
	var paymentSvc *service.PaymentService
	if cfg.PayU.Enabled() {
		account := payu.Account{
			Key: cfg.PayU.Key, Salt: cfg.PayU.Salt, Live: cfg.PayU.Live,
			PaymentURL: cfg.PayU.PaymentURL, VerifyURL: cfg.PayU.VerifyURL,
		}
		paymentSvc = service.NewPaymentService(orderRepo, repository.NewPaymentRepo(database),
			service.PaymentConfig{
				Account: account, ReturnURL: cfg.PayU.ReturnURL(), UPIOnly: cfg.PayU.UPIOnly,
			},
			payu.NewClient(account), alertSender, cfg.OrderAlert.AdminBaseURL, log)
		orderSvc.SetOnlinePayments(true)
		settingsSvc.SetOnlinePayments(true)
		mode := "test"
		if cfg.PayU.Live {
			mode = "live"
		}
		log.Info("online payment (PayU) enabled", "mode", mode, "upi_only", cfg.PayU.UPIOnly,
			"return_url", cfg.PayU.ReturnURL())
	} else {
		log.Info("online payment (PayU) disabled",
			"reason", "PAYU_KEY and PAYU_SALT are not set",
			"effect", "customers pay by the manual UPI flow")
	}
	adminProductSvc := service.NewAdminProductService(productRepo, categoryRepo)
	adminCategorySvc := service.NewAdminCategoryService(categoryRepo, productRepo)
	adminPromoSvc := service.NewAdminPromoService(promoRepo)
	instagramSvc := service.NewInstagramService(instagramRepo)

	catalogue := public.NewCatalogueHandler(catalogueSvc, log)
	orders := public.NewOrderHandler(orderSvc, log)
	quotes := public.NewQuoteHandler(quoteSvc, log)
	uploads := public.NewUploadHandler(uploadSvc, log)
	promos := public.NewPromoHandler(promoSvc, log)
	instagram := public.NewInstagramHandler(instagramSvc, log)
	shopConfig := public.NewConfigHandler(settingsSvc, log)
	health := public.NewHealthHandler(func(c *gin.Context) error {
		return database.Health(c.Request.Context())
	})

	payments := public.NewPaymentHandler(paymentSvc, cfg.PayU.SiteURL, log)

	adminAuth := admin.NewAuthHandler(authSvc, cfg.IsProduction(), log)
	adminDashboard := admin.NewDashboardHandler(dashboardSvc, log)
	adminProducts := admin.NewProductHandler(adminProductSvc, log)
	adminCategories := admin.NewCategoryHandler(adminCategorySvc, log)
	adminOrders := admin.NewOrderHandler(adminOrderSvc, log)
	adminPayments := admin.NewPaymentHandler(paymentSvc, adminOrderSvc, log)
	adminQuotes := admin.NewQuoteHandler(quoteSvc, log)
	adminUploads := admin.NewUploadHandler(uploadSvc, log)
	adminSettings := admin.NewSettingsHandler(settingsSvc, log)
	adminPromos := admin.NewPromoHandler(adminPromoSvc, log)
	adminInstagram := admin.NewInstagramHandler(instagramSvc, log)

	r.GET("/health", health.Health)
	r.GET("/livez", health.Live)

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

			// The "From the studio" strip, managed in the admin panel.
			read.GET("/instagram", instagram.List)
		}

		/*
		 * Public writes, keyed by IP.
		 *
		 * The order bucket is deliberately loose. Most of this shop's
		 * traffic arrives from Instagram, which means Indian mobile
		 * networks, which means carrier-grade NAT: thousands of Jio or
		 * Airtel subscribers can share one public address. An earlier
		 * value of 5 per 10 minutes would have turned the sixth genuine
		 * customer behind a shared address into a 429 and a lost sale,
		 * and the shop would never learn why.
		 *
		 * A tight limit buys little here anyway. An order costs the
		 * attacker a valid phone and address, creates no charge, and
		 * reserves no stock, so flooding gains nothing but junk rows the
		 * owner can cancel. The limit exists to stop a runaway script,
		 * not to ration customers, so it is set where a script trips it
		 * and a neighbourhood does not.
		 */
		v1.POST("/orders",
			middleware.RateLimit(40, 10*time.Minute),
			orders.Create)

		// "Is this code good?" is a code-guessing oracle, so it is much
		// tighter than the order bucket. A genuine customer tries a code
		// once or twice; 15 per 10 minutes covers a household behind one
		// address and still makes guessing a six-letter code hopeless.
		v1.POST("/promo/preview",
			middleware.RateLimit(15, 10*time.Minute),
			promos.Preview)

		v1.GET("/orders/:orderNumber",
			middleware.RateLimit(20, time.Hour),
			orders.Track)

		// PayU. Start is keyed to an order number and phone, like tracking, but
		// it only creates a pending attempt, so it is looser than tracking.
		// Return and webhook are PayU's own calls (a customer's browser and
		// PayU's servers), so they get room: a limit that a busy hour could
		// trip would strand a paid customer on a pending page.
		v1.POST("/payments/payu/start",
			middleware.RateLimit(30, 10*time.Minute),
			payments.Start)
		v1.POST("/payments/payu/return",
			middleware.RateLimit(60, 10*time.Minute),
			payments.Return)
		v1.GET("/payments/payu/return", payments.ReturnPage)
		v1.POST("/payments/payu/webhook",
			middleware.RateLimit(300, 10*time.Minute),
			payments.Webhook)

		// Same NAT reasoning as orders. A quote is cheaper to abuse than an
		// order because it has no address to type, so this stays tighter --
		// but 3 an hour for a whole apartment block was not a spam control,
		// it was a queue.
		v1.POST("/quotes",
			middleware.RateLimit(15, time.Hour),
			quotes.Create)

		// Customer file uploads. Signing is cheap but each signed upload can
		// become a 50 MB object, so the limit is per hour and modest. A quote
		// needs one model and at most four photos: five signs.
		v1.POST("/uploads/sign",
			middleware.RateLimit(25, time.Hour),
			uploads.Sign)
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
			authed.POST("/orders", adminOrders.Create)
			authed.GET("/orders/sources", adminOrders.Sources)
			authed.GET("/orders/:id", adminOrders.Get)
			authed.PATCH("/orders/:id/items/:itemId", adminOrders.ItemDone)
			authed.PATCH("/orders/:id/status", adminOrders.Status)
			authed.PATCH("/orders/:id/payment", adminOrders.Payment)
			authed.POST("/orders/:id/payment/recheck", adminPayments.Recheck)
			authed.PATCH("/orders/:id/note", adminOrders.Note)

			authed.GET("/quotes", adminQuotes.List)
			authed.GET("/quotes/:id", adminQuotes.Get)
			authed.PATCH("/quotes/:id", adminQuotes.Update)

			authed.POST("/uploads/sign", adminUploads.Sign)

			authed.GET("/promos", adminPromos.List)
			authed.POST("/promos", adminPromos.Create)
			authed.PATCH("/promos/:id", adminPromos.Update)
			authed.DELETE("/promos/:id", adminPromos.Delete)

			authed.GET("/instagram", adminInstagram.List)
			authed.POST("/instagram", adminInstagram.Create)
			authed.PATCH("/instagram/:id", adminInstagram.Update)
			authed.DELETE("/instagram/:id", adminInstagram.Delete)

			authed.GET("/settings", adminSettings.Get)
			authed.PUT("/settings", adminSettings.Put)
		}
	}

	return r
}
