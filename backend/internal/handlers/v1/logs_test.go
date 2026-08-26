package v1_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type LogTestEnv struct {
	Echo    *echo.Echo
	Handler *v1.LogHandler
	Pool    *pgxpool.Pool
	DB      *database.Queries
}

type LogRequestValidator struct {
	validator *validator.Validate
}

func (rv *LogRequestValidator) Validate(i interface{}) error {
	return rv.validator.Struct(i)
}

func setupLogTestEnv(t *testing.T) *LogTestEnv {
	ctx := context.Background()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:password@localhost:5432/game_library_test_db?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)

	dbQueries := database.New(pool)

	e := echo.New()
	e.Validator = &LogRequestValidator{validator: validator.New()}

	handler := &v1.LogHandler{
		DB: dbQueries,
	}

	_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games, user_logs CASCADE;")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games, user_logs CASCADE;")
		pool.Close()
	})

	return &LogTestEnv{
		Echo:    e,
		Handler: handler,
		Pool:    pool,
		DB:      dbQueries,
	}
}

func seedUser(t *testing.T, db *database.Queries) string {
	ctx := context.Background()
	user, err := db.CreateUser(ctx, database.CreateUserParams{
		Username:     "log-tester",
		Email:        "log-tester@example.com",
		PasswordHash: pgtype.Text{String: "hash", Valid: true},
	})
	require.NoError(t, err)
	b := user.ID.Bytes
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func seedGame(t *testing.T, db *database.Queries, gameID int64) {
	ctx := context.Background()
	err := db.UpsertGame(ctx, database.UpsertGameParams{
		ID:      gameID,
		Title:   "Test game",
		CoverID: pgtype.Text{String: "co_test", Valid: true},
	})
	require.NoError(t, err)
}

func TestLogHandler_UpsertLog(t *testing.T) {
	env := setupLogTestEnv(t)
	userIDString := seedUser(t, env.DB)
	seedGame(t, env.DB, 999)

	t.Run("Creates a new log", func(t *testing.T) {
		rating := int16(8)
		review := "Great game :D"
		playtime := "21.3"

		payload := v1.CreateLogRequest{
			GameID:          999,
			Status:          "playing",
			Rating:          &rating,
			Review:          &review,
			Playtime:        &playtime,
			ContainsSpoiler: false,
		}

		jsonBody, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/me/logs", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()

		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userIDString)

		err := env.Handler.UpsertLog(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"status":"playing"`)
	})

	t.Run("Fails with validation error on invalid status", func(t *testing.T) {
		payload := v1.CreateLogRequest{
			GameID: 999,
			Status: "invalid status",
		}
		jsonBody, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/me/logs", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()

		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userIDString)

		err := env.Handler.UpsertLog(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Fails if game does not exist in the database", func(t *testing.T) {
		payload := v1.CreateLogRequest{
			GameID:          99999,
			Status:          "playing",
			ContainsSpoiler: false,
		}
		jsonBody, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/me/logs", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()

		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userIDString)

		err := env.Handler.UpsertLog(c)
		fmt.Print(string(jsonBody))
		fmt.Print(rec.Body.String())
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestLogHandler_DeleteLog(t *testing.T) {
	env := setupLogTestEnv(t)
	userIDString := seedUser(t, env.DB)
	seedGame(t, env.DB, 111)

	env.Echo.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", userIDString)
			return next(c)
		}
	})

	env.Echo.DELETE("/api/v1/me/logs/:game_id", env.Handler.DeleteLog)

	t.Run("Deletes user log", func(t *testing.T) {
		reqBody := v1.CreateLogRequest{
			GameID: 111,
			Status: "played",
		}
		jsonBody, _ := json.Marshal(reqBody)
		upsertReq := httptest.NewRequest(http.MethodPost, "/api/v1/me/logs", bytes.NewReader(jsonBody))
		upsertReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		upsertRec := httptest.NewRecorder()
		upsertCtx := env.Echo.NewContext(upsertReq, upsertRec)
		upsertCtx.Set("user_id", userIDString)
		require.NoError(t, env.Handler.UpsertLog(upsertCtx))

		delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/me/logs/111", nil)
		delRec := httptest.NewRecorder()

		env.Echo.ServeHTTP(delRec, delReq)
		assert.Equal(t, http.StatusOK, delRec.Code)
	})

	t.Run("Returns bad request for invalid game id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/me/logs/abc", nil)
		rec := httptest.NewRecorder()

		env.Echo.ServeHTTP(rec, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Returns not found for a log that does not exist", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/me/logs/222", nil)
		rec := httptest.NewRecorder()

		env.Echo.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code)
	})
}
