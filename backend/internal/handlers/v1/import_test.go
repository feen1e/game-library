package v1_test

import (
	"context"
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
	"github.com/feen1e/game-library/backend/internal/tasks"
	"github.com/feen1e/game-library/backend/internal/workers"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ImportTestEnv struct {
	Echo          *echo.Echo
	Handler       *v1.ImportHandler
	MockTransport *mockTransport
	DB            *database.Queries
	Pool          *pgxpool.Pool
	IGDBClient    *igdb.Client
	RedisClient   *redis.Client
}

const (
	testSteamUserID = "76561198000000000"
)

func setupImportTestEnv(t *testing.T) *ImportTestEnv {
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	asynqClient := asynq.NewClient(asynq.RedisClientOpt{Addr: mr.Addr()})

	ctx := context.Background()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:password@localhost:5432/game_library_test_db?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = asynqClient.Close()
		_ = redisClient.Close()
		_, _ = pool.Exec(ctx, "TRUNCATE TABLE accounts, users, games, user_logs CASCADE;")
		pool.Close()
	})

	igdbClient := igdb.NewClient(redisClient, "test-id", "test-secret")
	mockTransport := &mockTransport{}
	igdbClient.SetHttpClientTransport(mockTransport)

	err = redisClient.Set(ctx, "igdb:access_token", "fake-token", time.Hour).Err()
	require.NoError(t, err)

	dbQueries := database.New(pool)
	e := echo.New()
	handler := &v1.ImportHandler{
		DB:          database.New(pool),
		AsynqClient: asynqClient,
	}

	return &ImportTestEnv{
		Echo:          e,
		Handler:       handler,
		MockTransport: mockTransport,
		DB:            dbQueries,
		Pool:          pool,
		IGDBClient:    igdbClient,
		RedisClient:   redisClient,
	}
}

func seedSteamAccount(t *testing.T, db *database.Queries, userUUID pgtype.UUID) {
	_, err := db.CreateAccount(context.Background(), database.CreateAccountParams{
		UserID:         userUUID,
		Provider:       database.AuthProviderSteam,
		ProviderUserID: testSteamUserID,
	})
	require.NoError(t, err)
}

func TestImportHandler_ImportSteamGames(t *testing.T) {
	t.Run("Successfully queues task and returns 202 Accepted", func(t *testing.T) {
		env := setupImportTestEnv(t)
		userIDString := seedUser(t, env.Handler.DB)
		var userUUID pgtype.UUID
		_ = userUUID.Scan(userIDString)

		seedSteamAccount(t, env.Handler.DB, userUUID)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/me/import/steam", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userIDString)

		err := env.Handler.ImportSteamGames(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusAccepted, rec.Result().StatusCode)
		assert.Contains(t, rec.Body.String(), "Steam import started")
	})

	t.Run("Returns bad request if no Steam account is linked", func(t *testing.T) {
		env := setupImportTestEnv(t)
		userIDString := seedUser(t, env.Handler.DB)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/me/import/steam", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userIDString)

		err := env.Handler.ImportSteamGames(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Result().StatusCode)
		assert.Contains(t, rec.Body.String(), "No Steam account linked")
	})
}

func TestWorker_SteamImportProcess(t *testing.T) {
	t.Run("Successfully processes task, fetches from APIs and batch upserts", func(t *testing.T) {
		env := setupImportTestEnv(t)
		userIDString := seedUser(t, env.Handler.DB)
		var userUUID pgtype.UUID
		_ = userUUID.Scan(userIDString)

		defaultTransport := http.DefaultClient.Transport
		http.DefaultClient.Transport = env.MockTransport
		t.Cleanup(func() {
			http.DefaultClient.Transport = defaultTransport
		})

		ctx := context.Background()

		err := env.Handler.DB.UpsertGame(ctx, database.UpsertGameParams{
			ID:         1000,
			Title:      "Existing game",
			SteamAppID: pgtype.Int8{Int64: 10, Valid: true},
		})
		require.NoError(t, err)

		env.MockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
			urlString := req.URL.String()
			if strings.Contains(urlString, "api.steampowered.com") {
				steamJSON := `{
					"response": {
						"games": [
							{"appid": 10, "playtime_forever": 60},
							{"appid": 20, "playtime_forever": 5}
						]
					}
				}`
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(steamJSON)),
				}, nil
			}

			if strings.Contains(urlString, "api.igdb.com") {
				bodyBytes, _ := io.ReadAll(req.Body)
				assert.Contains(t, string(bodyBytes), `20`)
				assert.NotContains(t, string(bodyBytes), `10`)
				igdbJSON := `[{
					"id": 2000,
					"name": "Missing Game",
					"cover": {"image_id": "co_missing"},
					"external_games": [{"external_game_source": 1, "uid": "20"}]
				}]`
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(igdbJSON)),
				}, nil
			}
			return nil, nil
		}

		processor := workers.SteamImportProcessor{
			DB:   env.DB,
			Pool: env.Pool,
			IGDB: env.IGDBClient,
		}

		task, err := tasks.NewSteamImportTask(userIDString, testSteamUserID)
		require.NoError(t, err)

		err = processor.ProcessTask(ctx, task)
		require.NoError(t, err)

		logs, err := env.DB.GetUserLogs(ctx, userUUID)
		require.NoError(t, err)
		assert.Len(t, logs, 2)

		for _, log := range logs {
			switch log.GameID {
			case 1000:
				assert.Equal(t, database.LogStatusPlayed, log.Status)
			case 2000:
				assert.Equal(t, database.LogStatusBacklog, log.Status)
			}
		}
	})
}

