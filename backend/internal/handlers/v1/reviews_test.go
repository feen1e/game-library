package v1_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ReviewTestEnv struct {
	Echo    *echo.Echo
	Handler *v1.ReviewHandler
	Pool    *pgxpool.Pool
	DB      *database.Queries
}

func setupReviewTestEnv(t *testing.T) *ReviewTestEnv {
	ctx := context.Background()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://user:password@localhost:5432/game_library_test_db?sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	dbQueries := database.New(pool)
	e := echo.New()
	// testing middleware to inject user_id when routing via ServeHTTP
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if testUserID := c.Request().Header.Get("X-Test-User-ID"); testUserID != "" {
				c.Set("user_id", testUserID)
			}
			return next(c)
		}
	})
	handler := &v1.ReviewHandler{
		DB: dbQueries,
	}
	e.GET("/api/v1/games/:game_id/ratings", handler.GetGameRatings)
	e.GET("/api/v1/games/:game_id/reviews", handler.GetGameReviews)
	e.POST("/api/v1/me/kudos/game/:review_game_id/review/:review_user_id", handler.GiveKudos)
	e.DELETE("/api/v1/me/kudos/game/:review_game_id/review/:review_user_id", handler.RemoveKudos)

	_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games, user_logs CASCADE;")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "TRUNCATE TABLE users, games, user_logs CASCADE;")
		pool.Close()
	})

	return &ReviewTestEnv{
		Echo:    e,
		Handler: handler,
		Pool:    pool,
		DB:      dbQueries,
	}
}

func createTestReviewer(t *testing.T, db *database.Queries, username string, email string) (string, pgtype.UUID) {
	ctx := context.Background()
	user, err := db.CreateUser(ctx, database.CreateUserParams{
		Username:     username,
		Email:        pgtype.Text{String: email, Valid: true},
		PasswordHash: pgtype.Text{String: "hashedPassword", Valid: true},
	})
	require.NoError(t, err)

	b := user.ID.Bytes
	uuidStr := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	return uuidStr, user.ID
}

func seedReviewsData(t *testing.T, db *database.Queries) (aliceID string, bobID string) {
	ctx := context.Background()
	require.NoError(t, db.UpsertGame(ctx, database.UpsertGameParams{
		ID:      1111,
		Title:   "Testing Game 1111",
		CoverID: pgtype.Text{String: "co_tg1111", Valid: true},
	}))

	aliceStr, aliceUUID := createTestReviewer(t, db, "alice", "alice@example.com")
	bobStr, bobUUID := createTestReviewer(t, db, "bob", "bob@example.com")

	var zeroPlaytime pgtype.Numeric
	_ = zeroPlaytime.Scan("0.0")

	_, err := db.UpsertUserLog(ctx, database.UpsertUserLogParams{
		UserID:          aliceUUID,
		GameID:          1111,
		Status:          database.LogStatusPlayed,
		Rating:          pgtype.Int2{Int16: 10, Valid: true},
		Review:          pgtype.Text{String: "Masterpiece!", Valid: true},
		Playtime:        zeroPlaytime,
		ContainsSpoiler: false,
	})
	require.NoError(t, err)

	time.Sleep(10 * time.Millisecond)

	_, err = db.UpsertUserLog(ctx, database.UpsertUserLogParams{
		UserID:          bobUUID,
		GameID:          1111,
		Status:          database.LogStatusPlayed,
		Rating:          pgtype.Int2{Int16: 8, Valid: true},
		Review:          pgtype.Text{String: "Great.", Valid: true},
		Playtime:        zeroPlaytime,
		ContainsSpoiler: true,
	})
	require.NoError(t, err)

	return aliceStr, bobStr
}

