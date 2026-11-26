package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/didip/tollbooth/v7"
	"github.com/gin-gonic/gin"
)

// RateLimitMiddleware wraps Tollbooth to enforce per-IP request rate limiting
// and returns the standard JSON error envelope on HTTP 429.
func RateLimitMiddleware(rps float64, burst int) gin.HandlerFunc {
	lmt := tollbooth.NewLimiter(rps, nil)
	lmt.SetBurst(burst)
	lmt.SetIPLookups([]string{"X-Forwarded-For", "X-Real-IP", "RemoteAddr"})

	return func(c *gin.Context) {
		httpErr := tollbooth.LimitByRequest(lmt, c.Writer, c.Request)
		if httpErr != nil {
			RespondError(c, httpErr.StatusCode, "Too many requests", httpErr.Message)
			c.Abort()
			return
		}
		c.Next()
	}
}

// AIRateLimitMiddleware enforces a strict in-memory sliding-window rate limit
// per authenticated User ID (or client IP) to protect AI / Groq API quotas.
func AIRateLimitMiddleware(maxRequests int, window time.Duration) gin.HandlerFunc {
	var (
		mu      sync.Mutex
		buckets = make(map[string][]time.Time)
	)

	return func(c *gin.Context) {
		key := "ip:" + c.ClientIP()
		if val, exists := c.Get(ContextUserIDKey); exists {
			if uid, ok := val.(uint); ok && uid > 0 {
				key = fmt.Sprintf("user:%d", uid)
			}
		}

		now := time.Now()
		cutoff := now.Add(-window)

		mu.Lock()
		timestamps := buckets[key]
		valid := timestamps[:0]
		for _, ts := range timestamps {
			if ts.After(cutoff) {
				valid = append(valid, ts)
			}
		}

		if len(valid) >= maxRequests {
			buckets[key] = valid
			mu.Unlock()
			RespondError(
				c,
				http.StatusTooManyRequests,
				"AI rate limit exceeded",
				fmt.Sprintf("Maximum %d AI requests per %s allowed. Please wait a moment and try again.", maxRequests, window),
			)
			c.Abort()
			return
		}

		valid = append(valid, now)
		buckets[key] = valid
		mu.Unlock()

		c.Next()
	}
}
