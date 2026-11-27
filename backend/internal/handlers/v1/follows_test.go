package v1_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func followUsernames(items []models.FollowUserItem) []string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.Username)
	}
	return names
}

func TestFollowsHandler_Follows(t *testing.T) {
	env := setupSocialTestEnv(t)
	alice := newTestUser(t, env.DB, "alice")
	newTestUser(t, env.DB, "bob")

	t.Run("Follows a user", func(t *testing.T) {
		rec := env.request(http.MethodPost, "/api/v1/profile/bob/follow", alice, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		stats := decodeBody[models.FollowStatsResult](t, env.request(http.MethodGet, "/api/v1/profile/bob/follow-stats", alice, ""))
		assert.Equal(t, int32(1), stats.FollowersCount)
		assert.True(t, stats.IsFollowing)

		mine := decodeBody[models.FollowStatsResult](t, env.request(http.MethodGet, "/api/v1/me/follow-stats", alice, ""))
		assert.Equal(t, int32(1), mine.FollowingCount)
		assert.Equal(t, int32(0), mine.FollowersCount)
	})

	t.Run("Shows follow counts to guests", func(t *testing.T) {
		stats := decodeBody[models.FollowStatsResult](t, env.request(http.MethodGet, "/api/v1/profile/bob/follow-stats", "", ""))
		assert.Equal(t, int32(1), stats.FollowersCount)
		assert.False(t, stats.IsFollowing)
	})

	t.Run("Following twice does not count twice", func(t *testing.T) {
		require.Equal(t, http.StatusOK, env.request(http.MethodPost, "/api/v1/profile/bob/follow", alice, "").Code)
		stats := decodeBody[models.FollowStatsResult](t, env.request(http.MethodGet, "/api/v1/profile/bob/follow-stats", "", ""))
		assert.Equal(t, int32(1), stats.FollowersCount)
	})

	t.Run("Rejects following yourself", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, env.request(http.MethodPost, "/api/v1/profile/alice/follow", alice, "").Code)
	})

	t.Run("Returns 404 for a user that does not exist", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, env.request(http.MethodPost, "/api/v1/profile/nobody/follow", alice, "").Code)
	})

	t.Run("Lists followers and followed users", func(t *testing.T) {
		followers := decodeBody[[]models.FollowUserItem](t, env.request(http.MethodGet, "/api/v1/profile/bob/followers", "", ""))
		assert.Equal(t, []string{"alice"}, followUsernames(followers))

		following := decodeBody[[]models.FollowUserItem](t, env.request(http.MethodGet, "/api/v1/profile/alice/following", "", ""))
		assert.Equal(t, []string{"bob"}, followUsernames(following))
	})

	t.Run("Paginates followers without duplicates", func(t *testing.T) {
		for i := 1; i <= 3; i++ {
			fan := newTestUser(t, env.DB, fmt.Sprintf("fan%d", i))
			require.Equal(t, http.StatusOK, env.request(http.MethodPost, "/api/v1/profile/bob/follow", fan, "").Code)
		}

		seen := map[string]bool{}
		for page, expected := range map[int]int{1: 2, 2: 2, 3: 0} {
			items := decodeBody[[]models.FollowUserItem](t, env.request(http.MethodGet,
				fmt.Sprintf("/api/v1/profile/bob/followers?limit=2&page=%d", page), "", ""))
			assert.Len(t, items, expected, "page %d", page)
			for _, name := range followUsernames(items) {
				assert.False(t, seen[name], "%s returned twice", name)
				seen[name] = true
			}
		}
		assert.Len(t, seen, 4)
	})

	t.Run("Rejects invalid pagination", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, env.request(http.MethodGet, "/api/v1/profile/bob/followers?page=0", "", "").Code)
	})

	t.Run("Unfollows a user", func(t *testing.T) {
		require.Equal(t, http.StatusOK, env.request(http.MethodDelete, "/api/v1/profile/bob/follow", alice, "").Code)

		stats := decodeBody[models.FollowStatsResult](t, env.request(http.MethodGet, "/api/v1/profile/bob/follow-stats", alice, ""))
		assert.False(t, stats.IsFollowing)
		assert.Equal(t, int32(3), stats.FollowersCount)
	})
}

func TestFollowsHandler_Feed(t *testing.T) {
	env := setupSocialTestEnv(t)
	alice := newTestUser(t, env.DB, "alice")
	bob := newTestUser(t, env.DB, "bob")
	carol := newTestUser(t, env.DB, "carol")
	newTestGame(t, env.DB, 1, "Game One")
	newTestGame(t, env.DB, 2, "Game Two")
	newTestGame(t, env.DB, 3, "Game Three")

	newTestLog(t, env.DB, bob, 1, database.LogStatusBacklog, 0, "")
	newTestLog(t, env.DB, bob, 2, database.LogStatusBacklog, 0, "")
	newTestLog(t, env.DB, bob, 3, database.LogStatusCompleted, 9, "Great ending")

	newTestLog(t, env.DB, carol, 1, database.LogStatusPlaying, 0, "")

	_, err := env.Pool.Exec(context.Background(),
		"UPDATE user_logs SET updated_at = '2026-01-15 12:03:00+00' WHERE user_id IN ($1::uuid, $2::uuid)", bob, carol)
	require.NoError(t, err)

	t.Run("Is empty when the user follows nobody", func(t *testing.T) {
		feed := decodeBody[[]models.FeedItemResult](t, env.request(http.MethodGet, "/api/v1/me/feed", alice, ""))
		assert.Empty(t, feed)
	})

	t.Run("Groups library changes and shows reviews of followed users", func(t *testing.T) {
		require.Equal(t, http.StatusOK, env.request(http.MethodPost, "/api/v1/profile/bob/follow", alice, "").Code)

		feed := decodeBody[[]models.FeedItemResult](t, env.request(http.MethodGet, "/api/v1/me/feed", alice, ""))
		require.Len(t, feed, 2)

		byType := map[string]models.FeedItemResult{}
		for _, item := range feed {
			assert.Equal(t, "bob", item.Username)
			byType[item.EventType] = item
		}

		library, ok := byType["library"]
		require.True(t, ok)
		assert.Equal(t, "backlog", library.Status)
		assert.Equal(t, int32(2), library.GameCount)
		assert.Len(t, library.Games, 2)

		review, ok := byType["review"]
		require.True(t, ok)
		assert.Equal(t, "Great ending", review.Review)
		require.NotNil(t, review.Rating)
		assert.Equal(t, int16(9), *review.Rating)
	})
}
