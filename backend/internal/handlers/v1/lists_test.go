package v1_test

import (
	"net/http"
	"testing"

	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func listGameIDs(list models.ListDetailsResult) []int64 {
	ids := make([]int64, 0, len(list.Games))
	for _, g := range list.Games {
		ids = append(ids, g.GameID)
	}
	return ids
}

func TestListHandler_Lists(t *testing.T) {
	env := setupSocialTestEnv(t)
	alice := newTestUser(t, env.DB, "alice")
	bob := newTestUser(t, env.DB, "bob")
	newTestGame(t, env.DB, 1, "Game One")
	newTestGame(t, env.DB, 2, "Game Two")
	newTestGame(t, env.DB, 3, "Game Three")

	var listPath string

	t.Run("Creates a list with a trimmed title", func(t *testing.T) {
		rec := env.request(http.MethodPost, "/api/v1/me/lists", alice, `{"title":"  Favourite RPGs  ","description":"Long stories"}`)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

		var created models.ListSummaryResult
		require.NoError(t, jsonUnmarshal(rec, &created))
		assert.Equal(t, "Favourite RPGs", created.Title)
		assert.Equal(t, "Long stories", created.Description)
		assert.Equal(t, int64(0), created.GameCount)
		require.NotEmpty(t, created.ID)
		listPath = "/api/v1/me/lists/" + created.ID
	})

	t.Run("Rejects a list without a title", func(t *testing.T) {
		rec := env.request(http.MethodPost, "/api/v1/me/lists", alice, `{"title":""}`)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Adds games in the order they were added", func(t *testing.T) {
		for _, body := range []string{`{"game_id":1}`, `{"game_id":2}`, `{"game_id":3}`} {
			rec := env.request(http.MethodPost, listPath+"/games", alice, body)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		}
		// adding the same game again does not duplicate it
		rec := env.request(http.MethodPost, listPath+"/games", alice, `{"game_id":2}`)
		require.Equal(t, http.StatusOK, rec.Code)

		list := decodeBody[models.ListDetailsResult](t, env.request(http.MethodGet, publicListPath(listPath), "", ""))
		assert.Equal(t, []int64{1, 2, 3}, listGameIDs(list))
		assert.Equal(t, "alice", list.Username)
	})

	t.Run("Rejects a game that is not in the catalog", func(t *testing.T) {
		rec := env.request(http.MethodPost, listPath+"/games", alice, `{"game_id":999}`)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Reorders games", func(t *testing.T) {
		rec := env.request(http.MethodPut, listPath+"/games/reorder", alice, `{"game_ids":[3,1,2]}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		list := decodeBody[models.ListDetailsResult](t, env.request(http.MethodGet, publicListPath(listPath), "", ""))
		assert.Equal(t, []int64{3, 1, 2}, listGameIDs(list))
	})

	t.Run("Removes a game", func(t *testing.T) {
		rec := env.request(http.MethodDelete, listPath+"/games/1", alice, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		list := decodeBody[models.ListDetailsResult](t, env.request(http.MethodGet, publicListPath(listPath), "", ""))
		assert.Equal(t, []int64{3, 2}, listGameIDs(list))
	})

	t.Run("Does not let another user change the list", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, env.request(http.MethodPatch, listPath, bob, `{"title":"Hacked"}`).Code)
		assert.Equal(t, http.StatusNotFound, env.request(http.MethodPost, listPath+"/games", bob, `{"game_id":1}`).Code)
		assert.Equal(t, http.StatusNotFound, env.request(http.MethodPut, listPath+"/games/reorder", bob, `{"game_ids":[2,3]}`).Code)
		assert.Equal(t, http.StatusNotFound, env.request(http.MethodDelete, listPath+"/games/2", bob, "").Code)
		assert.Equal(t, http.StatusNotFound, env.request(http.MethodDelete, listPath, bob, "").Code)

		list := decodeBody[models.ListDetailsResult](t, env.request(http.MethodGet, publicListPath(listPath), "", ""))
		assert.Equal(t, "Favourite RPGs", list.Title)
		assert.Equal(t, []int64{3, 2}, listGameIDs(list))
	})

	t.Run("Renames the list", func(t *testing.T) {
		rec := env.request(http.MethodPatch, listPath, alice, `{"title":"Best RPGs","description":""}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		list := decodeBody[models.ListDetailsResult](t, env.request(http.MethodGet, publicListPath(listPath), "", ""))
		assert.Equal(t, "Best RPGs", list.Title)
	})

	t.Run("Shows the user's lists with game counts to guests", func(t *testing.T) {
		lists := decodeBody[[]models.ListSummaryResult](t, env.request(http.MethodGet, "/api/v1/profile/alice/lists", "", ""))
		require.Len(t, lists, 1)
		assert.Equal(t, int64(2), lists[0].GameCount)

		bobLists := decodeBody[[]models.ListSummaryResult](t, env.request(http.MethodGet, "/api/v1/profile/bob/lists", "", ""))
		assert.Empty(t, bobLists)
	})

	t.Run("Marks the lists that contain a game", func(t *testing.T) {
		lists := decodeBody[[]models.ListSummaryResult](t, env.request(http.MethodGet, "/api/v1/me/lists?game_id=3", alice, ""))
		require.Len(t, lists, 1)
		assert.True(t, lists[0].ContainsGame)

		lists = decodeBody[[]models.ListSummaryResult](t, env.request(http.MethodGet, "/api/v1/me/lists?game_id=1", alice, ""))
		require.Len(t, lists, 1)
		assert.False(t, lists[0].ContainsGame)
	})

	t.Run("Rejects an invalid list id", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, env.request(http.MethodGet, "/api/v1/lists/not-a-uuid", "", "").Code)
	})

	t.Run("Deletes the list", func(t *testing.T) {
		rec := env.request(http.MethodDelete, listPath, alice, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, http.StatusNotFound, env.request(http.MethodGet, publicListPath(listPath), "", "").Code)
	})
}

