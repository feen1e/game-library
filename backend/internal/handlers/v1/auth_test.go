package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/feen1e/game-library/backend/internal/validators"
	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type AuthTestEnv struct {
	Echo        *echo.Echo
	Handler     *v1.AuthHandler
	Pool        *pgxpool.Pool
	DB          *database.Queries
	RedisServer *miniredis.Miniredis
	RedicClient *redis.Client
}

type RequestValidator struct {
	validator *validator.Validate
}

func (rv *RequestValidator) Validate(i any) error {
	return rv.validator.Struct(i)
}

func setupAuthTestEnv(t *testing.T) *AuthTestEnv {
	t.Helper()
	ctx := context.Background()

	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:password@localhost:5432/game_library_test_db?sslmode=disable"
	}

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Skipf("Skipping DB tests - cannot connect to Postgres: %v", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("Skipping DB tests - Postgres unreachable: %v", err)
	}

	dbQueries := database.New(pool)

	mr, err := miniredis.Run()
	require.NoError(t, err)

	redisClient := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if testUserID := c.Request().Header.Get("X-Test-User-ID"); testUserID != "" {
				c.Set("user_id", testUserID)
			}
			return next(c)
		}
	})

	v := validator.New()
	err = v.RegisterValidation("username", validators.ValidateUsername)
	require.NoError(t, err)
	e.Validator = &RequestValidator{validator: v}

	handler := &v1.AuthHandler{
		DB:          dbQueries,
		Pool:        pool,
		RedisClient: redisClient,
	}

	e.POST("/api/v1/me/credentials", handler.SetCredentials)

	cleanDB(t, pool)

	t.Cleanup(func() {
		cleanDB(t, pool)
		pool.Close()
		_ = redisClient.Close()
		mr.Close()
	})

	return &AuthTestEnv{
		Echo:        e,
		Handler:     handler,
		Pool:        pool,
		DB:          dbQueries,
		RedisServer: mr,
		RedicClient: redisClient,
	}
}

func cleanDB(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	_, err := pool.Exec(ctx, "TRUNCATE TABLE users, accounts CASCADE;")
	if err != nil {
		t.Logf("Warning: failed to truncate tables: %v", err)
	}
}

