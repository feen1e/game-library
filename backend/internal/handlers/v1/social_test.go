package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
)

type socialTestEnv struct {
	Echo *echo.Echo
	Pool *pgxpool.Pool
	DB   *database.Queries
}

func setupSocialTestEnv(t *testing.T) *socialTestEnv {
	t.Helper()
	ctx := context.Background()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:password@localhost:5432/game_library_test_db?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	db := database.New(pool)

	e := echo.New()
	e.Validator = &LogRequestValidator{validator: validator.New()}
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if userID := c.Request().Header.Get("X-Test-User-ID"); userID != "" {
				c.Set("user_id", userID)
			}
			return next(c)
		}
	})

	lists := &v1.ListHandler{DB: db, Pool: pool}
	e.GET("/api/v1/lists/:list_id", lists.GetListDetails)
	e.GET("/api/v1/me/lists", lists.GetMyLists)
	e.POST("/api/v1/me/lists", lists.CreateList)
	e.PATCH("/api/v1/me/lists/:list_id", lists.UpdateList)
	e.DELETE("/api/v1/me/lists/:list_id", lists.DeleteList)
	e.POST("/api/v1/me/lists/:list_id/games", lists.AddGameToList)
	e.DELETE("/api/v1/me/lists/:list_id/games/:game_id", lists.RemoveGameFromList)
	e.PUT("/api/v1/me/lists/:list_id/games/reorder", lists.ReorderListGames)
	e.GET("/api/v1/profile/:username/lists", lists.GetUserLists)
	e.GET("/api/v1/me/favorites", lists.GetMyFavorites)
	e.PUT("/api/v1/me/favorites", lists.SetMyFavorites)
	e.GET("/api/v1/profile/:username/favorites", lists.GetUserFavorites)

	follows := &v1.FollowsHandler{DB: db}
	e.POST("/api/v1/profile/:username/follow", follows.FollowUser)
	e.DELETE("/api/v1/profile/:username/follow", follows.UnfollowUser)
	e.GET("/api/v1/me/follow-stats", follows.GetMyFollowStats)
	e.GET("/api/v1/profile/:username/follow-stats", follows.GetFollowStats)
	e.GET("/api/v1/profile/:username/followers", follows.GetFollowers)
	e.GET("/api/v1/profile/:username/following", follows.GetFollowing)
	e.GET("/api/v1/me/feed", follows.GetMyFeed)

	games := &v1.GameHandler{DB: db}
	e.GET("/api/v1/games/popular", games.GetPopularGames)
	reviews := &v1.ReviewHandler{DB: db}
	e.GET("/api/v1/reviews/popular", reviews.GetPopularReviews)

	_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games CASCADE;")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games CASCADE;")
		pool.Close()
	})

	return &socialTestEnv{Echo: e, Pool: pool, DB: db}
}

func (env *socialTestEnv) request(method, path, userID, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	if userID != "" {
		req.Header.Set("X-Test-User-ID", userID)
	}
	rec := httptest.NewRecorder()
	env.Echo.ServeHTTP(rec, req)
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var value T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &value))
	return value
}

func jsonUnmarshal(rec *httptest.ResponseRecorder, out any) error {
	return json.Unmarshal(rec.Body.Bytes(), out)
}

func newTestUser(t *testing.T, db *database.Queries, username string) string {
	t.Helper()
	user, err := db.CreateUser(context.Background(), database.CreateUserParams{
		Username:     username,
		Email:        pgtype.Text{String: username + "@example.com", Valid: true},
		PasswordHash: pgtype.Text{String: "hash", Valid: true},
	})
	require.NoError(t, err)
	return user.ID.String()
}

func newTestGame(t *testing.T, db *database.Queries, id int64, title string) {
	t.Helper()
	require.NoError(t, db.UpsertGame(context.Background(), database.UpsertGameParams{
		ID:      id,
		Title:   title,
		CoverID: pgtype.Text{String: "co_test", Valid: true},
	}))
}

func newTestLog(t *testing.T, db *database.Queries, userID string, gameID int64, status database.LogStatus, rating int16, review string) {
	t.Helper()
	var userUUID pgtype.UUID
	require.NoError(t, userUUID.Scan(userID))
	_, err := db.UpsertUserLog(context.Background(), database.UpsertUserLogParams{
		UserID: userUUID,
		GameID: gameID,
		Status: status,
		Rating: pgtype.Int2{Int16: rating, Valid: rating > 0},
		Review: pgtype.Text{String: review, Valid: review != ""},
	})
	require.NoError(t, err)
}
