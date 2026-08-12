package auth

import (
	"context"

	"github.com/labstack/echo/v5"
	"github.com/markbates/goth/gothic"
)

// InjectProvider modifies the request URL so Goth can extract the provider name.
func InjectProvider(c *echo.Context) {
	provider := c.Param("provider")
	ctx := context.WithValue(c.Request().Context(), gothic.ProviderParamKey, provider)
	c.SetRequest(c.Request().WithContext(ctx))
}
