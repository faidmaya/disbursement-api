package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// RequireRole accepts one or more allowed roles (case-insensitive).
// Example: RequireRole("admin", "superadmin")
func RequireRole(allowedRoles ...string) gin.HandlerFunc {
	// normalize allowed roles to lowercase for faster checks
	rolesMap := make(map[string]struct{})
	for _, r := range allowedRoles {
		rolesMap[strings.ToLower(r)] = struct{}{}
	}

	return func(c *gin.Context) {

		userRoleVal, exists := c.Get("role")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "role not found",
			})
			c.Abort()
			return
		}

		userRole, ok := userRoleVal.(string)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "invalid role",
			})
			c.Abort()
			return
		}

		if _, allowed := rolesMap[strings.ToLower(userRole)]; !allowed {
			c.JSON(http.StatusForbidden, gin.H{
				"error": "access denied",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}