func TestAuthHandler_Register(t *testing.T) {
	env := setupAuthTestEnv(t)

	t.Run("Successfully registers user and sets session", func(t *testing.T) {
		cleanDB(t, env.Pool)

		body := v1.RegisterRequest{
			Username: "pro_gamer",
			Email:    "test@example.com",
			Password: "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Register(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)

		cookies := rec.Result().Cookies()
		var sessionCookie *http.Cookie
		for _, cookie := range cookies {
			if cookie.Name == "session_id" {
				sessionCookie = cookie
				break
			}
		}
		require.NotNil(t, sessionCookie, "Session cookie should be set")
		assert.NotEmpty(t, sessionCookie.Value)

		val, err := env.RedicClient.Get(context.Background(), "session:"+sessionCookie.Value).Result()

		assert.NoError(t, err)
		assert.NotEmpty(t, val)
	})

	t.Run("Registration fails with duplicate username", func(t *testing.T) {
		body := v1.RegisterRequest{
			Username: "duplicate_user",
			Email:    "unique1@example.com",
			Password: "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(body)

		req1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req1.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec1 := httptest.NewRecorder()
		c1 := env.Echo.NewContext(req1, rec1)
		err := env.Handler.Register(c1)
		require.NoError(t, err)
		require.Equal(t, http.StatusCreated, rec1.Code)

		body.Email = "unique2@example.com"
		jsonBody, _ = json.Marshal(body)

		req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req2.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec2 := httptest.NewRecorder()
		c2 := env.Echo.NewContext(req2, rec2)
		err = env.Handler.Register(c2)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusConflict, rec2.Code)
	})

	t.Run("Registration fails with duplicate email", func(t *testing.T) {
		body := v1.RegisterRequest{
			Username: "unique_user_1",
			Email:    "duplicate@example.com",
			Password: "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(body)

		req1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req1.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec1 := httptest.NewRecorder()
		c1 := env.Echo.NewContext(req1, rec1)
		err := env.Handler.Register(c1)
		require.NoError(t, err)
		require.Equal(t, http.StatusCreated, rec1.Code)

		body.Username = "unique_user_2"
		jsonBody, _ = json.Marshal(body)

		req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req2.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec2 := httptest.NewRecorder()
		c2 := env.Echo.NewContext(req2, rec2)
		err = env.Handler.Register(c2)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusConflict, rec2.Code)
	})

	t.Run("Registration fails with malformed json", func(t *testing.T) {
		jsonBody := []byte(`{"username":"test", "email":"test@example.com", "password":"pass`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Register(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Registration fails with validation error (password too short)", func(t *testing.T) {
		body := v1.RegisterRequest{
			Username: "pro_gamer",
			Email:    "test@example.com",
			Password: "short:(",
		}
		jsonBody, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Register(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Registration fails with validation error (email format)", func(t *testing.T) {
		body := v1.RegisterRequest{
			Username: "pro_gamer",
			Email:    "test-example.com",
			Password: "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Register(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Registration fails with validation error (username format)", func(t *testing.T) {
		body := v1.RegisterRequest{
			Username: "(:pro_gamer:)",
			Email:    "test@example.com",
			Password: "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(body)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Register(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestAuthHandler_LoginAndLogout(t *testing.T) {
	env := setupAuthTestEnv(t)

	registerBody := v1.RegisterRequest{
		Username: "login_tester",
		Email:    "login_tester@example.com",
		Password: "Str0ng-secret-password-520",
	}
	registerJson, _ := json.Marshal(registerBody)
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(registerJson))
	regReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	regRec := httptest.NewRecorder()
	regC := env.Echo.NewContext(regReq, regRec)
	err := env.Handler.Register(regC)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, regRec.Code)

	t.Run("Login with username", func(t *testing.T) {
		loginBody := v1.LoginRequest{
			Identifier: "login_tester",
			Password:   "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(loginBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Login(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("Login with email", func(t *testing.T) {
		loginBody := v1.LoginRequest{
			Identifier: "login_tester@example.com",
			Password:   "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(loginBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Login(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("Login fails with invalid password", func(t *testing.T) {
		loginBody := v1.LoginRequest{
			Identifier: "login_tester",
			Password:   "invalid-password:(",
		}
		jsonBody, _ := json.Marshal(loginBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Login(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("Login fails with malformed json", func(t *testing.T) {
		jsonBody := []byte(`{"identifier":"test", "password":"pass`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Login(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Login fails with validation error", func(t *testing.T) {
		loginBody := v1.LoginRequest{
			Identifier: "",
			Password:   "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(loginBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Login(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Login fails with user that does not exist", func(t *testing.T) {
		loginBody := v1.LoginRequest{
			Identifier: "fake_login_tester",
			Password:   "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(loginBody)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Login(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("Login fails with OAuth user that does not have a password", func(t *testing.T) {
		_, err := env.DB.CreateUser(context.Background(), database.CreateUserParams{
			Username: "oauth_only_user",
			Email: pgtype.Text{
				String: "oauth@example.com",
				Valid:  true},
			PasswordHash: pgtype.Text{
				String: "",
				Valid:  false,
			},
		})
		require.NoError(t, err)

		loginBody := v1.LoginRequest{
			Identifier: "oauth_only_user",
			Password:   "Str0ng-secret-password-520",
		}
		jsonBody, _ := json.Marshal(loginBody)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err = env.Handler.Login(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("Logout deletes Redis session and expires cookie", func(t *testing.T) {
		sessionID := "test-logout-session"
		err := env.RedisServer.Set("session:"+sessionID, "user-uuid")
		require.NoError(t, err)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		req.AddCookie(&http.Cookie{
			Name:  "session_id",
			Value: sessionID,
		})
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err = env.Handler.Logout(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		exists := env.RedisServer.Exists("session:" + sessionID)
		assert.False(t, exists, "Redis session should be deleted")
	})

	t.Run("Logout executes safely when no cookie is provided", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err = env.Handler.Logout(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}

func TestAuthHandler_SetCredentials(t *testing.T) {
	env := setupAuthTestEnv(t)
	// Create a user without a password to simulate a social-only login
	ctx := context.Background()
	user, err := env.DB.CreateUser(ctx, database.CreateUserParams{
		Username:     "socialuser",
		Email:        pgtype.Text{String: "social@example.com", Valid: true},
		PasswordHash: pgtype.Text{Valid: false},
	})
	require.NoError(t, err)

	b := user.ID.Bytes
	userUUID := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])

	t.Run("Successfully sets credentials for logged in user", func(t *testing.T) {
		reqBody := `{"email":"newemail@example.com", "password":"NewStrongPassword123!"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/me/credentials", strings.NewReader(reqBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("X-Test-User-ID", userUUID)
		rec := httptest.NewRecorder()

		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		updatedUser, err := env.DB.GetUserByIdentifier(ctx, "newemail@example.com")
		require.NoError(t, err)
		assert.True(t, updatedUser.PasswordHash.Valid)
	})
}
