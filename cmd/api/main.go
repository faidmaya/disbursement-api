package main

import (

	"disbursement-platform/internal/config"
	"disbursement-platform/internal/database"
	"disbursement-platform/internal/handler"
	"disbursement-platform/internal/middleware"
	"disbursement-platform/internal/repository"
	"disbursement-platform/internal/service"
	"disbursement-platform/internal/dto"
	"disbursement-platform/internal/logger"
	"disbursement-platform/internal/cleanup"

	"github.com/gin-gonic/gin"
	"time"
)

func main() {

	// Load configuration
	cfg := config.LoadConfig()

	// init logger early so all startup logs are structured
	logger.Init()

	// Connect database
	db, err := database.Connect(cfg)
	if err != nil {
		logger.Error("db_connect_failed", map[string]interface{}{"error": err.Error()})
		panic(err)
	}

	// start background cleaners (idempotency GC)
	cleanup.StartIdempotencyCleaner(db, 1*time.Hour)

	// Repository
	disbursementRepo := repository.NewDisbursementRepository(db)
	idempotencyRepo := repository.NewIdempotencyRepository(db)
	auditLogRepo := repository.NewAuditLogRepository(db)
	userRepo := repository.NewUserRepository(db)
	refreshTokenRepo := repository.NewRefreshTokenRepository(db)

	// Service
	disbursementService := service.NewDisbursementService(
		disbursementRepo,
		idempotencyRepo,
		auditLogRepo,
	)
	authService := service.NewAuthService(
		userRepo,
		refreshTokenRepo,
		cfg,
	)

	// Handler
	disbursementHandler := handler.NewDisbursementHandler(
		disbursementService,
	)
	authHandler := handler.NewAuthHandler(
		authService,
	)

	// Seed default users (if not exists)
	_ = authService.Register(dto.RegisterRequest{Username: "superadmin", Password: "superadmin123", Role: "superadmin"})
	_ = authService.Register(dto.RegisterRequest{Username: "admin", Password: "admin123", Role: "admin"})
	_ = authService.Register(dto.RegisterRequest{Username: "operator", Password: "operator123", Role: "operator"})

	// init logger
	logger.Init()
	// Create Gin router
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.RequestIDMiddleware())
	router.Use(middleware.LoggingMiddleware())

	// Health Check - check DB connectivity
	router.GET("/health", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil {
			c.JSON(503, gin.H{"status": "down", "error": "db unavailable"})
			return
		}
		if err := sqlDB.Ping(); err != nil {
			c.JSON(503, gin.H{"status": "down", "error": "db ping failed"})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})

	// Disbursement
	authorized := router.Group("/")
	authorized.Use(middleware.JWTMiddleware(cfg.JWTSecret))

	// Disbursement endpoints
	// Create: operator, admin, superadmin (rate-limited 30/min)
	authorized.POST(
		"/disbursements",
		middleware.RequireRole("operator", "admin", "superadmin"),
		middleware.RateLimit(30, 30),
		disbursementHandler.Create,
	)
	// Batch create (bonus) - same rate limit
	authorized.POST(
		"/disbursements/batch",
		middleware.RequireRole("operator", "admin", "superadmin"),
		middleware.RateLimit(30, 30),
		disbursementHandler.BatchCreate,
	)
	// List and get (higher rate)
	authorized.GET("/disbursements", middleware.RateLimit(120, 120), disbursementHandler.List)
	authorized.GET("/disbursements/:id", middleware.RateLimit(120, 120), disbursementHandler.Get)

	// Update status: admin and superadmin
	authorized.PATCH(
		"/disbursements/:id/status",
		middleware.RequireRole("admin", "superadmin"),
		disbursementHandler.Approve,
	)

	// Delete: only superadmin
	authorized.DELETE(
		"/disbursements/:id",
		middleware.RequireRole("superadmin"),
		disbursementHandler.Delete,
	)

	// Auth
	
	router.POST("/auth/login", authHandler.Login)
	router.POST("/auth/refresh", authHandler.Refresh)
	router.POST("/auth/logout", authHandler.Logout)

	// Audit logs (superadmin)
	auditHandler := handler.NewAuditHandler(auditLogRepo)
	authorized.GET("/audit-logs", middleware.RequireRole("superadmin"), auditHandler.List)

	logger.Info("server_starting", map[string]interface{}{"port": cfg.AppPort})

	err = router.Run(":" + cfg.AppPort)
	if err != nil {
		logger.Error("server_run_failed", map[string]interface{}{"error": err.Error()})
		panic(err)
	}
}
