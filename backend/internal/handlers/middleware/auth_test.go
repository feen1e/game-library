package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

func TestRequireAuthMiddleware(t *testing.T) {
	mr, err := miniredis.Run()
	assert.NoError(t, err)
	defer mr.Close()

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
		userID := c.Get("user_id").(string)
		assert.Equal(t, userID, fakeUserID)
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
	})

	t.Run("Redis connection error", func(t *testing.T) {
		brokenRedis := redis.NewClient(&redis.Options{
			Addr: "localhost:9999",
		})

		brokenMw := RequireAuth(brokenRedis)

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
	mr, err := miniredis.Run()
	assert.NoError(t, err)
	defer mr.Close()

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

		var cleared *http.Cookie
		for _, cookie := range recorder.Result().Cookies() {
			if cookie.Name == "session_id" {
				cleared = cookie
			}
		}
		if assert.NotNil(t, cleared, "the stale session cookie should be cleared") {
			assert.Empty(t, cleared.Value)
		}
	})

	t.Run("Redis error passes the request as a guest", func(t *testing.T) {
		brokenRedis := redis.NewClient(&redis.Options{
			Addr: "localhost:9999",
		})
		recorder := run(t, OptionalAuth(brokenRedis), &http.Cookie{Name: "session_id", Value: fakeSessionID})
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Empty(t, seenUserID)
	})
}
