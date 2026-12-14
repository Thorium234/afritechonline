package routes

import (
	"database/sql"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"

	"github.com/Thorium234/afritechonline/backend/config"
	"github.com/Thorium234/afritechonline/backend/internal/auth"
	"github.com/Thorium234/afritechonline/backend/internal/customers"
	"github.com/Thorium234/afritechonline/backend/internal/invoices"
	"github.com/Thorium234/afritechonline/backend/internal/mikrotik"
	"github.com/Thorium234/afritechonline/backend/internal/models"
	"github.com/Thorium234/afritechonline/backend/internal/mpesa"
	"github.com/Thorium234/afritechonline/backend/internal/packages"
	"github.com/Thorium234/afritechonline/backend/internal/payments"
	"github.com/Thorium234/afritechonline/backend/internal/radius"
	"github.com/Thorium234/afritechonline/backend/internal/reports"
	"github.com/Thorium234/afritechonline/backend/internal/subscriptions"
	"github.com/Thorium234/afritechonline/backend/internal/tuma"
	"github.com/Thorium234/afritechonline/backend/internal/users"
	"github.com/Thorium234/afritechonline/backend/middleware"
	"github.com/Thorium234/afritechonline/backend/pkg/token"
)

// Setup configures the Gin engine and all routes.
func Setup(db *sql.DB, cfg *config.Config, log zerolog.Logger) *gin.Engine {
	if cfg.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.RequestLogger(log))
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.CORSMiddleware(cfg.CORSOrigins))

	if cfg.Env == "production" {
		r.Use(middleware.RequestTimeout(15 * time.Second))
	}

	// Health
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// ---- Repositories ----
	userRepo := users.New(db)
	customerRepo := customers.New(db)
	packageRepo := packages.New(db)
	subscriptionRepo := subscriptions.New(db)
	invoiceRepo := invoices.New(db)
	paymentRepo := payments.New(db)
	routerRepo := mikrotik.New(db)

	// ---- Services ----
	tokens := token.New(cfg.JWTSecret, cfg.AccessTTL, cfg.RefreshTTL)
	refreshStore := auth.NewRefreshTokenStore(db)
	authService := auth.NewService(userRepo, refreshStore, tokens, cfg.AccessTTL)

	customerService := customers.NewService(customerRepo)
	packageService := packages.NewService(packageRepo)
	subscriptionService := subscriptions.NewService(subscriptionRepo, packageService, customerService)
	invoiceService := invoices.NewService(invoiceRepo, subscriptionService)
	paymentService := payments.NewService(paymentRepo, invoiceService, subscriptionService)
	routerService := mikrotik.NewService(routerRepo, mikrotik.NewClient("", "", "", 5))
	radiusRepo := radius.New(db)
	radiusService := radius.NewService(radiusRepo)
	mpesaCallbackURL := callbackURL(cfg.BaseURL+"/api/v1/payments/mpesa/callback", cfg.MPesaCallbackSecret)
	mpesaClient := mpesa.NewClient(&mpesa.Config{
		ConsumerKey:    cfg.MPesaConsumerKey,
		ConsumerSecret: cfg.MPesaConsumerSecret,
		Shortcode:      cfg.MPesaShortcode,
		Passkey:        cfg.MPesaPasskey,
		Environment:    cfg.MPesaEnvironment,
		CallbackURL:    mpesaCallbackURL,
	})
	mpesaCredsRepo := mpesa.NewCredentialsRepository(db)
	mpesaService := mpesa.NewService(mpesaClient, mpesaCredsRepo, paymentRepo, invoiceRepo, subscriptionService)
	tumaCredsRepo := tuma.NewCredentialsRepository(db)
	tumaCallbackURL := callbackURL(cfg.BaseURL+"/api/v1/payments/tuma/callback", cfg.TumaCallbackSecret)
	tumaClient := tuma.NewClient(&tuma.Config{BaseURL: "https://api.tuma.co.ke", CallbackURL: tumaCallbackURL})
	tumaService := tuma.NewService(tumaClient, tumaCredsRepo, paymentRepo, invoiceRepo, subscriptionService, tumaCallbackURL)
	tumaHandler := tuma.NewHandler(tumaService, cfg.TumaCallbackSecret)
	reportsRepo := reports.New(db)
	reportsService := reports.NewService(reportsRepo)

	// ---- Handlers ----
	authHandler := auth.NewHandler(authService)
	customerHandler := customers.NewHandler(customerService)
	packageHandler := packages.NewHandler(packageService)
	subscriptionHandler := subscriptions.NewHandler(subscriptionService)
	invoiceHandler := invoices.NewHandler(invoiceService)
	paymentHandler := payments.NewHandler(paymentService)
	routerHandler := mikrotik.NewHandler(routerService, cfg.BaseURL)
	radiusHandler := radius.NewHandler(radiusService)
	mpesaHandler := mpesa.NewHandler(mpesaService, cfg.MPesaCallbackSecret)
	reportsHandler := reports.NewHandler(reportsService)

	// ---- Middleware ----
	authMW := middleware.NewAuthMiddleware(tokens, userRepo)
	staffOnly := middleware.RequireRole(models.RoleAdmin, models.RoleSuperAdmin, models.RoleStaff)
	adminOnly := middleware.RequireRole(models.RoleAdmin, models.RoleSuperAdmin)

	v1 := r.Group("/api/v1")

	// Auth (public)
	// Normal auth traffic gets 20 requests per minute. The endpoints that
	// create a session (register, login) get a stricter 5 per minute limit.
	a := v1.Group("/auth")
	{
		publicLimiter := middleware.NewRateLimiter(20, time.Minute).Limit()
		strictLimiter := middleware.NewRateLimiter(5, time.Minute).Limit()

		a.POST("/register", strictLimiter, authHandler.Register)
		a.POST("/login", strictLimiter, authHandler.Login)
		a.POST("/refresh", publicLimiter, authHandler.Refresh)
		a.POST("/logout", publicLimiter, authHandler.Logout)
		a.GET("/me", publicLimiter, authMW.RequireAuth(), authHandler.Me)
	}

	// Protected
	protected := v1.Group("")
	protected.Use(authMW.RequireAuth())

	// Customers
	customers := protected.Group("/customers")
	{
		customers.GET("", staffOnly, customerHandler.List)
		customers.POST("", staffOnly, customerHandler.Create)
		customers.GET("/:id", staffOnly, customerHandler.Get)
		customers.PUT("/:id", staffOnly, customerHandler.Update)
		customers.DELETE("/:id", adminOnly, customerHandler.Delete)
	}

	// Packages
	packages := protected.Group("/packages")
	{
		packages.GET("", packageHandler.List)
		packages.POST("", staffOnly, packageHandler.Create)
		packages.GET("/:id", packageHandler.Get)
		packages.PUT("/:id", staffOnly, packageHandler.Update)
		packages.DELETE("/:id", adminOnly, packageHandler.Delete)
	}

	// Subscriptions
	subscriptions := protected.Group("/subscriptions")
	subscriptions.Use(middleware.CustomerScope(customerRepo))
	{
		subscriptions.GET("", subscriptionHandler.List)
		subscriptions.POST("", staffOnly, subscriptionHandler.Create)
		subscriptions.GET("/:id", subscriptionHandler.Get)
	}

	// Invoices
	invoices := protected.Group("/invoices")
	invoices.Use(middleware.CustomerScope(customerRepo))
	{
		invoices.GET("", invoiceHandler.List)
		invoices.POST("", staffOnly, invoiceHandler.Create)
		invoices.GET("/:id", invoiceHandler.Get)
	}

	// Payments
	payments := protected.Group("/payments")
	payments.Use(middleware.CustomerScope(customerRepo))
	{
		payments.GET("", paymentHandler.List)
		payments.POST("", staffOnly, paymentHandler.Create)
		payments.GET("/:id", paymentHandler.Get)
		payments.POST("/:id/complete", staffOnly, paymentHandler.Complete)
		payments.POST("/:id/fail", staffOnly, paymentHandler.Fail)
	}

	// Router onboarding callback (public for device-to-server delivery).
	// The generated script uses GET; POST still accepts JSON.
	onboardLimiter := middleware.NewRateLimiter(30, time.Minute).Limit()
	v1.GET("/routers/register/:token", onboardLimiter, routerHandler.Register)
	v1.POST("/routers/register/:token", onboardLimiter, routerHandler.Register)

	// Routers (MikroTik)
	routers := protected.Group("/routers")
	{
		routers.POST("/onboard", staffOnly, routerHandler.Onboard)
		routers.GET("", staffOnly, routerHandler.List)
		routers.POST("", staffOnly, routerHandler.Create)
		routers.GET("/:id", staffOnly, routerHandler.Get)
		routers.PUT("/:id", staffOnly, routerHandler.Update)
		routers.DELETE("/:id", adminOnly, routerHandler.Delete)
		routers.POST("/:id/test", staffOnly, routerHandler.TestConnection)
		routers.GET("/:id/status", staffOnly, routerHandler.Status)
		routers.GET("/:id/sessions", staffOnly, routerHandler.Sessions)
	}

	// M-Pesa (callback is public for server-to-server delivery)
	v1.POST("/payments/mpesa/callback", mpesaHandler.Callback)
	mpesa := protected.Group("/payments/mpesa")
	{
		mpesa.GET("/status", staffOnly, mpesaHandler.Status)
		mpesa.POST("/credentials", staffOnly, mpesaHandler.SaveCredentials)
		mpesa.POST("/test", staffOnly, mpesaHandler.TestConnection)
		mpesa.POST("/stkpush", staffOnly, mpesaHandler.STKPush)
	}

	// Tuma (callback is public for server-to-server delivery)
	v1.POST("/payments/tuma/callback", tumaHandler.Callback)
	tuma := protected.Group("/payments/tuma")
	{
		tuma.GET("/credentials", staffOnly, tumaHandler.GetCredentials)
		tuma.POST("/credentials", staffOnly, tumaHandler.SaveCredentials)
		tuma.POST("/test", staffOnly, tumaHandler.TestConnection)
		tuma.POST("/stkpush", staffOnly, tumaHandler.STKPush)
	}

	// RADIUS
	radius := protected.Group("/radius")
	{
		radius.GET("/users", staffOnly, radiusHandler.List)
		radius.GET("/users/:username", staffOnly, radiusHandler.Get)
		radius.POST("/users", staffOnly, radiusHandler.Create)
		radius.PUT("/users/:username", staffOnly, radiusHandler.Update)
		radius.DELETE("/users/:username", adminOnly, radiusHandler.Delete)
	}

	// Reports
	reports := protected.Group("/reports")
	{
		reports.GET("/revenue", staffOnly, reportsHandler.RevenueSummary)
		reports.GET("/customers", staffOnly, reportsHandler.CustomerStats)
		reports.GET("/routers", staffOnly, reportsHandler.ActiveRouters)
	}

	return r
}

// callbackURL adds the shared secret to a callback URL. Providers that cannot
// set headers still send the secret as a query parameter.
func callbackURL(base, secret string) string {
	if secret == "" {
		return base
	}
	return base + "?secret=" + url.QueryEscape(secret)
}
