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

	"github.com/alexedwards/argon2id"
	"github.com/alicebob/miniredis/v2"
	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/feen1e/game-library/backend/internal/tasks"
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
	RedisClient *redis.Client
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
	require.NoError(t, err)
	require.NoError(t, pool.Ping(ctx), "the test database must be running (TEST_DATABASE_URL)")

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
	e.DELETE("/api/v1/me/accounts/:provider", handler.UnlinkProvider)
	e.PATCH("/api/v1/me/username", handler.ChangeUsername)
	e.PATCH("/api/v1/me/email", handler.ChangeEmail)
	e.PATCH("/api/v1/me/password", handler.ChangePassword)
	e.DELETE("/api/v1/me", handler.DeleteAccount)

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
		RedisClient: redisClient,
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

		val, err := env.RedisClient.Get(context.Background(), "session:"+sessionCookie.Value).Result()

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
		for _, cookie := range rec.Result().Cookies() {
			assert.NotEqual(t, "session_id", cookie.Name, "a failed login must not create a session")
		}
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

		var cleared *http.Cookie
		for _, cookie := range rec.Result().Cookies() {
			if cookie.Name == "session_id" {
				cleared = cookie
			}
		}
		require.NotNil(t, cleared, "the session cookie should be cleared")
		assert.Empty(t, cleared.Value)
		assert.Negative(t, cleared.MaxAge, "the cookie should expire immediately")
	})

	t.Run("Logout executes safely when no cookie is provided", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Logout(c)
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

	t.Run("Refuses to replace existing credentials", func(t *testing.T) {
		userID := createLocalUser(t, env, "haspassword", "haspassword@example.com", testPassword)

		rec := sendJSON(env, http.MethodPost, "/api/v1/me/credentials", userID,
			`{"email":"another@example.com","password":"An0ther-strong-password-901"}`)
		assert.Equal(t, http.StatusConflict, rec.Code)

		// the original credentials still work
		user, err := env.DB.GetUserByIdentifier(ctx, "haspassword@example.com")
		require.NoError(t, err)
		match, err := argon2id.ComparePasswordAndHash(testPassword, user.PasswordHash.String)
		require.NoError(t, err)
		assert.True(t, match)
	})

	t.Run("Rejects an email used by another account", func(t *testing.T) {
		createLocalUser(t, env, "emailowner", "owned@example.com", testPassword)
		social, err := env.DB.CreateUser(ctx, database.CreateUserParams{Username: "socialuser2"})
		require.NoError(t, err)

		rec := sendJSON(env, http.MethodPost, "/api/v1/me/credentials", social.ID.String(),
			`{"email":"owned@example.com","password":"An0ther-strong-password-901"}`)
		assert.Equal(t, http.StatusConflict, rec.Code)

		credentials, err := env.DB.GetUserCredentials(ctx, social.ID)
		require.NoError(t, err)
		assert.False(t, credentials.PasswordHash.Valid, "no password may be set when the request fails")
	})
}

