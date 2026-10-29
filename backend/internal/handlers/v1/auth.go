package v1

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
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
	FrontendURL string
}

var argonParams = argon2id.Params{ // https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html#argon2id
	Memory:      19 * 1024,
	Iterations:  2,
	Parallelism: 1,
	SaltLength:  16,
	KeyLength:   32,
}

// GET /api/v1/auth/:provider
func (h *AuthHandler) SocialLogin(c *echo.Context) error {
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

	ctx := c.Request().Context()

	loggedInUserID, isAlreadyLoggedIn := h.getLoggedInUser(c)

	var finalUserID pgtype.UUID

	existingUser, err := h.DB.GetUserByProviderAccount(ctx, database.GetUserByProviderAccountParams{
		Provider:       database.AuthProvider(gothUser.Provider),
		ProviderUserID: gothUser.UserID,
	})

	if err == nil {
		// Account exists
		if isAlreadyLoggedIn {
			// Ensures social account belongs to logged in user
			if existingUser.ID != loggedInUserID {
				return c.Redirect(http.StatusFound, h.FrontendURL+"/settings?error=account_linked_elsewhere")
			}
			return c.Redirect(http.StatusFound, h.FrontendURL+"/settings?success=already_linked")
		}
		finalUserID = existingUser.ID
	} else if errors.Is(err, pgx.ErrNoRows) {
		// Account does not exist
		if isAlreadyLoggedIn {
			// Links new account with existing user
			_, err := h.DB.CreateAccount(ctx, database.CreateAccountParams{
				UserID:         loggedInUserID,
				Provider:       database.AuthProvider(gothUser.Provider),
				ProviderUserID: gothUser.UserID,
			})
			if err != nil {
				c.Logger().Error("failed to link provider account to existing user", "error", err)
				return c.Redirect(http.StatusFound, h.FrontendURL+"/settings?error=link_failed")
			}
			return c.Redirect(http.StatusFound, h.FrontendURL+"/settings?success=account_linked")
		}
		// Creates new user and account
		tx, err := h.Pool.Begin(ctx)
		if err != nil {
			c.Logger().Error("Failed to start transaction:", "error", err)
			return c.Redirect(http.StatusFound, h.FrontendURL+"/login?error=server_error")
		}
		defer func() {
			err := tx.Rollback(ctx)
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

		newUser, err := qtx.CreateUser(ctx, database.CreateUserParams{
			Username: auth.GenerateUniqueUsername(gothUser.NickName, ctx, h.DB),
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
			return c.Redirect(http.StatusFound, h.FrontendURL+"/login?error=account_creation_failed")
		}

		_, err = qtx.CreateAccount(ctx, database.CreateAccountParams{
			UserID:         newUser.ID,
			Provider:       database.AuthProvider(gothUser.Provider),
			ProviderUserID: gothUser.UserID,
		})
		if err != nil {
			c.Logger().Error("Failed to link auth provider:", "error", err)
			return c.Redirect(http.StatusFound, h.FrontendURL+"/login?error=provider_link_failed")
		}

		if err := tx.Commit(ctx); err != nil {
			c.Logger().Error("Failed to commit transaction:", "error", err)
			return c.Redirect(http.StatusFound, h.FrontendURL+"/login?error=server_error")
		}
		finalUserID = newUser.ID
	} else {
		// Another database error
		c.Logger().Error("Error checking existing user:", "error", err)
		return c.Redirect(http.StatusFound, h.FrontendURL+"/login?error=server_error")
	}

	if !isAlreadyLoggedIn {
		err = auth.CreateSession(c, h.RedisClient, finalUserID)
		if err != nil {
			c.Logger().Error("Failed to set cookie", "error", err)
			return c.Redirect(http.StatusFound, h.FrontendURL+"/login?error=session_failed")
		}
	}

	return c.Redirect(http.StatusFound, h.FrontendURL+"/")
}

// POST /api/v1/auth/register
func (h *AuthHandler) Register(c *echo.Context) error {
	var request RegisterRequest

	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}

	if err := c.Validate(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid request parameters"})
	}

	hash, err := argon2id.CreateHash(request.Password, &argonParams)
	if err != nil {
		c.Logger().Error("Failed to hash password", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	context := c.Request().Context()
	safeEmail := strings.ToLower(request.Email)

	newUser, err := h.DB.CreateUser(context, database.CreateUserParams{
		Username: request.Username,
		Email: pgtype.Text{
			String: safeEmail,
			Valid:  safeEmail != "",
		},
		PasswordHash: pgtype.Text{
			String: hash,
			Valid:  true,
		},
	})

	if err != nil {
		c.Logger().Error("Failed to insert user", "error", err)
		return c.JSON(http.StatusConflict, map[string]string{"error": "Username or email already in use"})
	}

	if err := auth.CreateSession(c, h.RedisClient, newUser.ID); err != nil {
		c.Logger().Error("Failed to create post-registration session", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Account created, but failed to log in"})
	}

	return c.JSON(http.StatusCreated, map[string]string{"message": "Registration successful"})
}

// POST /api/v1/auth/login
func (h *AuthHandler) Login(c *echo.Context) error {
	var request LoginRequest

	if err := c.Bind(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}

	if err := c.Validate(&request); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid request parameters"})
	}

	context := c.Request().Context()

	user, err := h.DB.GetUserByIdentifier(context, request.Identifier)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Invalid credentials"})
		}
		c.Logger().Error("Database error during login", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	if !user.PasswordHash.Valid {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Please log in with Google or Steam"})
	}

	match, err := argon2id.ComparePasswordAndHash(request.Password, user.PasswordHash.String)
	if err != nil {
		c.Logger().Error("Argon2id comparison error", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	if !match {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Invalid credentials"})
	}

	if err := auth.CreateSession(c, h.RedisClient, user.ID); err != nil {
		c.Logger().Error("Failed to create session on login", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to create session"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Login successful"})
}

// POST /api/v1/auth/logout
func (h *AuthHandler) Logout(c *echo.Context) error {
	cookie, err := c.Cookie("session_id")
	if err == nil && cookie.Value != "" {
		context := c.Request().Context()
		redisKey := "session:" + cookie.Value
		err := h.RedisClient.Del(context, redisKey).Err()
		if err != nil {
			c.Logger().Error("Failed to delete session from Redis", "error", err)
		}
	}

	c.SetCookie(&http.Cookie{
		Name:     "session_id",
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})

	return c.JSON(http.StatusOK, map[string]string{"message": "Logout successful"})
}

// POST /api/v1/me/credentials
func (h *AuthHandler) SetCredentials(c *echo.Context) error {
	var req SetCredentialsRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Fields don't meet requirements"})
	}

	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	hash, err := argon2id.CreateHash(req.Password, &argonParams)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	ctx := c.Request().Context()

	user, err := h.DB.GetUserCredentials(ctx, userUUID)
	if err != nil {
		c.Logger().Error("Failed to fetch user in SetCredentials", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	if user.PasswordHash.Valid && user.PasswordHash.String != "" {
		return c.JSON(http.StatusConflict, map[string]string{
			"error": "Credentials are already set. Use the change email or password endpoints instead.",
		})
	}

	err = h.DB.UpdateUserCredentials(ctx, database.UpdateUserCredentialsParams{
		UserID: userUUID,
		Email: pgtype.Text{
			String: strings.ToLower(req.Email),
			Valid:  true,
		},
		PasswordHash: pgtype.Text{
			String: hash,
			Valid:  true,
		},
	})

	if err != nil {
		return c.JSON(http.StatusConflict, map[string]string{"error": "Email is already in use"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Credentials set successfully"})
}

// PATCH /api/v1/me/username
func (h *AuthHandler) ChangeUsername(c *echo.Context) error {
	var req ChangeUsernameRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Username doesn't meet requirements"})
	}

	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	ctx := c.Request().Context()
	err := h.DB.UpdateUsername(ctx, database.UpdateUsernameParams{
		UserID:   userUUID,
		Username: strings.TrimSpace(req.Username),
	})
	if err != nil {
		return c.JSON(http.StatusConflict, map[string]string{"error": "Username is already in use"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Username updated successfully"})
}

// PATCH /api/v1/me/email
func (h *AuthHandler) ChangeEmail(c *echo.Context) error {
	var req ChangeEmailRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid email or missing password"})
	}

	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	ctx := c.Request().Context()
	user, err := h.DB.GetUserCredentials(ctx, userUUID)
	if err != nil {
		c.Logger().Error("Failed to fetch user in ChangeEmail", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	if !user.PasswordHash.Valid || user.PasswordHash.String == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": "Please set an initial email and password before changing your email",
		})
	}

	match, err := argon2id.ComparePasswordAndHash(req.CurrentPassword, user.PasswordHash.String)
	if err != nil {
		c.Logger().Error("Argon2id comparison error", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}
	if !match {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Incorrect current password"})
	}

	err = h.DB.UpdateUserEmail(ctx, database.UpdateUserEmailParams{
		UserID: userUUID,
		Email: pgtype.Text{
			String: strings.ToLower(strings.TrimSpace(req.Email)),
			Valid:  true,
		},
	})
	if err != nil {
		return c.JSON(http.StatusConflict, map[string]string{"error": "Email is already in use"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Email updated successfully"})
}

// PATCH /api/v1/me/password
func (h *AuthHandler) ChangePassword(c *echo.Context) error {
	var req ChangePasswordRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Password doesn't meet requirements"})
	}

	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	ctx := c.Request().Context()
	user, err := h.DB.GetUserCredentials(ctx, userUUID)
	if err != nil {
		c.Logger().Error("Failed to fetch user in ChangePassword", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	if !user.PasswordHash.Valid || user.PasswordHash.String == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{
			"error": "No password set for this account. Use set credentials instead.",
		})
	}

	match, err := argon2id.ComparePasswordAndHash(req.CurrentPassword, user.PasswordHash.String)
	if err != nil {
		c.Logger().Error("Argon2id comparison error", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}
	if !match {
		return c.JSON(http.StatusUnauthorized, map[string]string{"error": "Incorrect current password"})
	}

	newHash, err := argon2id.CreateHash(req.NewPassword, &argonParams)
	if err != nil {
		c.Logger().Error("Failed to hash new password", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	err = h.DB.UpdateUserPassword(ctx, database.UpdateUserPasswordParams{
		UserID: userUUID,
		PasswordHash: pgtype.Text{
			String: newHash,
			Valid:  true,
		},
	})
	if err != nil {
		c.Logger().Error("Failed to update user password", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to update password"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Password updated successfully"})
}

func (h *AuthHandler) getLoggedInUser(c *echo.Context) (pgtype.UUID, bool) {
	cookie, err := c.Cookie("session_id")
	if err != nil || cookie.Value == "" {
		return pgtype.UUID{}, false
	}

	ctx := c.Request().Context()
	userIDString, err := h.RedisClient.Get(ctx, "session:"+cookie.Value).Result()
	if err != nil {
		return pgtype.UUID{}, false
	}

	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err == nil {
		return userUUID, true
	}

	return pgtype.UUID{}, false
}
