package v1_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProfileHandler_RecentActivity(t *testing.T) {
	env := setupSocialTestEnv(t)
	ctx := context.Background()

	profiles := &v1.ProfileHandler{DB: env.DB}
	env.Echo.GET("/api/v1/profile/:username/library/recent", profiles.GetRecentLibrary)
	env.Echo.GET("/api/v1/profile/:username/lists/recent", profiles.GetRecentLists)
	env.Echo.GET("/api/v1/profile/:username/reviews/recent", profiles.GetRecentReviews)
	env.Echo.GET("/api/v1/profile/:username/reviews", profiles.GetReviews)
	env.Echo.GET("/api/v1/me/library/recent", profiles.GetMyRecentLibrary)
	env.Echo.GET("/api/v1/me/lists/recent", profiles.GetMyRecentLists)
	env.Echo.GET("/api/v1/me/reviews/recent", profiles.GetMyRecentReviews)
	env.Echo.GET("/api/v1/me/reviews", profiles.GetMyReviews)

	alice := newTestUser(t, env.DB, "alice")
	newTestUser(t, env.DB, "bob") // profile without any data

	// 12 games in the library
	for id := int64(1); id <= 12; id++ {
		newTestGame(t, env.DB, id, fmt.Sprintf("Game %d", id))
		newTestLog(t, env.DB, alice, id, database.LogStatusPlayed, 0, "")
	}
	// reviews
	for _, r := range []struct {
		gameID  int64
		review  string
		spoiler bool
	}{{2, "Great story.", false}, {4, "Too short.", false}, {6, "The ending twist!", true}, {8, "   ", false}} {
		var aliceUUID pgtype.UUID
		require.NoError(t, aliceUUID.Scan(alice))
		_, err := env.DB.UpsertUserLog(ctx, database.UpsertUserLogParams{
			UserID:          aliceUUID,
			GameID:          r.gameID,
			Status:          database.LogStatusCompleted,
			Rating:          pgtype.Int2{Int16: 8, Valid: true},
			Review:          pgtype.Text{String: r.review, Valid: true},
			ContainsSpoiler: r.spoiler,
		})
		require.NoError(t, err)
	}
	_, err := env.Pool.Exec(ctx, `
		UPDATE user_logs SET updated_at = NOW() - make_interval(hours => game_id::int)
		WHERE user_id = $1`, alice)
	require.NoError(t, err)

	// 12 lists
	var aliceUUID pgtype.UUID
	require.NoError(t, aliceUUID.Scan(alice))
	listIDs := make(map[int]string)
	for n := 1; n <= 12; n++ {
		list, err := env.DB.CreateList(ctx, database.CreateListParams{
			UserID: aliceUUID,
			Title:  fmt.Sprintf("List %d", n),
		})
		require.NoError(t, err)
		listIDs[n] = list.ID.String()
		_, err = env.Pool.Exec(ctx, `UPDATE lists SET updated_at = NOW() - make_interval(hours => $2) WHERE id = $1`,
			list.ID, n)
		require.NoError(t, err)
	}
	_, err = env.Pool.Exec(ctx, `INSERT INTO list_games (list_id, game_id, order_index) VALUES ($1, 1, 0), ($1, 2, 1)`,
		listIDs[1])
	require.NoError(t, err)

	t.Run("Recent library returns the 10 most recently updated games, newest first", func(t *testing.T) {
		for _, req := range []struct{ path, userID string }{
			{"/api/v1/profile/alice/library/recent", ""},
			{"/api/v1/me/library/recent", alice},
		} {
			games := decodeBody[[]models.LibraryGameResult](t, env.request(http.MethodGet, req.path, req.userID, ""))
			require.Len(t, games, 10, req.path)
			for i, game := range games {
				assert.Equal(t, int64(i+1), game.GameID, req.path)
			}
			assert.Equal(t, "https://images.igdb.com/igdb/image/upload/t_cover_big/co_test.jpg", games[0].CoverURL)
		}
	})

	t.Run("Recent lists returns the 10 most recently updated lists with their game counts", func(t *testing.T) {
		for _, req := range []struct{ path, userID string }{
			{"/api/v1/profile/alice/lists/recent", ""},
			{"/api/v1/me/lists/recent", alice},
		} {
			lists := decodeBody[[]models.UserListResult](t, env.request(http.MethodGet, req.path, req.userID, ""))
			require.Len(t, lists, 10, req.path)
			for i, list := range lists {
				assert.Equal(t, fmt.Sprintf("List %d", i+1), list.Title, req.path)
			}
			assert.Equal(t, listIDs[1], lists[0].ID)
			assert.Equal(t, int32(2), lists[0].GameCount)
			assert.Equal(t, int32(0), lists[1].GameCount)
		}
	})

	t.Run("Recent reviews skips library entries without review text", func(t *testing.T) {
		for _, req := range []struct{ path, userID string }{
			{"/api/v1/profile/alice/reviews/recent", ""},
			{"/api/v1/me/reviews/recent", alice},
		} {
			reviews := decodeBody[[]models.UserReviewResult](t, env.request(http.MethodGet, req.path, req.userID, ""))
			require.Len(t, reviews, 3, req.path)
			assert.Equal(t, []int64{2, 4, 6}, []int64{reviews[0].GameID, reviews[1].GameID, reviews[2].GameID})
			assert.Equal(t, "Great story.", reviews[0].Review)
			assert.Equal(t, "Game 2", reviews[0].GameTitle)
			require.NotNil(t, reviews[0].Rating)
			assert.Equal(t, int16(8), *reviews[0].Rating)
			assert.False(t, reviews[0].ContainsSpoiler)
			assert.True(t, reviews[2].ContainsSpoiler)
		}
	})

	t.Run("All reviews are paginated", func(t *testing.T) {
		for _, req := range []struct{ path, userID string }{
			{"/api/v1/profile/alice/reviews", ""},
			{"/api/v1/me/reviews", alice},
		} {
			first := decodeBody[[]models.UserReviewResult](t,
				env.request(http.MethodGet, req.path+"?limit=2&page=1", req.userID, ""))
			second := decodeBody[[]models.UserReviewResult](t,
				env.request(http.MethodGet, req.path+"?limit=2&page=2", req.userID, ""))
			require.Len(t, first, 2, req.path)
			require.Len(t, second, 1, req.path)
			assert.Equal(t, int64(6), second[0].GameID)

			rec := env.request(http.MethodGet, req.path+"?page=0", req.userID, "")
			assert.Equal(t, http.StatusBadRequest, rec.Code, req.path)
		}
	})

	t.Run("A profile without any data returns empty arrays, not null", func(t *testing.T) {
		for _, path := range []string{
			"/api/v1/profile/bob/library/recent",
			"/api/v1/profile/bob/lists/recent",
			"/api/v1/profile/bob/reviews/recent",
			"/api/v1/profile/bob/reviews",
		} {
			rec := env.request(http.MethodGet, path, "", "")
			require.Equal(t, http.StatusOK, rec.Code, path)
			assert.JSONEq(t, "[]", rec.Body.String(), path)
		}
	})

	t.Run("Returns 404 for a user that does not exist", func(t *testing.T) {
		for _, path := range []string{
			"/api/v1/profile/nobody/library/recent",
			"/api/v1/profile/nobody/lists/recent",
			"/api/v1/profile/nobody/reviews/recent",
			"/api/v1/profile/nobody/reviews",
		} {
			rec := env.request(http.MethodGet, path, "", "")
			assert.Equal(t, http.StatusNotFound, rec.Code, path)
		}
	})
}
