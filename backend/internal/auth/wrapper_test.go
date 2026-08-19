package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/markbates/goth/gothic"
	"github.com/stretchr/testify/assert"
)

func TestInjectProvider(t *testing.T) {
	e := echo.New()

	var injectedProvider any

	e.GET("/test/:provider", func(c *echo.Context) error {
		InjectProvider(c)

		injectedProvider = c.Request().Context().Value(gothic.ProviderParamKey)
		return c.String(http.StatusOK, "OK")
	})

	req := httptest.NewRequest(http.MethodGet, "/test/steam", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.NotNil(t, injectedProvider)
	assert.Equal(t, "steam", injectedProvider.(string))
	assert.Equal(t, http.StatusOK, rec.Code)
}
