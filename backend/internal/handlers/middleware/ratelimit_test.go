package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRateLimitMiddleware(t *testing.T) {
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()

	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	e := echo.New()

	okHandler := func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	}

	newLimiter := func(name string, limit int64) echo.MiddlewareFunc {
		return RateLimit(redisClient, RateLimitConfig{Name: name, Limit: limit, Window: time.Hour, Skipper: SkipNonAPI})
	}

	send := func(t *testing.T, mw echo.MiddlewareFunc, method, path, remoteAddr string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		require.NoError(t, mw(okHandler)(c))
		return rec
	}

	t.Run("Allows requests up to the limit and rejects the next one", func(t *testing.T) {
		mw := newLimiter("basic", 3)
		for i := 1; i <= 3; i++ {
			rec := send(t, mw, http.MethodGet, "/api/v1/games", "203.0.113.1:1234")
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Equal(t, "3", rec.Header().Get("RateLimit-Limit"))
			assert.Equal(t, strconv.Itoa(3-i), rec.Header().Get("RateLimit-Remaining"))
		}

		rec := send(t, mw, http.MethodGet, "/api/v1/games", "203.0.113.1:1234")
		assert.Equal(t, http.StatusTooManyRequests, rec.Code)
		assert.NotEmpty(t, rec.Header().Get("Retry-After"))
		assert.Equal(t, "0", rec.Header().Get("RateLimit-Remaining"))
	})

	t.Run("Counts every client address separately", func(t *testing.T) {
		mw := newLimiter("per-ip", 1)
		assert.Equal(t, http.StatusOK, send(t, mw, http.MethodGet, "/api/v1/games", "203.0.113.2:1234").Code)
		assert.Equal(t, http.StatusTooManyRequests, send(t, mw, http.MethodGet, "/api/v1/games", "203.0.113.2:5678").Code)
		assert.Equal(t, http.StatusOK, send(t, mw, http.MethodGet, "/api/v1/games", "203.0.113.3:1234").Code)
	})

	t.Run("Keeps separate counters for differently named limits", func(t *testing.T) {
		first := newLimiter("first", 1)
		second := newLimiter("second", 1)
		assert.Equal(t, http.StatusOK, send(t, first, http.MethodPost, "/api/v1/auth/login", "203.0.113.4:1").Code)
		assert.Equal(t, http.StatusOK, send(t, second, http.MethodPost, "/api/v1/auth/login", "203.0.113.4:1").Code)
		assert.Equal(t, http.StatusTooManyRequests, send(t, first, http.MethodPost, "/api/v1/auth/login", "203.0.113.4:1").Code)
	})

	t.Run("Skips preflight requests and paths outside the API", func(t *testing.T) {
		mw := newLimiter("skips", 1)
		for range 3 {
			assert.Equal(t, http.StatusOK, send(t, mw, http.MethodGet, "/health", "203.0.113.5:1").Code)
			assert.Equal(t, http.StatusOK, send(t, mw, http.MethodOptions, "/api/v1/games", "203.0.113.5:1").Code)
		}
	})

	t.Run("Sets an expiration on every counter", func(t *testing.T) {
		mw := newLimiter("ttl", 10)
		send(t, mw, http.MethodGet, "/api/v1/games", "203.0.113.6:1")
		for _, key := range mr.Keys() {
			assert.Positive(t, mr.TTL(key), key)
		}
	})

	t.Run("Lets requests through when Redis is unavailable", func(t *testing.T) {
		broken := redis.NewClient(&redis.Options{Addr: "localhost:9999"})
		mw := RateLimit(broken, RateLimitConfig{Name: "broken", Limit: 1, Window: time.Hour})
		for range 3 {
			assert.Equal(t, http.StatusOK, send(t, mw, http.MethodGet, "/api/v1/games", "203.0.113.7:1").Code)
		}
	})
}
