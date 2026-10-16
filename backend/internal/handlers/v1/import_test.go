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

		// defaultTransport := http.DefaultClient.Transport
		// http.DefaultClient.Transport = env.MockTransport
		// t.Cleanup(func() {
		// 	http.DefaultClient.Transport = defaultTransport
		// })

		seedSteamAccount(t, env.Handler.DB, userUUID)
		// ctx := context.Background()
		// err := env.Handler.DB.UpsertGame(ctx, database.UpsertGameParams{
		// 	ID:         1000,
		// 	Title:      "Existing game",
		// 	SteamAppID: pgtype.Int8{Int64: 10, Valid: true},
		// })
		// require.NoError(t, err)

		// env.MockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
		// 	urlString := req.URL.String()
		// 	if strings.Contains(urlString, "api.steampowered.com") {
		// 		steamJSON := `{
		// 			"response": {
		// 				"games": [
		// 					{"appid": 10, "playtime_forever": 60},
		// 					{"appid": 20, "playtime_forever": 5}
		// 				]
		// 			}
		// 		}`
		// 		return &http.Response{
		// 			StatusCode: http.StatusOK,
		// 			Body:       io.NopCloser(strings.NewReader(steamJSON)),
		// 		}, nil
		// 	}

		// 	if strings.Contains(urlString, "api.igdb.com") {
		// 		bodyBytes, _ := io.ReadAll(req.Body)
		// 		assert.Contains(t, string(bodyBytes), `20`)
		// 		assert.NotContains(t, string(bodyBytes), `10`)
		// 		igdbJSON := `[{
		// 			"id": 2000,
		// 			"name": "Missing Game",
		// 			"cover": {"image_id": "co_missing"},
		// 			"external_games": [{"external_game_source": 1, "uid": "20"}]
		// 		}]`
		// 		return &http.Response{
		// 			StatusCode: http.StatusOK,
		// 			Body:       io.NopCloser(strings.NewReader(igdbJSON)),
		// 		}, nil
		// 	}

		// 	return nil, nil
		// }

		req := httptest.NewRequest(http.MethodPost, "/api/v1/me/import/steam", nil)
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(req, rec)
		c.Set("user_id", userIDString)

		err := env.Handler.ImportSteamGames(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusAccepted, rec.Result().StatusCode)
		assert.Contains(t, rec.Body.String(), "Steam import started")

		// logs, err := env.Handler.DB.GetUserLogs(ctx, userUUID)
		// require.NoError(t, err)
		// assert.Len(t, logs, 2)

		// for _, log := range logs {
		// 	switch log.GameID {
		// 	case 1000:
		// 		assert.Equal(t, database.LogStatusPlayed, log.Status)
		// 	case 2000:
		// 		assert.Equal(t, database.LogStatusBacklog, log.Status)
		// 	}
		// }
	})

	t.Run("Returns bad request if no Steam account is linked", func(t *testing.T) {
		env := setupImportTestEnv(t)
		userIDString := seedUser(t, env.Handler.DB)
		// var userUUID pgtype.UUID
		// _ = userUUID.Scan(userIDString)

		// defaultTransport := http.DefaultClient.Transport
		// http.DefaultClient.Transport = env.MockTransport
		// t.Cleanup(func() {
		// 	http.DefaultClient.Transport = defaultTransport
		// })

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