func TestListHandler_Favorites(t *testing.T) {
	env := setupSocialTestEnv(t)
	alice := newTestUser(t, env.DB, "alice")
	for id := int64(1); id <= 6; id++ {
		newTestGame(t, env.DB, id, "Game")
	}

	favoriteIDs := func(t *testing.T, path, userID string) []int64 {
		t.Helper()
		favorites := decodeBody[[]models.FavoriteGameResult](t, env.request(http.MethodGet, path, userID, ""))
		ids := make([]int64, 0, len(favorites))
		for i, f := range favorites {
			assert.Equal(t, int16(i+1), f.Position)
			ids = append(ids, f.GameID)
		}
		return ids
	}

	t.Run("Saves favorites in the given order", func(t *testing.T) {
		rec := env.request(http.MethodPut, "/api/v1/me/favorites", alice, `{"game_ids":[3,1,2]}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		assert.Equal(t, []int64{3, 1, 2}, favoriteIDs(t, "/api/v1/me/favorites", alice))
		assert.Equal(t, []int64{3, 1, 2}, favoriteIDs(t, "/api/v1/profile/alice/favorites", ""))
	})

	t.Run("Rejects more than five games", func(t *testing.T) {
		rec := env.request(http.MethodPut, "/api/v1/me/favorites", alice, `{"game_ids":[1,2,3,4,5,6]}`)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Rejects duplicate games", func(t *testing.T) {
		rec := env.request(http.MethodPut, "/api/v1/me/favorites", alice, `{"game_ids":[1,1]}`)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Keeps the previous favorites when a game does not exist", func(t *testing.T) {
		rec := env.request(http.MethodPut, "/api/v1/me/favorites", alice, `{"game_ids":[4,999]}`)
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		assert.Equal(t, []int64{3, 1, 2}, favoriteIDs(t, "/api/v1/me/favorites", alice))
	})

	t.Run("Clears favorites", func(t *testing.T) {
		rec := env.request(http.MethodPut, "/api/v1/me/favorites", alice, `{"game_ids":[]}`)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Empty(t, favoriteIDs(t, "/api/v1/me/favorites", alice))
	})
}

func publicListPath(ownerPath string) string {
	return "/api/v1/lists/" + ownerPath[len("/api/v1/me/lists/"):]
}