func runWorkerWithSteamResponse(t *testing.T, env *ImportTestEnv, steamJSON string, task *asynq.Task) {
	t.Helper()

	defaultTransport := http.DefaultClient.Transport
	http.DefaultClient.Transport = env.MockTransport
	t.Cleanup(func() {
		http.DefaultClient.Transport = defaultTransport
	})

	env.MockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
		urlString := req.URL.String()
		if strings.Contains(urlString, "api.steampowered.com") {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(steamJSON)),
			}, nil
		}
		if strings.Contains(urlString, "api.igdb.com") {
			igdbJSON := `[{
				"id": 3000,
				"name": "Wishlisted Game",
				"cover": {"image_id": "co_wish"},
				"external_games": [{"external_game_source": 1, "uid": "30"}]
			}]`
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(igdbJSON)),
			}, nil
		}
		return nil, nil
	}

	processor := workers.SteamImportProcessor{
		DB:          env.DB,
		Pool:        env.Pool,
		IGDB:        env.IGDBClient,
		RedisClient: env.RedisClient,
	}
	require.NoError(t, processor.ProcessTask(context.Background(), task))
}

func TestWorker_SteamImportPrivateProfile(t *testing.T) {
	env := setupImportTestEnv(t)
	userIDString := seedUser(t, env.Handler.DB)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	task, err := tasks.NewSteamImportTask(userIDString, testSteamUserID)
	require.NoError(t, err)

	runWorkerWithSteamResponse(t, env, `{"response":{}}`, task)

	logs, err := env.DB.GetUserLogs(context.Background(), userUUID)
	require.NoError(t, err)
	assert.Empty(t, logs)

	status, err := tasks.GetImportStatus(context.Background(), env.RedisClient, tasks.SourceLibrary, userIDString)
	require.NoError(t, err)
	require.NotNil(t, status)
	assert.Equal(t, tasks.StateFailed, status.State)
	assert.Equal(t, tasks.ReasonPrivateProfile, status.Reason)
}

func TestWorker_SteamWishlistImport(t *testing.T) {
	env := setupImportTestEnv(t)
	userIDString := seedUser(t, env.Handler.DB)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	task, err := tasks.NewSteamWishlistImportTask(userIDString, testSteamUserID)
	require.NoError(t, err)

	runWorkerWithSteamResponse(t, env, `{"response":{"items":[{"appid":30,"priority":1,"date_added":1700000000},{"appid":31,"priority":2,"date_added":1700000001}]}}`, task)

	logs, err := env.DB.GetUserLogs(context.Background(), userUUID)
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Equal(t, int64(3000), logs[0].GameID)
	assert.Equal(t, database.LogStatusWishlist, logs[0].Status)

	status, err := tasks.GetImportStatus(context.Background(), env.RedisClient, tasks.SourceWishlist, userIDString)
	require.NoError(t, err)
	require.NotNil(t, status)
	assert.Equal(t, tasks.StateCompleted, status.State)
	assert.Equal(t, 1, status.Imported)
	assert.Equal(t, 1, status.Skipped)
}

func TestImportHandler_Status(t *testing.T) {
	env := setupImportTestEnv(t)
	env.Handler.RedisClient = env.RedisClient
	userIDString := seedUser(t, env.Handler.DB)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)
	seedSteamAccount(t, env.Handler.DB, userUUID)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/import/steam", nil)
	rec := httptest.NewRecorder()
	c := env.Echo.NewContext(req, rec)
	c.Set("user_id", userIDString)
	require.NoError(t, env.Handler.ImportSteamGames(c))
	assert.Equal(t, http.StatusAccepted, rec.Result().StatusCode)

	// second import while the first one is queued is rejected
	rec = httptest.NewRecorder()
	c = env.Echo.NewContext(httptest.NewRequest(http.MethodPost, "/api/v1/me/import/steam", nil), rec)
	c.Set("user_id", userIDString)
	require.NoError(t, env.Handler.ImportSteamGames(c))
	assert.Equal(t, http.StatusConflict, rec.Result().StatusCode)

	rec = httptest.NewRecorder()
	c = env.Echo.NewContext(httptest.NewRequest(http.MethodGet, "/api/v1/me/import/steam/status", nil), rec)
	c.Set("user_id", userIDString)
	require.NoError(t, env.Handler.GetSteamImportStatus(c))
	assert.Equal(t, http.StatusOK, rec.Result().StatusCode)
	assert.Contains(t, rec.Body.String(), `"library":{"state":"queued"`)
	assert.Contains(t, rec.Body.String(), `"wishlist":null`)
}
