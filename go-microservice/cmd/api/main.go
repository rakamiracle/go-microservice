package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/username/go-microservice/config"
	"github.com/username/go-microservice/internal/handler"
	"github.com/username/go-microservice/internal/middleware"
	"github.com/username/go-microservice/internal/repository"
	"github.com/username/go-microservice/internal/service"
	"github.com/username/go-microservice/pkg/database"
	"github.com/username/go-microservice/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func main() {
	// Load configuration
	cfg := config.LoadConfig()

	// Initialize logger
	logger.InitLogger(
		cfg.Logging.Level,
		cfg.Logging.Encoding,
		cfg.Logging.OutputPaths,
	)
	
	zap.L().Info("Starting microservice...", 
		zap.String("version", "1.0.0"),
		zap.String("environment", cfg.Server.Mode),
	)

	// Initialize database
	db := database.InitDB()
	defer database.CloseDB()

	// Initialize Redis (optional)
	var redisClient *redis.Client
	if cfg.Redis.Host != "" {
		redisClient = redis.NewClient(&redis.Options{
			Addr:     cfg.Redis.Host,
			Password: cfg.Redis.Password,
			DB:       cfg.Redis.DB,
			PoolSize: cfg.Redis.PoolSize,
		})

		// Test Redis connection
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := redisClient.Ping(ctx).Result(); err != nil {
			zap.L().Warn("Redis connection failed, continuing without Redis", zap.Error(err))
			redisClient = nil
		} else {
			zap.L().Info("Redis connection established")
		}
	}

	// Set Gin mode
	gin.SetMode(cfg.Server.Mode)
	
	// Create Gin router
	router := gin.New()
	
	// Global middleware
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery
		
		c.Next()
		
		latency := time.Since(start)
		status := c.Writer.Status()
		method := c.Request.Method
		ip := c.ClientIP()
		errors := c.Errors.String()
		
		if errors != "" {
			zap.L().Error("HTTP Request",
				zap.Int("status", status),
				zap.String("method", method),
				zap.String("path", path),
				zap.String("query", query),
				zap.String("ip", ip),
				zap.Duration("latency", latency),
				zap.String("errors", errors),
			)
		} else {
			zap.L().Info("HTTP Request",
				zap.Int("status", status),
				zap.String("method", method),
				zap.String("path", path),
				zap.String("query", query),
				zap.String("ip", ip),
				zap.Duration("latency", latency),
			)
		}
	})

	// Initialize repositories
	userRepo := repository.NewUserRepository(db)
	
	// Initialize services
	userService := service.NewUserService(userRepo, cfg)
	
	// Initialize handlers
	userHandler := handler.NewUserHandler(userService)
	healthHandler := handler.NewHealthHandler(db, redisClient)
	
	// Public routes
	public := router.Group("/api/v1")
	{
		public.POST("/register", userHandler.Register)
		public.POST("/login", userHandler.Login)
		public.GET("/health", healthHandler.HealthCheck)
	}
	
	// Protected routes (require authentication)
	protected := router.Group("/api/v1")
	protected.Use(middleware.AuthMiddleware(cfg))
	{
		// User routes
		protected.GET("/profile", userHandler.GetProfile)
		protected.PUT("/profile", userHandler.UpdateProfile)
		
		// Admin routes
		admin := protected.Group("/admin")
		admin.Use(middleware.RoleMiddleware("admin"))
		{
			admin.GET("/users", userHandler.ListUsers)
		}
	}
	
	// Start server
	server := &http.Server{
		Addr:         ":" + cfg.Server.Port,
		Handler:      router,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeout) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeout) * time.Second,
		IdleTimeout:  time.Duration(cfg.Server.IdleTimeout) * time.Second,
	}
	
	// Graceful shutdown
	go func() {
		zap.L().Info(fmt.Sprintf("Server is running on port %s", cfg.Server.Port))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			zap.L().Fatal("Failed to start server", zap.Error(err))
		}
	}()
	
	// Wait for interrupt signal
	quit