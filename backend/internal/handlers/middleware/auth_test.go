package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func unavailableRedis(t *testing.T) *redis.Client {
	t.Helper()
	mr := miniredis.RunT(t)
	addr := mr.Addr()
	mr.Close()
	client := redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func sessionCookieFrom(recorder *httptest.ResponseRecorder) *http.Cookie {
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "session_id" {
			return cookie
		}
	}
	return nil
}

func TestRequireAuthMiddleware(t *testing.T) {
	mr := miniredis.RunT(t)

	redisClient := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	fakeSessionID := "abc-123-xyz"
	fakeUserID := "11112222-3333-4444-5555-666677778888"
	_ = mr.Set("session:"+fakeSessionID, fakeUserID)

	e := echo.New()
	mw := RequireAuth(redisClient)

	// Dummy handler to check if middleware passed, returns 200 OK
	dummyHandler := func(c *echo.Context) error {
		// Verify if middleware correctly attached user ID
		userID, ok := c.Get("user_id").(string)
		assert.True(t, ok, "the middleware must set the user id")
		assert.Equal(t, fakeUserID, userID)
		return c.String(http.StatusOK, "Success")
	}

	t.Run("Valid session", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/private", nil)
		request.AddCookie(&http.Cookie{
			Name:  "session_id",
			Value: fakeSessionID,
		})

		recorder := httptest.NewRecorder()
		c := e.NewContext(request, recorder)

		err := mw(dummyHandler)(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, recorder.Code)
	})

	t.Run("Missing cookie", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/private", nil)
		recorder := httptest.NewRecorder()
		c := e.NewContext(request, recorder)

		err := mw(dummyHandler)(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, recorder.Code)
	})

	t.Run("Invalid/expired session in Redis", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/private", nil)
		request.AddCookie(&http.Cookie{
			Name:  "session_id",
			Value: "bad_session_id",
		})
		recorder := httptest.NewRecorder()
		c := e.NewContext(request, recorder)

		err := mw(dummyHandler)(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, recorder.Code)

		cleared := sessionCookieFrom(recorder)
		require.NotNil(t, cleared, "the stale session cookie should be cleared")
		assert.Empty(t, cleared.Value)
		assert.Negative(t, cleared.MaxAge)
	})

	t.Run("Redis connection error", func(t *testing.T) {
		brokenMw := RequireAuth(unavailableRedis(t))

		request := httptest.NewRequest(http.MethodGet, "/private", nil)
		request.AddCookie(&http.Cookie{
			Name:  "session_id",
			Value: fakeSessionID,
		})

		recorder := httptest.NewRecorder()
		c := e.NewContext(request, recorder)

		err := brokenMw(dummyHandler)(c)

		assert.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, recorder.Code)
	})
}

func TestOptionalAuthMiddleware(t *testing.T) {
	mr := miniredis.RunT(t)

	redisClient := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	fakeSessionID := "abc-123-xyz"
	fakeUserID := "11112222-3333-4444-5555-666677778888"
	_ = mr.Set("session:"+fakeSessionID, fakeUserID)

	e := echo.New()
	mw := OptionalAuth(redisClient)

	var seenUserID string
	handler := func(c *echo.Context) error {
		seenUserID, _ = c.Get("user_id").(string)
		return c.String(http.StatusOK, "Success")
	}

	run := func(t *testing.T, mw echo.MiddlewareFunc, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		seenUserID = "unset"
		request := httptest.NewRequest(http.MethodGet, "/optional", nil)
		if cookie != nil {
			request.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		c := e.NewContext(request, recorder)
		assert.NoError(t, mw(handler)(c))
		return recorder
	}

	t.Run("Valid session sets the user id", func(t *testing.T) {
		recorder := run(t, mw, &http.Cookie{Name: "session_id", Value: fakeSessionID})
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, fakeUserID, seenUserID)
	})

	t.Run("Missing cookie passes the request as a guest", func(t *testing.T) {
		recorder := run(t, mw, nil)
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Empty(t, seenUserID)
	})

	t.Run("Expired session passes as a guest and clears the cookie", func(t *testing.T) {
		recorder := run(t, mw, &http.Cookie{Name: "session_id", Value: "expired_session"})
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Empty(t, seenUserID)

		cleared := sessionCookieFrom(recorder)
		require.NotNil(t, cleared, "the stale session cookie should be cleared")
		assert.Empty(t, cleared.Value)
	})

	t.Run("Redis error passes the request as a guest", func(t *testing.T) {
		recorder := run(t, OptionalAuth(unavailableRedis(t)), &http.Cookie{Name: "session_id", Value: fakeSessionID})
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Empty(t, seenUserID)
	})
}
