package middleware

import (
	"disbursement-platform/internal/utils"
	"github.com/gin-gonic/gin"
)

// RequestIDMiddleware generates a random token per request, sets X-Request-ID header
// and stores it in the gin context under "request_id" so it can be used by handlers/services.
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := utils.GenerateRandomToken()
		c.Set("request_id", id)
		c.Writer.Header().Set("X-Request-ID", id)
		c.Next()
	}
}
