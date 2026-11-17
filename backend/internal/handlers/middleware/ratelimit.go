package middleware

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
)

// RateLimitConfig describes one independent limit
type RateLimitConfig struct {
	// Name separates the counters of different limits in Redis
	Name string
	// Limit is the number of requests allowed from one client address in a single window
	Limit int64
	// Window is the length of the counting window; it must be at least one second
	Window time.Duration
	// Skipper optionally excludes requests from the limit
	Skipper func(c *echo.Context) bool
}

// RateLimit limits the number of requests per client address using fixed time windows.
// Each window has its own counter in Redis ("ratelimit:{name}:{ip}:{window}").
// When Redis is unavailable the request is let through
func RateLimit(redisClient *redis.Client, cfg RateLimitConfig) echo.MiddlewareFunc {
	windowSeconds := max(int64(cfg.Window/time.Second), 1)
	limitHeader := strconv.FormatInt(cfg.Limit, 10)

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Method == http.MethodOptions || (cfg.Skipper != nil && cfg.Skipper(c)) {
				return next(c)
			}

			now := time.Now()
			window := now.Unix() / windowSeconds
			key := fmt.Sprintf("ratelimit:%s:%s:%d", cfg.Name, c.RealIP(), window)

			ctx := c.Request().Context()
			pipe := redisClient.TxPipeline()
			incr := pipe.Incr(ctx, key)
			pipe.Expire(ctx, key, time.Duration(windowSeconds+1)*time.Second)
			if _, err := pipe.Exec(ctx); err != nil {
				c.Logger().Warn("Rate limiter unavailable, request allowed", "limit", cfg.Name, "error", err)
				return next(c)
			}

			count := incr.Val()
			resetSeconds := (window+1)*windowSeconds - now.Unix()

			header := c.Response().Header()
			header.Set("RateLimit-Limit", limitHeader)
			header.Set("RateLimit-Remaining", strconv.FormatInt(max(0, cfg.Limit-count), 10))
			header.Set("RateLimit-Reset", strconv.FormatInt(resetSeconds, 10))

			if count > cfg.Limit {
				header.Set("Retry-After", strconv.FormatInt(resetSeconds, 10))
				return c.JSON(http.StatusTooManyRequests, map[string]string{
					"error": "Too many requests. Please try again later.",
				})
			}

			return next(c)
		}
	}
}

// SkipNonAPI excludes requests outside of the /api/ prefix (e.g. the health check) from a limit.
func SkipNonAPI(c *echo.Context) bool {
	return !strings.HasPrefix(c.Request().URL.Path, "/api/")
}
