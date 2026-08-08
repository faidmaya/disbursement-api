package middleware

import (
	"net/http"
	"strings"

	"disbursement-platform/internal/utils"

	"github.com/gin-gonic/gin"
)

func JWTMiddleware(secret string) gin.HandlerFunc {

	return func(c *gin.Context) {

		authHeader := c.GetHeader("Authorization")

		if authHeader == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "missing authorization header",
			})
			c.Abort()
			return
		}

		splitToken := strings.Split(authHeader, " ")

		if len(splitToken) != 2 || splitToken[0] != "Bearer" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "invalid authorization format",
			})
			c.Abort()
			return
		}

		claims, err := utils.ValidateJWT(splitToken[1], secret)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "invalid token",
			})
			c.Abort()
			return
		}

		// normalize claim types to string
		var usernameStr, roleStr string
		if v, ok := claims["username"].(string); ok {
			usernameStr = v
		}
		if v, ok := claims["role"].(string); ok {
			roleStr = v
		}

		c.Set("username", usernameStr)
		c.Set("role", roleStr)

		c.Next()
	}
}