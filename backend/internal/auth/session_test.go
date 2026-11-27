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

const testUserID = "01020304-0506-0708-090a-0b0c0d0e0f10"

func newTestRedis(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return mr, client
}

func TestCreateSession(t *testing.T) {
	mr, redisClient := newTestRedis(t)
	e := echo.New()

	t.Run("Successfully creates session and sets cookie", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		userID := pgtype.UUID{
			Bytes: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
			Valid: true,
		}

		require.NoError(t, CreateSession(c, redisClient, userID))

		var sessionCookie *http.Cookie
		for _, cookie := range rec.Result().Cookies() {
			if cookie.Name == SessionCookieName {
				sessionCookie = cookie
				break
			}
		}
		require.NotNil(t, sessionCookie)
		assert.NotEmpty(t, sessionCookie.Value)
		assert.True(t, sessionCookie.HttpOnly)
		assert.Equal(t, http.SameSiteLaxMode, sessionCookie.SameSite)

		redisKey := "session:" + sessionCookie.Value
		val, err := redisClient.Get(context.Background(), redisKey).Result()
		require.NoError(t, err)
		assert.Equal(t, testUserID, val)
		assert.Greater(t, mr.TTL(redisKey), 6*24*time.Hour)

		members, err := mr.Members("user_sessions:" + testUserID)
		require.NoError(t, err)
		assert.Contains(t, members, sessionCookie.Value)
		assert.Positive(t, mr.TTL("user_sessions:"+testUserID))
	})

	t.Run("Fails when Redis is down", func(t *testing.T) {
		stopped := miniredis.RunT(t)
		addr := stopped.Addr()
		stopped.Close()
		brokenRedis := redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1})
		t.Cleanup(func() { _ = brokenRedis.Close() })

		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder())
		assert.Error(t, CreateSession(c, brokenRedis, pgtype.UUID{Valid: true}))
	})
}

func TestDeleteSession(t *testing.T) {
	mr, redisClient := newTestRedis(t)
	ctx := context.Background()
	require.NoError(t, mr.Set("session:one", testUserID))
	require.NoError(t, mr.Set("session:two", testUserID))
	_, err := mr.SAdd("user_sessions:"+testUserID, "one", "two")
	require.NoError(t, err)

	require.NoError(t, DeleteSession(ctx, redisClient, "one"))

	assert.False(t, mr.Exists("session:one"))
	assert.True(t, mr.Exists("session:two"))
	members, err := mr.Members("user_sessions:" + testUserID)
	require.NoError(t, err)
	assert.Equal(t, []string{"two"}, members)

	assert.NoError(t, DeleteSession(ctx, redisClient, "one"))
}

func TestDeleteUserSessions(t *testing.T) {
	ctx := context.Background()

	setup := func(t *testing.T) (*miniredis.Miniredis, *redis.Client) {
		t.Helper()
		mr, client := newTestRedis(t)
		for _, session := range []string{"current", "phone", "laptop"} {
			require.NoError(t, mr.Set("session:"+session, testUserID))
		}
		_, err := mr.SAdd("user_sessions:"+testUserID, "current", "phone", "laptop")
		require.NoError(t, err)
		return mr, client
	}

	t.Run("Keeps the current session", func(t *testing.T) {
		mr, client := setup(t)
		require.NoError(t, DeleteUserSessions(ctx, client, testUserID, "current"))

		assert.True(t, mr.Exists("session:current"))
		assert.False(t, mr.Exists("session:phone"))
		assert.False(t, mr.Exists("session:laptop"))
		members, err := mr.Members("user_sessions:" + testUserID)
		require.NoError(t, err)
		assert.Equal(t, []string{"current"}, members)
	})

	t.Run("Removes every session when none is kept", func(t *testing.T) {
		mr, client := setup(t)
		require.NoError(t, DeleteUserSessions(ctx, client, testUserID, ""))

		for _, session := range []string{"current", "phone", "laptop"} {
			assert.False(t, mr.Exists("session:"+session), session)
		}
		assert.False(t, mr.Exists("user_sessions:"+testUserID))
	})
}
