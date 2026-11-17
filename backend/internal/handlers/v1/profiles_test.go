package v1_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

		var library models.LibraryPageResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &library))
		assert.Len(t, library.Games, 2)
		assert.Equal(t, int32(2), library.Total)
		assert.Equal(t, int32(2), library.Counts["played"])
		for _, item := range library.Games {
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

		var library models.LibraryPageResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &library))
		assert.Len(t, library.Games, 2)
	})

	t.Run("GetLibrary returns 404 for username that doesn't exist", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/profile/bad_username/library", nil)
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestProfileHandler_GetLibrary_FiltersAndPagination(t *testing.T) {
	env := setupProfileTestEnv(t)
	ctx := context.Background()
	_, userUUID, username := seedProfileTestData(t, env.DB)

	extraGames := []struct {
		id     int64
		title  string
		status database.LogStatus
	}{
		{103, "Another Adventure", database.LogStatusBacklog},
		{104, "100% Orange Juice", database.LogStatusBacklog},
		{105, "Zeta_Quest", database.LogStatusWishlist},
	}
	for _, game := range extraGames {
		require.NoError(t, env.DB.UpsertGame(ctx, database.UpsertGameParams{ID: game.id, Title: game.title}))
		_, err := env.DB.UpsertUserLog(ctx, database.UpsertUserLogParams{
			UserID: userUUID,
			GameID: game.id,
			Status: game.status,
		})
		require.NoError(t, err)
	}

	getLibrary := func(t *testing.T, query string) (int, models.LibraryPageResult) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/profile/"+username+"/library?"+query, nil)
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, req)
		var result models.LibraryPageResult
		if rec.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		}
		return rec.Code, result
	}

	titles := func(result models.LibraryPageResult) []string {
		out := make([]string, 0, len(result.Games))
		for _, game := range result.Games {
			out = append(out, game.Title)
		}
		return out
	}

	t.Run("Returns counts for every status", func(t *testing.T) {
		code, result := getLibrary(t, "")
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, int32(5), result.Total)
		assert.Equal(t, int32(5), result.Counts["all"])
		assert.Equal(t, int32(2), result.Counts["played"])
		assert.Equal(t, int32(2), result.Counts["backlog"])
		assert.Equal(t, int32(1), result.Counts["wishlist"])
		assert.Equal(t, int32(0), result.Counts["dropped"])
	})

	t.Run("Filters by status", func(t *testing.T) {
		code, result := getLibrary(t, "status=backlog&sort=title")
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, int32(2), result.Total)
		assert.Equal(t, []string{"100% Orange Juice", "Another Adventure"}, titles(result))
	})

	t.Run("Searches titles case-insensitively in the whole library", func(t *testing.T) {
		code, result := getLibrary(t, "q=test+GAME&limit=1")
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, int32(2), result.Total)
		assert.Len(t, result.Games, 1)
		assert.Equal(t, int32(2), result.Counts["all"])
		assert.Equal(t, int32(0), result.Counts["backlog"])
	})

	t.Run("Treats LIKE wildcards in the search literally", func(t *testing.T) {
		_, percent := getLibrary(t, "q=%25")
		assert.Equal(t, []string{"100% Orange Juice"}, titles(percent))

		_, underscore := getLibrary(t, "q=_")
		assert.Equal(t, []string{"Zeta_Quest"}, titles(underscore))
	})

	t.Run("Sorts by playtime", func(t *testing.T) {
		code, result := getLibrary(t, "status=played&sort=playtime")
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, []string{"Test Game 2", "Test Game 1"}, titles(result))
	})

	t.Run("Paginates without duplicates", func(t *testing.T) {
		seen := map[string]bool{}
		for page := 1; page <= 3; page++ {
			code, result := getLibrary(t, fmt.Sprintf("sort=title&limit=2&page=%d", page))
			require.Equal(t, http.StatusOK, code)
			for _, title := range titles(result) {
				assert.False(t, seen[title], "duplicate %s", title)
				seen[title] = true
			}
		}
		assert.Len(t, seen, 5)

		code, result := getLibrary(t, "limit=2&page=4")
		require.Equal(t, http.StatusOK, code)
		assert.Empty(t, result.Games)
		assert.Equal(t, int32(5), result.Total)
	})

	t.Run("Rejects invalid parameters", func(t *testing.T) {
		for _, query := range []string{"status=unknown", "sort=random", "page=0", "limit=-1", "q=" + strings.Repeat("a", 101)} {
			code, _ := getLibrary(t, query)
			assert.Equal(t, http.StatusBadRequest, code, query)
		}
	})
}

func TestProfileHandler_GetMyAuthInfo(t *testing.T) {
	env := setupProfileTestEnv(t)
	ctx := context.Background()
	_, _ = env.Pool.Exec(ctx, "TRUNCATE TABLE accounts CASCADE;")
	userIDString, userUUID, _ := seedProfileTestData(t, env.DB)

	getAuthInfo := func(t *testing.T, userID string) models.AuthInfoResponse {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me/accounts", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userID)
		require.NoError(t, env.Handler.GetMyAuthInfo(c))
		require.Equal(t, http.StatusOK, rec.Code)

		var info models.AuthInfoResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &info))
		return info
	}

	t.Run("Returns email, password flag and no providers", func(t *testing.T) {
		info := getAuthInfo(t, userIDString)
		assert.Equal(t, "tester@example.com", info.Email)
		assert.True(t, info.HasPassword)
		assert.Empty(t, info.LinkedProviders)
	})

	t.Run("Lists linked providers in the order they were linked", func(t *testing.T) {
		for i, provider := range []database.AuthProvider{database.AuthProviderSteam, database.AuthProviderGoogle} {
			_, err := env.DB.CreateAccount(ctx, database.CreateAccountParams{
				UserID:         userUUID,
				Provider:       provider,
				ProviderUserID: fmt.Sprintf("tester-%d", i),
			})
			require.NoError(t, err)
		}

		info := getAuthInfo(t, userIDString)
		assert.Equal(t, []string{"steam", "google"}, info.LinkedProviders)
	})

	t.Run("Reports a missing password for social-only accounts", func(t *testing.T) {
		user, err := env.DB.CreateUser(ctx, database.CreateUserParams{Username: "socialonly"})
		require.NoError(t, err)
		b := user.ID.Bytes
		socialID := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])

		info := getAuthInfo(t, socialID)
		assert.False(t, info.HasPassword)
		assert.Empty(t, info.Email)
	})
}
