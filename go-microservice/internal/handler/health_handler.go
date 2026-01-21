package handler

import (
	"net/http"

	"github.com/username/go-microservice/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type HealthHandler struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewHealthHandler(db *gorm.DB, redis *redis.Client) *HealthHandler {
	return &HealthHandler{
		db:    db,
		redis: redis,
	}
}

func (h *HealthHandler) HealthCheck(c *gin.Context) {
	healthStatus := gin.H{
		"status":  "healthy",
		"service": "go-microservice",
		"checks":  gin.H{},
	}

	// Database check
	if h.db != nil {
		sqlDB, err := h.db.DB()
		if err != nil {
			healthStatus["checks"].(gin.H)["database"] = gin.H{"status": "unhealthy", "error": err.Error()}
			healthStatus["status"] = "unhealthy"
		} else if err := sqlDB.Ping(); err != nil {
			healthStatus["checks"].(gin.H)["database"] = gin.H{"status": "unhealthy", "error": err.Error()}
			healthStatus["status"] = "unhealthy"
		} else {
			stats := sqlDB.Stats()
			healthStatus["checks"].(gin.H)["database"] = gin.H{
				"status":           "healthy",
				"open_connections": stats.OpenConnections,
				"in_use":           stats.InUse,
				"idle":             stats.Idle,
			}
		}
	}

	// Redis check
	if h.redis != nil {
		if _, err := h.redis.Ping(c).Result(); err != nil {
			healthStatus["checks"].(gin.H)["redis"] = gin.H{"status": "unhealthy", "error": err.Error()}
			healthStatus["status"] = "unhealthy"
		} else {
			healthStatus["checks"].(gin.H)["redis"] = gin.H{"status": "healthy"}
		}
	}

	if healthStatus["status"] == "healthy" {
		response.Success(c, http.StatusOK, "Service is healthy", healthStatus)
	} else {
		response.Error(c, http.StatusServiceUnavailable, "Service is unhealthy", healthStatus)
	}
}