package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateSession(t *testing.T) {
	mr, err := miniredis.Run()
	require.NoError(t, err)
	defer mr.Close()

	redisClient := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	e := echo.New()

	t.Run("Successfully creates session and sets cookie", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		userID := pgtype.UUID{
			Bytes: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
			Valid: true,
		}

		err := CreateSession(c, redisClient, userID)
		assert.NoError(t, err)

		cookies := rec.Result().Cookies()
		var sessionCookie *http.Cookie
		for _, cookie := range cookies {
			if cookie.Name == "session_id" {
				sessionCookie = cookie
				break
			}
		}
		assert.NotNil(t, sessionCookie)
		assert.NotEmpty(t, sessionCookie.Value)
		assert.True(t, sessionCookie.HttpOnly)

		redisKey := "session:" + sessionCookie.Value
		val, _ := redisClient.Get(context.Background(), redisKey).Result()

		assert.Equal(t, "01020304-0506-0708-090a-0b0c0d0e0f10", val)

		ttl := redisClient.TTL(context.Background(), redisKey).Val()
		assert.Greater(t, ttl, 6*24*time.Hour)
	})

	t.Run("Fails when Redis is down", func(t *testing.T) {
		brokenRedis := redis.NewClient(&redis.Options{
			Addr: "localhost:9999",
		})

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		userID := pgtype.UUID{Valid: true}
		err := CreateSession(c, brokenRedis, userID)

		assert.Error(t, err)
	})
}
