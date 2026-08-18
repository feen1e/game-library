package v1

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"

	"github.com/feen1e/game-library/backend/internal/auth"
	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/markbates/goth/gothic"
	"github.com/redis/go-redis/v9"
)

type AuthHandler struct {
	DB          *database.Queries
	Pool        *pgxpool.Pool
	RedisClient *redis.Client
}

// GET /api/v1/auth/:provider
func (h *AuthHandler) Login(c *echo.Context) error {
	auth.InjectProvider(c)
	gothic.BeginAuthHandler(c.Response(), c.Request())
	return nil
}

// GET /api/v1/auth/:provider/callback
func (h *AuthHandler) Callback(c *echo.Context) error {
	auth.InjectProvider(c)

	gothUser, err := gothic.CompleteUserAuth(c.Response(), c.Request())
	if err != nil {
		c.Logger().Error("Failed to complete auth:", "error", err)
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Authentication failed"})
	}

	context := c.Request().Context()

	var userID pgtype.UUID

	existingUser, err := h.DB.GetUserByProviderAccount(context, database.GetUserByProviderAccountParams{
		Provider:       database.AuthProvider(gothUser.Provider),
		ProviderUserID: gothUser.UserID,
	})

	if err == nil {
		userID = existingUser.ID
	} else if errors.Is(err, pgx.ErrNoRows) {
		// If user is not found, creates a new user
		tx, err := h.Pool.Begin(context)
		if err != nil {
			c.Logger().Error("Failed to start transaction:", "error", err)
			return c.Redirect(http.StatusFound, "http://localhost:5173/login?error=server_error")
		}
		defer func() {
			err := tx.Rollback(context)
			// Ignore ErrTxClosed, which means the transaction was successfully committed
			if err != nil && !errors.Is(err, pgx.ErrTxClosed) {
				c.Logger().Error("Failed to rollback transaction:", "error", err)
			}
		}()

		qtx := h.DB.WithTx(tx)

		var safeEmail string
		parsed, err := mail.ParseAddress(gothUser.Email)
		if err == nil {
			safeEmail = strings.ToLower(parsed.Address)
		}

		newUser, err := qtx.CreateUser(context, database.CreateUserParams{
			Username: auth.GenerateUniqueUsername(gothUser.NickName, context, h.DB),
			Email: pgtype.Text{
				String: safeEmail,
				Valid:  safeEmail != "",
			},
			AvatarUrl: pgtype.Text{
				String: gothUser.AvatarURL,
				Valid:  gothUser.AvatarURL != "",
			},
		})
		if err != nil {
			c.Logger().Error("Failed to insert new user:", "error", err)
			return c.Redirect(http.StatusFound, "http://localhost:5173/login?error=account_creation_failed")
		}

		_, err = qtx.CreateAccount(context, database.CreateAccountParams{
			UserID:         newUser.ID,
			Provider:       database.AuthProvider(gothUser.Provider),
			ProviderUserID: gothUser.UserID,
		})
		if err != nil {
			c.Logger().Error("Failed to link auth provider:", "error", err)
			return c.Redirect(http.StatusFound, "http://localhost:5173/login?error=provider_link_failed")
		}

		err = tx.Commit(context)
		if err != nil {
			c.Logger().Error("Failed to commit transaction:", "error", err)
			return c.Redirect(http.StatusFound, "http://localhost:5173/login?error=server_error")
		}
	} else {
		// Another database error
		c.Logger().Error("Error checking existing user:", "error", err)
		return c.Redirect(http.StatusFound, "http://localhost:5173/login?error=server_error")
	}

	err = auth.CreateSession(c, h.RedisClient, userID)
	if err != nil {
		c.Logger().Error("Failed to set cookie", "error", err)
		return c.Redirect(http.StatusFound, "http://localhost:5173/login?error=session_failed")
	}

	return c.Redirect(http.StatusFound, "http://localhost:5173/")
}

// POST /api/v1/auth/register
// POST /api/v1/auth/login
// POST /api/v1/auth/logout
