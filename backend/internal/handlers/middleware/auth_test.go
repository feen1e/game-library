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
