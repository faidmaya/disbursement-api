package middleware

import (
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// perKeyLimiter stores token bucket limiters per key
var perKeyLimiter = struct {
	m map[string]*rate.Limiter
	sync.Mutex
}{m: make(map[string]*rate.Limiter)}

func getLimiter(key string, r rate.Limit, b int) *rate.Limiter {
	perKeyLimiter.Lock()
	defer perKeyLimiter.Unlock()
	lim, exists := perKeyLimiter.m[key]
	if !exists {
		lim = rate.NewLimiter(r, b)
		perKeyLimiter.m[key] = lim
	}
	return lim
}

// RateLimit returns a middleware that limits requests per user key (username or IP) to maxPerMin requests per minute with burst.
func RateLimit(maxPerMin int, burst int) gin.HandlerFunc {
	if maxPerMin <= 0 {
		maxPerMin = 120
	}
	ratePerSec := rate.Limit(float64(maxPerMin) / 60.0)
	return func(c *gin.Context) {
		var key string
		if v, ok := c.Get("username"); ok {
			if s, ok2 := v.(string); ok2 && s != "" {
				key = s
			}
		}
		if key == "" {
			key = c.ClientIP()
		}
		// include method+path to allow separate buckets per route
		key = key + "|" + c.Request.Method + "|" + c.FullPath()
		lim := getLimiter(key, ratePerSec, burst)
		if !lim.Allow() {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "rate limit exceeded"})
			c.Abort()
			return
		}
		c.Next()
	}
}
