package middleware

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
)

func RequireAuth(redisClient *redis.Client) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cookie, err := c.Cookie("session_id")
			if err != nil || cookie.Value == "" {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized - missing session"})
			}

			ctx := c.Request().Context()
			redisKey := "session:" + cookie.Value
			userIDString, err := redisClient.Get(ctx, redisKey).Result()

			if err != nil {
				if errors.Is(err, redis.Nil) {
					c.SetCookie(&http.Cookie{
						Name:     "session_id",
						Value:    "",
						Path:     "/",
						Expires:  time.Unix(0, 0),
						HttpOnly: true,
						Secure:   true,
						SameSite: http.SameSiteLaxMode,
					})
					return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Unauthorized - session expired"})
				}

				c.Logger().Error("Redis error in auth middleware", "error", err)
				return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
			}
			c.Set("user_id", userIDString)
			return next(c)
		}
	}
}

func OptionalAuth(redisClient *redis.Client) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			cookie, err := c.Cookie("session_id")
			if err != nil || cookie.Value == "" {
				return next(c) // guest
			}

			ctx := c.Request().Context()
			redisKey := "session:" + cookie.Value
			userIDString, err := redisClient.Get(ctx, redisKey).Result()

			if err != nil {
				if errors.Is(err, redis.Nil) {
					c.SetCookie(&http.Cookie{
						Name:     "session_id",
						Value:    "",
						Path:     "/",
						Expires:  time.Unix(0, 0),
						HttpOnly: true,
						Secure:   true,
						SameSite: http.SameSiteLaxMode,
					})
				} else {
					c.Logger().Error("Redis error in optional auth middleware", "error", err)
				}
				return next(c)
			}
			c.Set("user_id", userIDString)
			return next(c)
		}
	}
}
