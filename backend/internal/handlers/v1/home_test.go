package v1_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHomePage_PopularGamesAndReviews(t *testing.T) {
	env := setupSocialTestEnv(t)
	users := make([]string, 0, 3)
	for _, name := range []string{"alice", "bob", "carol"} {
		users = append(users, newTestUser(t, env.DB, name))
	}
	newTestGame(t, env.DB, 1, "Popular Now")
	newTestGame(t, env.DB, 2, "Played Recently")
	newTestGame(t, env.DB, 3, "Popular Long Ago")

	// game 1: three recent players, game 2: one recent player, game 3: two players 60 days ago
	for _, u := range users {
		newTestLog(t, env.DB, u, 1, database.LogStatusPlaying, 8, "")
	}
	newTestLog(t, env.DB, users[0], 2, database.LogStatusPlayed, 0, "")
	newTestLog(t, env.DB, users[0], 3, database.LogStatusCompleted, 9, "Still the best one")
	newTestLog(t, env.DB, users[1], 3, database.LogStatusCompleted, 7, "Good, but too long")
	_, err := env.Pool.Exec(context.Background(),
		"UPDATE user_logs SET updated_at = NOW() - INTERVAL '60 days' WHERE game_id = 3")
	require.NoError(t, err)

	t.Run("Orders popular games by recent players", func(t *testing.T) {
		games := decodeBody[[]models.PopularGameResult](t, env.request(http.MethodGet, "/api/v1/games/popular", "", ""))
		require.Len(t, games, 3)
		assert.Equal(t, []int64{1, 2, 3}, []int64{games[0].GameID, games[1].GameID, games[2].GameID})
		assert.Equal(t, int32(3), games[0].RecentPlayers)
		assert.Equal(t, int32(0), games[2].RecentPlayers)
		assert.Equal(t, int32(2), games[2].TotalPlayers)
		require.NotNil(t, games[2].AverageRating)
		assert.InDelta(t, 8.0, *games[2].AverageRating, 0.001)
	})

	_, err = env.Pool.Exec(context.Background(),
		"INSERT INTO review_kudos (user_id, review_user_id, review_game_id) VALUES ($1::uuid, $2::uuid, 3)", users[2], users[1])
	require.NoError(t, err)

	t.Run("Orders popular reviews by kudos and marks the viewer's kudos", func(t *testing.T) {
		reviews := decodeBody[[]models.PopularReviewResult](t, env.request(http.MethodGet, "/api/v1/reviews/popular", users[2], ""))
		require.Len(t, reviews, 2)
		assert.Equal(t, "bob", reviews[0].Username)
		assert.Equal(t, int32(1), reviews[0].KudosCount)
		assert.True(t, reviews[0].HasKudos)
		assert.Equal(t, "alice", reviews[1].Username)
		assert.False(t, reviews[1].HasKudos)
	})

	t.Run("Shows popular reviews to guests without kudos marks", func(t *testing.T) {
		reviews := decodeBody[[]models.PopularReviewResult](t, env.request(http.MethodGet, "/api/v1/reviews/popular", "", ""))
		require.Len(t, reviews, 2)
		for _, r := range reviews {
			assert.False(t, r.HasKudos)
		}
	})
}

func TestGameHandler_ReleasesAreCached(t *testing.T) {
	env := setupGameTestEnv(t)

	igdbCalls := 0
	env.MockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
		igdbCalls++
		return &http.Response{
			StatusCode: http.StatusOK,
			Body: io.NopCloser(strings.NewReader(`[{
				"id": 501,
				"name": "Fresh Release",
				"cover": {"image_id": "co501"},
				"first_release_date": 1795000000
			}]`)),
		}, nil
	}

	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		c := env.Echo.NewContext(httptest.NewRequest(http.MethodGet, "/api/v1/games/recent-releases", nil), rec)
		require.NoError(t, env.Handler.GetRecentReleases(c))
		return rec
	}

	first := get()
	require.Equal(t, http.StatusOK, first.Code)
	assert.Contains(t, first.Body.String(), "Fresh Release")
	assert.True(t, env.RedisServer.Exists("games:recent_releases"))

	second := get()
	require.Equal(t, http.StatusOK, second.Code)
	assert.Contains(t, second.Body.String(), "Fresh Release")
	assert.Equal(t, 1, igdbCalls)

	waitForGame(t, env.Handler.DB, 501)
}

func TestGameHandler_SearchEscapesUserInput(t *testing.T) {
	env := setupGameTestEnv(t)

	var sentQuery string
	env.MockTransport.roundTripFunc = func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		sentQuery = string(body)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`[]`))}, nil
	}

	req := httptest.NewRequest(http.MethodGet, `/api/v1/games/search?q=Zelda%22%3B%20where%20id%20%3D%201%3B%20%5C`, nil)
	rec := httptest.NewRecorder()
	c := env.Echo.NewContext(req, rec)
	require.NoError(t, env.Handler.Search(c))
	require.Equal(t, http.StatusOK, rec.Code)

	assert.Contains(t, sentQuery, `search "Zelda\"; where id = 1; \\";`)
}
