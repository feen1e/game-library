package v1_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ProfileTestEnv struct {
	Echo    *echo.Echo
	Handler *v1.ProfileHandler
	Pool    *pgxpool.Pool
	DB      *database.Queries
}

func setupProfileTestEnv(t *testing.T) *ProfileTestEnv {
	ctx := context.Background()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:password@localhost:5432/game_library_test_db?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	dbQueries := database.New(pool)
	e := echo.New()
	handler := &v1.ProfileHandler{
		DB: dbQueries,
	}

	e.GET("api/v1/profile/:username", handler.GetProfile)
	e.GET("api/v1/profile/:username/library", handler.GetLibrary)

	_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games, user_logs CASCADE;")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games, user_logs CASCADE;")
		pool.Close()
	})

	return &ProfileTestEnv{
		Echo:    e,
		Handler: handler,
		Pool:    pool,
		DB:      dbQueries,
	}
}

func seedProfileTestData(t *testing.T, db *database.Queries) (string, pgtype.UUID, string) {
	ctx := context.Background()

	username := "tester"
	user, err := db.CreateUser(ctx, database.CreateUserParams{
		Username:     username,
		Email:        pgtype.Text{String: "tester@example.com", Valid: true},
		PasswordHash: pgtype.Text{String: "hashed_pw", Valid: true},
		AvatarUrl:    pgtype.Text{String: "http://example.com/avatar.png", Valid: true},
	})
	require.NoError(t, err)

	b := user.ID.Bytes
	userIDString := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])

	require.NoError(t, db.UpsertGame(ctx, database.UpsertGameParams{
		ID:      101,
		Title:   "Test Game 1",
		CoverID: pgtype.Text{String: "co_test1", Valid: true},
	}))
	require.NoError(t, db.UpsertGame(ctx, database.UpsertGameParams{
		ID:      102,
		Title:   "Test Game 2",
		CoverID: pgtype.Text{String: "co_test2", Valid: true},
	}))

	var playtime1 pgtype.Numeric
	require.NoError(t, playtime1.Scan("12.6"))
	_, err = db.UpsertUserLog(ctx, database.UpsertUserLogParams{
		UserID:   user.ID,
		GameID:   101,
		Status:   database.LogStatusPlayed,
		Rating:   pgtype.Int2{Int16: 8, Valid: true},
		Playtime: playtime1,
	})
	require.NoError(t, err)

	var playtime2 pgtype.Numeric
	require.NoError(t, playtime2.Scan("23.7"))
	_, err = db.UpsertUserLog(ctx, database.UpsertUserLogParams{
		UserID:   user.ID,
		GameID:   102,
		Status:   database.LogStatusPlayed,
		Rating:   pgtype.Int2{Int16: 8, Valid: true},
		Playtime: playtime2,
	})
	require.NoError(t, err)

	return userIDString, user.ID, username
}

func TestProfileHandler_GetMyProfile(t *testing.T) {
	env := setupProfileTestEnv(t)
	userIDString, _, username := seedProfileTestData(t, env.DB)

	t.Run("GetMyProfile returns authenticated user's profile", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userIDString)

		err := env.Handler.GetMyProfile(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var stats models.UserStatsResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stats))
		assert.Equal(t, username, stats.Username)
		assert.Equal(t, int32(2), stats.PlayedGames)
		assert.Equal(t, int32(2), stats.TotalGames)
		assert.Equal(t, int32(0), stats.BacklogGames)
		assert.Equal(t, int32(0), stats.PlayingGames)
		assert.InDelta(t, 36.3, stats.TotalPlaytimeHours, 0.1)
	})
}

func TestProfileHandler_GetProfile(t *testing.T) {
	env := setupProfileTestEnv(t)
	_, _, username := seedProfileTestData(t, env.DB)

	t.Run("GetProfile returns public user profile by username", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/profile/"+username, nil)
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var stats models.UserStatsResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &stats))
		assert.Equal(t, username, stats.Username)
		assert.Equal(t, int32(2), stats.TotalGames)
	})

	t.Run("GetProfile returns 404 for username that doesn't exist", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/profile/bad_username", nil)
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestProfileHandler_GetMyLibrary(t *testing.T) {
	env := setupProfileTestEnv(t)
	userIDString, _, _ := seedProfileTestData(t, env.DB)

	t.Run("GetMyLibrary returns authenticated user's library", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me/library", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userIDString)
		err := env.Handler.GetMyLibrary(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var library []models.LibraryGameResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &library))
		assert.Len(t, library, 2)
		for _, item := range library {
			if item.GameID == 101 {
				assert.Equal(t, "Test Game 1", item.Title)
				assert.Equal(t, "https://images.igdb.com/igdb/image/upload/t_cover_big/co_test1.jpg", item.CoverURL)
				assert.Equal(t, "played", item.Status)
				require.NotNil(t, item.Rating)
				assert.Equal(t, int16(8), *item.Rating)
				assert.InDelta(t, 12.6, item.Playtime, 0.01)
			}
		}
	})
}

func TestProfileHandler_GetLibrary(t *testing.T) {
	env := setupProfileTestEnv(t)
	_, _, username := seedProfileTestData(t, env.DB)

	t.Run("GetLibrary returns public library by username", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/profile/"+username+"/library", nil)
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var library []models.LibraryGameResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &library))
		assert.Len(t, library, 2)
	})

	t.Run("GetLibrary returns 404 for username that doesn't exist", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/profile/bad_username/library", nil)
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