func TestAuthHandler_UnlinkProvider(t *testing.T) {
	env := setupAuthTestEnv(t)
	ctx := context.Background()

	createSocialUser := func(t *testing.T, username string, providers ...database.AuthProvider) string {
		t.Helper()
		user, err := env.DB.CreateUser(ctx, database.CreateUserParams{Username: username})
		require.NoError(t, err)
		for i, provider := range providers {
			_, err := env.DB.CreateAccount(ctx, database.CreateAccountParams{
				UserID:         user.ID,
				Provider:       provider,
				ProviderUserID: fmt.Sprintf("%s-%d", username, i),
			})
			require.NoError(t, err)
		}
		b := user.ID.Bytes
		return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	}

	unlink := func(userID, provider string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/me/accounts/"+provider, nil)
		req.Header.Set("X-Test-User-ID", userID)
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, req)
		return rec
	}

	linkedProviders := func(t *testing.T, userID string) []database.AuthProvider {
		t.Helper()
		var userUUID pgtype.UUID
		require.NoError(t, userUUID.Scan(userID))
		rows, err := env.DB.GetUserLinkedProviders(ctx, userUUID)
		require.NoError(t, err)
		providers := make([]database.AuthProvider, 0, len(rows))
		for _, row := range rows {
			providers = append(providers, row.Provider)
		}
		return providers
	}

	t.Run("Unlinks provider when another provider remains", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createSocialUser(t, "twoproviders", database.AuthProviderGoogle, database.AuthProviderSteam)

		rec := unlink(userID, "steam")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, []database.AuthProvider{database.AuthProviderGoogle}, linkedProviders(t, userID))
	})

	t.Run("Unlinks the only provider when the user has a password", func(t *testing.T) {
		cleanDB(t, env.Pool)
		user, err := env.DB.CreateUser(ctx, database.CreateUserParams{
			Username:     "withpassword",
			Email:        pgtype.Text{String: "withpassword@example.com", Valid: true},
			PasswordHash: pgtype.Text{String: "some-hash", Valid: true},
		})
		require.NoError(t, err)
		_, err = env.DB.CreateAccount(ctx, database.CreateAccountParams{
			UserID: user.ID, Provider: database.AuthProviderSteam, ProviderUserID: "withpassword-steam",
		})
		require.NoError(t, err)
		b := user.ID.Bytes
		userID := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])

		rec := unlink(userID, "steam")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, linkedProviders(t, userID))
	})

	t.Run("Refuses to unlink the only sign-in method", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createSocialUser(t, "onlygoogle", database.AuthProviderGoogle)

		rec := unlink(userID, "google")
		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, []database.AuthProvider{database.AuthProviderGoogle}, linkedProviders(t, userID))
	})

	t.Run("Returns 404 for a provider that is not linked", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createSocialUser(t, "notlinked", database.AuthProviderGoogle)

		rec := unlink(userID, "steam")
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("Rejects unsupported provider", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createSocialUser(t, "badprovider", database.AuthProviderGoogle)

		for _, provider := range []string{"local", "github"} {
			rec := unlink(userID, provider)
			assert.Equal(t, http.StatusBadRequest, rec.Code, provider)
		}
	})
}

// createLocalUser creates a user with a local password and returns its id as a string
func createLocalUser(t *testing.T, env *AuthTestEnv, username, email, password string) string {
	t.Helper()
	hash, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	require.NoError(t, err)

	user, err := env.DB.CreateUser(context.Background(), database.CreateUserParams{
		Username:     username,
		Email:        pgtype.Text{String: email, Valid: email != ""},
		PasswordHash: pgtype.Text{String: hash, Valid: true},
	})
	require.NoError(t, err)

	b := user.ID.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func sendJSON(env *AuthTestEnv, method, path, userID, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if userID != "" {
		req.Header.Set("X-Test-User-ID", userID)
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	env.Echo.ServeHTTP(rec, req)
	return rec
}

const testPassword = "Str0ng-secret-password-520"

func TestAuthHandler_ChangeUsername(t *testing.T) {
	env := setupAuthTestEnv(t)
	ctx := context.Background()

	t.Run("Changes the username", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "old_name", "old@example.com", testPassword)

		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/username", userID, `{"username":"new_name"}`)
		assert.Equal(t, http.StatusOK, rec.Code)

		_, err := env.DB.GetUserByUsername(ctx, "new_name")
		assert.NoError(t, err)
	})

	t.Run("Rejects a username taken by another user", func(t *testing.T) {
		cleanDB(t, env.Pool)
		createLocalUser(t, env, "taken", "taken@example.com", testPassword)
		userID := createLocalUser(t, env, "someone", "someone@example.com", testPassword)

		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/username", userID, `{"username":"taken"}`)
		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("Rejects an invalid username", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "valid_name", "valid@example.com", testPassword)

		for _, body := range []string{`{"username":"ab"}`, `{"username":"spaces are bad"}`, `{}`} {
			rec := sendJSON(env, http.MethodPatch, "/api/v1/me/username", userID, body)
			assert.Equal(t, http.StatusBadRequest, rec.Code, body)
		}
	})
}

