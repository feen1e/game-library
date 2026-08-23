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

	t.Cleanup(func() {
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

	env.Echo.GET("/api/v1/games/:game_id", env.Handler.GetDetails)

	t.Run("Fetches details, formats time, and caches them in Redis", func(t *testing.T) {
		env.MockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			mockJSON := `[{
				"id":456,
				"name": "Portal",
				"summary": "Amazing puzzle game",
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

		req := httptest.NewRequest(http.MethodGet, "/api/v1/games/456", nil)
		rec := httptest.NewRecorder()

		env.Echo.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var result models.GameDetailsResult
		err := json.Unmarshal(rec.Body.Bytes(), &result)
		assert.NoError(t, err)

		assert.Equal(t, "Portal", result.Title)
		assert.Equal(t, "Amazing puzzle game", result.Summary)
		assert.Contains(t, result.Genres, "Puzzle")
		assert.Equal(t, "https://images.igdb.com/igdb/image/upload/t_1080p/sc_portal.jpg", result.Screenshots[0])

		cachedData, err := env.RedisClient.Get(context.Background(), "game:details:456").Result()
		assert.NoError(t, err)
		assert.Contains(t, cachedData, "Portal")
	})
}