func TestReviewHandler_GetGameRatings(t *testing.T) {
	env := setupReviewTestEnv(t)
	seedReviewsData(t, env.DB)

	t.Run("Calculates average rating and distribution accurately", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/games/1111/ratings", nil)
		rec := httptest.NewRecorder()

		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var result models.RatingDistributionResult
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))

		assert.Equal(t, 2, result.TotalRatings)
		assert.InDelta(t, 9.0, result.AverageRating, 0.01)
		assert.Equal(t, int64(1), result.RatingCounts[10])
		assert.Equal(t, int64(1), result.RatingCounts[8])
	})

	t.Run("Returns 400 for invalid game_id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/games/invalid/ratings", nil)
		rec := httptest.NewRecorder()

		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestReviewHandler_ReviewsAndKudos(t *testing.T) {
	env := setupReviewTestEnv(t)
	aliceID, bobID := seedReviewsData(t, env.DB)

	t.Run("Gives kudos, sorts by kudos, and reflects has_kudos for caller", func(t *testing.T) {
		// Bob gives kudos
		kudosURL := fmt.Sprintf("/api/v1/me/kudos/game/1111/review/%s", aliceID)
		kudosReq := httptest.NewRequest(http.MethodPost, kudosURL, nil)
		kudosReq.Header.Set("X-Test-User-ID", bobID)
		kudosRec := httptest.NewRecorder()

		env.Echo.ServeHTTP(kudosRec, kudosReq)
		assert.Equal(t, http.StatusOK, kudosRec.Code)

		// fetch reviews sorted by kudos as Bob
		revReq := httptest.NewRequest(http.MethodGet, "/api/v1/games/1111/reviews?sort=kudos&page=1&limit=20", nil)
		revReq.Header.Set("X-Test-User-ID", bobID)
		revRec := httptest.NewRecorder()

		env.Echo.ServeHTTP(revRec, revReq)
		assert.Equal(t, http.StatusOK, revRec.Code)

		var reviews []models.SingleReview
		require.NoError(t, json.Unmarshal(revRec.Body.Bytes(), &reviews))
		require.Len(t, reviews, 2)

		// Alice's review should be #1 and HasKudos should be true for Bob
		assert.Equal(t, "alice", reviews[0].Username)
		assert.Equal(t, int32(1), reviews[0].KudosCount)
		assert.True(t, reviews[0].HasKudos)

		// Bob's review should be #2 with 0 kudos
		assert.Equal(t, "bob", reviews[1].Username)
		assert.Equal(t, int32(0), reviews[1].KudosCount)
		assert.False(t, reviews[1].HasKudos)
	})

	t.Run("Counts kudos from one user only once", func(t *testing.T) {
		kudosURL := fmt.Sprintf("/api/v1/me/kudos/game/1111/review/%s", aliceID)
		for range 2 {
			req := httptest.NewRequest(http.MethodPost, kudosURL, nil)
			req.Header.Set("X-Test-User-ID", bobID)
			rec := httptest.NewRecorder()
			env.Echo.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
		}

		req := httptest.NewRequest(http.MethodGet, "/api/v1/games/1111/reviews?sort=kudos&page=1&limit=20", nil)
		rec := httptest.NewRecorder()
		env.Echo.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var reviews []models.SingleReview
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &reviews))
		require.NotEmpty(t, reviews)
		assert.Equal(t, "alice", reviews[0].Username)
		assert.Equal(t, int32(1), reviews[0].KudosCount)
		assert.False(t, reviews[0].HasKudos)
	})

	t.Run("Returns 404 for kudos to a review that does not exist", func(t *testing.T) {
		url := fmt.Sprintf("/api/v1/me/kudos/game/2222/review/%s", aliceID)
		req := httptest.NewRequest(http.MethodPost, url, nil)
		req.Header.Set("X-Test-User-ID", bobID)
		rec := httptest.NewRecorder()

		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("Filters reviews by specific rating", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/games/1111/reviews?sort=time&page=1&limit=20&rating=8", nil)
		req.Header.Set("X-Test-User-ID", aliceID)
		rec := httptest.NewRecorder()

		env.Echo.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var reviews []models.SingleReview
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &reviews))
		require.Len(t, reviews, 1)
		assert.Equal(t, "bob", reviews[0].Username)
		require.NotNil(t, reviews[0].Rating)
		assert.Equal(t, int16(8), *reviews[0].Rating)
	})

	t.Run("Removes kudos properly", func(t *testing.T) {
		delURL := fmt.Sprintf("/api/v1/me/kudos/game/1111/review/%s", aliceID)
		delReq := httptest.NewRequest(http.MethodDelete, delURL, nil)
		delReq.Header.Set("X-Test-User-ID", bobID)
		delRec := httptest.NewRecorder()

		env.Echo.ServeHTTP(delRec, delReq)
		assert.Equal(t, http.StatusOK, delRec.Code)

		revReq := httptest.NewRequest(http.MethodGet, "/api/v1/games/1111/reviews?sort=kudos&page=1&limit=20", nil)
		revReq.Header.Set("X-Test-User-ID", bobID)
		revRec := httptest.NewRecorder()

		env.Echo.ServeHTTP(revRec, revReq)
		require.Equal(t, http.StatusOK, revRec.Code)
		var reviews []models.SingleReview
		require.NoError(t, json.Unmarshal(revRec.Body.Bytes(), &reviews))

		found := false
		for _, r := range reviews {
			if r.Username == "alice" {
				found = true
				assert.Equal(t, int32(0), r.KudosCount)
				assert.False(t, r.HasKudos)
			}
		}
		assert.True(t, found, "Alice's review must be listed")
	})

	t.Run("Rejects invalid query parameters on GetGameReviews", func(t *testing.T) {
		badURLs := []string{
			"/api/v1/games/1111/reviews?sort=invalid&page=1&limit=20",
			"/api/v1/games/1111/reviews?sort=time&page=abc&limit=20",
			"/api/v1/games/1111/reviews?sort=time&page=1&limit=abc",
			"/api/v1/games/1111/reviews?sort=time&page=1&limit=20&rating=bad",
		}

		for _, url := range badURLs {
			req := httptest.NewRequest(http.MethodGet, url, nil)
			req.Header.Set("X-Test-User-ID", aliceID)
			rec := httptest.NewRecorder()

			env.Echo.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusBadRequest, rec.Code, "Expected 400 for URL: %s", url)
		}
	})
}
