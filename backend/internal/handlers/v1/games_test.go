package v1_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/feen1e/game-library/backend/internal/igdb"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockTransport struct {
	roundTripFunc func(req *http.Request) (*http.Response, error)
}

func (m *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return m.roundTripFunc(req)
}

type GameTestEnv struct {
	Echo          *echo.Echo
	Handler       *v1.GameHandler
	RedisServer   *miniredis.Miniredis
	RedisClient   *redis.Client
	MockTransport *mockTransport
}

func setupGameTestEnv(t *testing.T) *GameTestEnv {
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	ctx := context.Background()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:password@localhost:5432/game_library_test_db?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)

	_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games CASCADE;")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games CASCADE;")
		_ = redisClient.Close()
		pool.Close()
	})

	igdbClient := igdb.NewClient(redisClient, "test-id", "test-secret")
	mockTransport := &mockTransport{}
	igdbClient.SetHttpClientTransport(mockTransport)

	err = redisClient.Set(ctx, "igdb:access_token", "fake-token", time.Hour).Err()
	require.NoError(t, err)

	e := echo.New()
	handler := &v1.GameHandler{
		DB:          database.New(pool),
		RedisClient: redisClient,
		IGDB:        igdbClient,
	}

	return &GameTestEnv{
		Echo:          e,
		Handler:       handler,
		RedisServer:   mr,
		RedisClient:   redisClient,
		MockTransport: mockTransport,
	}
}

func waitForGame(t *testing.T, db *database.Queries, gameID int64) {
	t.Helper()
	require.Eventually(t, func() bool {
		exists, err := db.GameExists(context.Background(), gameID)
		return err == nil && exists
	}, 5*time.Second, 20*time.Millisecond, "game %d was not saved in the background", gameID)
}

func TestGameHandler_Search(t *testing.T) {
	env := setupGameTestEnv(t)

	t.Run("Returns formatted game search results", func(t *testing.T) {
		env.MockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			mockJSON := `[{
				"id":123,
				"name": "Halo",
				"cover": {"image_id": "co123"},
				"first_release_date": 1005868800
			}]`
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(mockJSON)),
			}, nil
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/games/search?q=Halo", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Search(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var results []models.GameSearchResult
		err = json.Unmarshal(rec.Body.Bytes(), &results)
		assert.NoError(t, err)

		require.Len(t, results, 1)
		assert.Equal(t, int64(123), results[0].ID)
		assert.Equal(t, "Halo", results[0].Title)
		assert.Equal(t, "https://images.igdb.com/igdb/image/upload/t_cover_big/co123.jpg", results[0].CoverURL)
		assert.Equal(t, 2001, results[0].Year)

		waitForGame(t, env.Handler.DB, 123)
	})

	t.Run("Returns bad request on empty query", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/games/search?q=%20", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)

		err := env.Handler.Search(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestGameHandler_GetDetails(t *testing.T) {
	env := setupGameTestEnv(t)
	ctx := context.Background()

	env.Echo.GET("/api/v1/games/:game_id", env.Handler.GetDetails)

	igdbCalls := 0
	env.MockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
		igdbCalls++
		mockJSON := `[{
			"id":456,
			"name": "Portal",
			"summary": "Amazing puzzle game",
			"first_release_date": 1192060800,
			"cover": {"image_id": "co_portal"},
			"genres": [{"id": 1, "name": "Puzzle"}],
			"platforms": [{"id": 2, "name": "PC"}],
			"screenshots": [{"id": 3, "image_id": "sc_portal"}]
		}]`
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(mockJSON)),
		}, nil
	}

	getDetails := func(t *testing.T) models.GameDetailsResult {
		t.Helper()
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/games/456", nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var result models.GameDetailsResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
		return result
	}

	t.Run("Fetches details, formats the release date and caches them in Redis", func(t *testing.T) {
		result := getDetails(t)

		assert.Equal(t, "Portal", result.Title)
		assert.Equal(t, "Amazing puzzle game", result.Summary)
		require.NotNil(t, result.ReleaseDate)
		assert.Equal(t, "2007-10-11", *result.ReleaseDate)
		assert.Contains(t, result.Genres, "Puzzle")
		require.Len(t, result.Screenshots, 1)
		assert.Equal(t, "https://images.igdb.com/igdb/image/upload/t_1080p/sc_portal.jpg", result.Screenshots[0])
		assert.Nil(t, result.Rating, "a game without ratings has no average")

		cachedData, err := env.RedisClient.Get(ctx, "game:details:456").Result()
		assert.NoError(t, err)
		assert.Contains(t, cachedData, "Portal")
		assert.Equal(t, 1, igdbCalls)
	})

	t.Run("Serves cached details with the current average rating", func(t *testing.T) {
		// a rating added after the details were cached
		require.NoError(t, env.Handler.DB.UpsertGame(ctx, database.UpsertGameParams{ID: 456, Title: "Portal"}))
		user, err := env.Handler.DB.CreateUser(ctx, database.CreateUserParams{Username: "rater"})
		require.NoError(t, err)
		_, err = env.Handler.DB.UpsertUserLog(ctx, database.UpsertUserLogParams{
			UserID: user.ID,
			GameID: 456,
			Status: database.LogStatusCompleted,
			Rating: pgtype.Int2{Int16: 9, Valid: true},
		})
		require.NoError(t, err)

		result := getDetails(t)
		assert.Equal(t, "Portal", result.Title)
		require.NotNil(t, result.Rating)
		assert.InDelta(t, 9.0, *result.Rating, 0.001)
		assert.Equal(t, 1, igdbCalls, "the second request must be served from the cache")
	})
}