func TestAuthHandler_ChangeEmail(t *testing.T) {
	env := setupAuthTestEnv(t)
	ctx := context.Background()

	t.Run("Changes the email with the correct password", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "emailuser", "before@example.com", testPassword)

		body := fmt.Sprintf(`{"email":"After@Example.com","current_password":%q}`, testPassword)
		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/email", userID, body)
		assert.Equal(t, http.StatusOK, rec.Code)

		user, err := env.DB.GetUserByIdentifier(ctx, "after@example.com")
		require.NoError(t, err)
		assert.Equal(t, "emailuser", user.Username)
	})

	t.Run("Rejects a wrong password", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "emailuser", "before@example.com", testPassword)

		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/email", userID,
			`{"email":"after@example.com","current_password":"wrong-password"}`)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("Rejects an email used by another account", func(t *testing.T) {
		cleanDB(t, env.Pool)
		createLocalUser(t, env, "first", "used@example.com", testPassword)
		userID := createLocalUser(t, env, "second", "second@example.com", testPassword)

		body := fmt.Sprintf(`{"email":"used@example.com","current_password":%q}`, testPassword)
		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/email", userID, body)
		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("Requires local credentials", func(t *testing.T) {
		cleanDB(t, env.Pool)
		user, err := env.DB.CreateUser(ctx, database.CreateUserParams{Username: "socialonly"})
		require.NoError(t, err)
		b := user.ID.Bytes
		userID := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])

		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/email", userID,
			`{"email":"new@example.com","current_password":"anything"}`)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestAuthHandler_ChangePassword(t *testing.T) {
	env := setupAuthTestEnv(t)
	ctx := context.Background()
	newPassword := "An0ther-strong-password-901"

	t.Run("Changes the password and logs out other sessions", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "pwuser", "pw@example.com", testPassword)

		for _, session := range []string{"current-session", "other-session"} {
			require.NoError(t, env.RedisServer.Set("session:"+session, userID))
			_, err := env.RedisServer.SAdd("user_sessions:"+userID, session)
			require.NoError(t, err)
		}

		body := fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, testPassword, newPassword)
		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/password", userID, body,
			&http.Cookie{Name: "session_id", Value: "current-session"})
		assert.Equal(t, http.StatusOK, rec.Code)

		user, err := env.DB.GetUserByIdentifier(ctx, "pwuser")
		require.NoError(t, err)
		match, err := argon2id.ComparePasswordAndHash(newPassword, user.PasswordHash.String)
		require.NoError(t, err)
		assert.True(t, match)

		assert.True(t, env.RedisServer.Exists("session:current-session"), "current session must stay valid")
		assert.False(t, env.RedisServer.Exists("session:other-session"), "other sessions must be removed")
	})

	t.Run("Rejects a wrong current password", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "pwuser", "pw@example.com", testPassword)

		body := fmt.Sprintf(`{"current_password":"wrong-password","new_password":%q}`, newPassword)
		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/password", userID, body)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("Rejects a too short new password", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "pwuser", "pw@example.com", testPassword)

		body := fmt.Sprintf(`{"current_password":%q,"new_password":"short"}`, testPassword)
		rec := sendJSON(env, http.MethodPatch, "/api/v1/me/password", userID, body)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestAuthHandler_DeleteAccount(t *testing.T) {
	env := setupAuthTestEnv(t)
	ctx := context.Background()

	t.Run("Deletes the account, all its data and sessions", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "leaving", "leaving@example.com", testPassword)
		friendID := createLocalUser(t, env, "friend", "friend@example.com", testPassword)
		require.NoError(t, env.RedisServer.Set("session:device-1", userID))
		_, err := env.RedisServer.SAdd("user_sessions:"+userID, "device-1")
		require.NoError(t, err)
		require.NoError(t, tasks.SetImportStatus(ctx, env.RedisClient, tasks.SourceLibrary, userID,
			tasks.ImportStatus{State: tasks.StateCompleted}))

		require.NoError(t, env.DB.UpsertGame(ctx, database.UpsertGameParams{ID: 4242, Title: "Deleted account game"}))
		// every statement uses both parameters: $1 is the deleted user, $2 the other user
		for _, statement := range []string{
			`INSERT INTO user_logs (user_id, game_id, status, rating, review)
			 VALUES ($1::uuid, 4242, 'completed', 8, 'Bye'), ($2::uuid, 4242, 'played', 6, 'Hi')`,
			`INSERT INTO review_kudos (user_id, review_user_id, review_game_id)
			 VALUES ($1::uuid, $2::uuid, 4242), ($2::uuid, $1::uuid, 4242)`,
			`INSERT INTO followers (follower_id, following_id) VALUES ($1::uuid, $2::uuid), ($2::uuid, $1::uuid)`,
		} {
			_, err := env.Pool.Exec(ctx, statement, userID, friendID)
			require.NoError(t, err, statement)
		}
		for _, statement := range []string{
			`INSERT INTO lists (user_id, title) VALUES ($1::uuid, 'My list')`,
			`INSERT INTO user_favorites (user_id, game_id, position) VALUES ($1::uuid, 4242, 1)`,
			`INSERT INTO accounts (user_id, provider, provider_user_id) VALUES ($1::uuid, 'steam', 'leaving-steam')`,
		} {
			_, err := env.Pool.Exec(ctx, statement, userID)
			require.NoError(t, err, statement)
		}

		body := fmt.Sprintf(`{"confirm_username":"LEAVING","password":%q}`, testPassword)
		rec := sendJSON(env, http.MethodDelete, "/api/v1/me", userID, body)
		assert.Equal(t, http.StatusOK, rec.Code)

		_, err = env.DB.GetUserByUsername(ctx, "leaving")
		assert.Error(t, err)
		assert.False(t, env.RedisServer.Exists("session:device-1"))
		assert.False(t, env.RedisServer.Exists("user_sessions:"+userID))
		status, err := tasks.GetImportStatus(ctx, env.RedisClient, tasks.SourceLibrary, userID)
		require.NoError(t, err)
		assert.Nil(t, status, "the import status must be removed")

		var remaining int
		require.NoError(t, env.Pool.QueryRow(ctx, `
			SELECT (SELECT COUNT(*) FROM user_logs WHERE user_id = $1::uuid)
			     + (SELECT COUNT(*) FROM review_kudos WHERE user_id = $1::uuid OR review_user_id = $1::uuid)
			     + (SELECT COUNT(*) FROM lists WHERE user_id = $1::uuid)
			     + (SELECT COUNT(*) FROM user_favorites WHERE user_id = $1::uuid)
			     + (SELECT COUNT(*) FROM followers WHERE follower_id = $1::uuid OR following_id = $1::uuid)
			     + (SELECT COUNT(*) FROM accounts WHERE user_id = $1::uuid)`, userID).Scan(&remaining))
		assert.Zero(t, remaining, "no data of the deleted user may remain")

		// the other user keeps their own data
		var friendLogs int
		require.NoError(t, env.Pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM user_logs WHERE user_id = $1::uuid`, friendID).Scan(&friendLogs))
		assert.Equal(t, 1, friendLogs)
	})

	t.Run("Requires the matching username", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "staying", "staying@example.com", testPassword)

		body := fmt.Sprintf(`{"confirm_username":"someone_else","password":%q}`, testPassword)
		rec := sendJSON(env, http.MethodDelete, "/api/v1/me", userID, body)
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		_, err := env.DB.GetUserByUsername(ctx, "staying")
		assert.NoError(t, err)
	})

	t.Run("Requires the password for accounts with local credentials", func(t *testing.T) {
		cleanDB(t, env.Pool)
		userID := createLocalUser(t, env, "staying", "staying@example.com", testPassword)

		rec := sendJSON(env, http.MethodDelete, "/api/v1/me", userID, `{"confirm_username":"staying","password":"wrong"}`)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}
