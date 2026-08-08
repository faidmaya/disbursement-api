package middleware

import (
	"time"

	"disbursement-platform/internal/logger"
	"github.com/gin-gonic/gin"
)

// LoggingMiddleware emits a structured JSON log per request with minimal fields.
func LoggingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		lat := time.Since(start)
		status := c.Writer.Status()
		requestID, _ := c.Get("request_id")
		user, _ := c.Get("username")

		fields := map[string]interface{}{
			"request_id":  requestID,
			"method":      c.Request.Method,
			"path":        c.Request.URL.Path,
			"status_code": status,
			"latency_ms":  lat.Milliseconds(),
			"user":        user,
		}

		logger.Info("http_request", fields)
	}
}