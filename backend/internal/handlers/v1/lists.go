package v1

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
)

type ListHandler struct {
	DB   *database.Queries
	Pool *pgxpool.Pool
}

// GET /api/v1/me/favorites
func (h *ListHandler) GetMyFavorites(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	favorites, err := h.fetchFavorites(ctx, userUUID)
	if err != nil {
		c.Logger().Error("failed to fetch user favorites", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load favorite games"})
	}

	return c.JSON(http.StatusOK, favorites)
}

// GET /api/v1/profile/:username/favorites
func (h *ListHandler) GetUserFavorites(c *echo.Context) error {
	ctx := c.Request().Context()
	username := c.Param("username")

	user, err := h.DB.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "User not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load user"})
	}

	favorites, err := h.fetchFavorites(ctx, user.ID)
	if err != nil {
		c.Logger().Error("failed to fetch user favorites", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load favorite games"})
	}

	return c.JSON(http.StatusOK, favorites)
}

// PUT /api/v1/me/favorites
func (h *ListHandler) SetMyFavorites(c *echo.Context) error {
	var req models.SetFavoritesRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	if len(req.GameIDs) > 5 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "You can only select up to 5 favorite games"})
	}

	// Ensure no duplicate game IDs in payload
	seen := make(map[int64]bool, len(req.GameIDs))
	for _, id := range req.GameIDs {
		if id <= 0 || seen[id] {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid or duplicate game IDs in favorites"})
		}
		seen[id] = true
	}

	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		c.Logger().Error("failed to begin transaction", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	qtx := h.DB.WithTx(tx)

	if err := qtx.ClearUserFavorites(ctx, userUUID); err != nil {
		c.Logger().Error("failed to clear existing favorites", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to update favorites"})
	}

	if len(req.GameIDs) > 0 {
		batchParams := make([]database.InsertUserFavoritesBatchParams, 0, len(req.GameIDs))
		for index, gameID := range req.GameIDs {
			batchParams = append(batchParams, database.InsertUserFavoritesBatchParams{
				UserID:   userUUID,
				GameID:   gameID,
				Position: int16(index + 1),
			})
		}

		br := qtx.InsertUserFavoritesBatch(ctx, batchParams)
		var batchErr error
		br.Exec(func(_ int, err error) {
			if err != nil && batchErr == nil {
				batchErr = err
			}
		})
		_ = br.Close()

		if batchErr != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "One or more games were not found"})
		}
	}

	if err := tx.Commit(ctx); err != nil {
		c.Logger().Error("failed to commit favorites transaction", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to save favorites"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Favorite games updated"})
}

func (h *ListHandler) fetchFavorites(ctx context.Context, userUUID pgtype.UUID) ([]models.FavoriteGameResult, error) {
	rows, err := h.DB.GetUserFavorites(ctx, userUUID)
	if err != nil {
		return nil, err
	}

	result := make([]models.FavoriteGameResult, 0, len(rows))
	for _, row := range rows {
		var coverURL string
		if row.CoverID.Valid && row.CoverID.String != "" {
			coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", row.CoverID.String)
		}
		result = append(result, models.FavoriteGameResult{
			GameID:   row.GameID,
			Title:    row.Title,
			CoverURL: coverURL,
			Position: row.Position,
		})
	}
	return result, nil
}

// GET /api/v1/me/lists?game_id=123
func (h *ListHandler) GetMyLists(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	var lists []models.ListSummaryResult
	var err error
	if raw := c.QueryParam("game_id"); raw != "" {
		var gameID int64
		gameID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
		}
		lists, err = h.fetchUserListsWithGame(ctx, userUUID, gameID)
	} else {
		lists, err = h.fetchUserLists(ctx, userUUID)
	}

	if err != nil {
		c.Logger().Error("failed to fetch user lists", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load lists"})
	}
	return c.JSON(http.StatusOK, lists)
}

// GET /api/v1/profile/:username/lists
func (h *ListHandler) GetUserLists(c *echo.Context) error {
	ctx := c.Request().Context()
	username := c.Param("username")

	user, err := h.DB.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "User not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load user"})
	}

	lists, err := h.fetchUserLists(ctx, user.ID)
	if err != nil {
		c.Logger().Error("failed to fetch user lists", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load lists"})
	}
	return c.JSON(http.StatusOK, lists)
}

// GET /api/v1/lists/:list_id
func (h *ListHandler) GetListDetails(c *echo.Context) error {
	ctx := c.Request().Context()
	var listUUID pgtype.UUID
	if err := listUUID.Scan(c.Param("list_id")); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid list ID"})
	}

	listInfo, err := h.DB.GetListByID(ctx, listUUID)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "List not found"})
	} else if err != nil {
		c.Logger().Error("failed to get list details", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load list"})
	}

	gameRows, err := h.DB.GetListGames(ctx, listUUID)
	if err != nil {
		c.Logger().Error("failed to get list games", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load list games"})
	}

	games := make([]models.ListGameItem, 0, len(gameRows))
	for _, g := range gameRows {
		var coverURL string
		if g.CoverID.Valid && g.CoverID.String != "" {
			coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", g.CoverID.String)
		}
		games = append(games, models.ListGameItem{
			GameID:     g.GameID,
			Title:      g.Title,
			CoverURL:   coverURL,
			OrderIndex: g.OrderIndex,
			AddedAt:    g.AddedAt.Time,
		})
	}

	return c.JSON(http.StatusOK, models.ListDetailsResult{
		ID:          listInfo.ID.String(),
		UserID:      listInfo.UserID.String(),
		Username:    listInfo.Username,
		Title:       listInfo.Title,
		Description: listInfo.Description.String,
		CreatedAt:   listInfo.CreatedAt.Time,
		UpdatedAt:   listInfo.UpdatedAt.Time,
		Games:       games,
	})
}

// POST /api/v1/me/lists
func (h *ListHandler) CreateList(c *echo.Context) error {
	var req models.CreateOrUpdateListRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Title is required and must be under 120 characters"})
	}

	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	created, err := h.DB.CreateList(ctx, database.CreateListParams{
		UserID: userUUID,
		Title:  strings.TrimSpace(req.Title),
		Description: pgtype.Text{
			String: strings.TrimSpace(req.Description),
			Valid:  true,
		},
	})
	if err != nil {
		c.Logger().Error("failed to create list", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to create list"})
	}

	return c.JSON(http.StatusCreated, models.ListSummaryResult{
		ID:          created.ID.String(),
		Title:       created.Title,
		Description: created.Description.String,
		GameCount:   0,
		CreatedAt:   created.CreatedAt.Time,
		UpdatedAt:   created.UpdatedAt.Time,
	})
}

// PATCH /api/v1/me/lists/:list_id
func (h *ListHandler) UpdateList(c *echo.Context) error {
	var listUUID pgtype.UUID
	if err := listUUID.Scan(c.Param("list_id")); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid list ID"})
	}

	var req models.CreateOrUpdateListRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid title or description"})
	}

	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	rowsAffected, err := h.DB.UpdateList(ctx, database.UpdateListParams{
		ListID: listUUID,
		UserID: userUUID,
		Title:  strings.TrimSpace(req.Title),
		Description: pgtype.Text{
			String: strings.TrimSpace(req.Description),
			Valid:  true,
		},
	})
	if err != nil {
		c.Logger().Error("failed to update list", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to update list"})
	}
	if rowsAffected == 0 {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "List not found or unauthorized"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "List updated"})
}

// DELETE /api/v1/me/lists/:list_id
func (h *ListHandler) DeleteList(c *echo.Context) error {
	var listUUID pgtype.UUID
	if err := listUUID.Scan(c.Param("list_id")); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid list ID"})
	}

	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	rowsAffected, err := h.DB.DeleteList(ctx, database.DeleteListParams{
		ListID: listUUID,
		UserID: userUUID,
	})
	if err != nil {
		c.Logger().Error("failed to delete list", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to delete list"})
	}
	if rowsAffected == 0 {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "List not found or unauthorized"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "List deleted"})
}

// POST /api/v1/me/lists/:list_id/games
func (h *ListHandler) AddGameToList(c *echo.Context) error {
	var listUUID pgtype.UUID
	if err := listUUID.Scan(c.Param("list_id")); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid list ID"})
	}

	var req models.AddGameToListRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	ctx := c.Request().Context()
	if !h.ownsList(ctx, listUUID, c.Get("user_id").(string)) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "List not found or unauthorized"})
	}

	if err := h.DB.AddGameToList(ctx, database.AddGameToListParams{
		ListID: listUUID,
		GameID: req.GameID,
	}); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Failed to add game to list"})
	}

	_ = h.DB.TouchListUpdatedAt(ctx, listUUID)
	return c.JSON(http.StatusOK, map[string]string{"message": "Game added to list"})
}

// DELETE /api/v1/me/lists/:list_id/games/:game_id
func (h *ListHandler) RemoveGameFromList(c *echo.Context) error {
	var listUUID pgtype.UUID
	if err := listUUID.Scan(c.Param("list_id")); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid list ID"})
	}

	gameID, err := strconv.ParseInt(c.Param("game_id"), 10, 64)
	if err != nil || gameID <= 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	ctx := c.Request().Context()
	if !h.ownsList(ctx, listUUID, c.Get("user_id").(string)) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "List not found or unauthorized"})
	}

	_, err = h.DB.RemoveGameFromList(ctx, database.RemoveGameFromListParams{
		ListID: listUUID,
		GameID: gameID,
	})
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to remove game from list"})
	}

	_ = h.DB.TouchListUpdatedAt(ctx, listUUID)
	return c.JSON(http.StatusOK, map[string]string{"message": "Game removed from list"})
}

// PUT /api/v1/me/lists/:list_id/games/reorder
func (h *ListHandler) ReorderListGames(c *echo.Context) error {
	var listUUID pgtype.UUID
	if err := listUUID.Scan(c.Param("list_id")); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid list ID"})
	}

	var req models.ReorderListGamesRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}

	ctx := c.Request().Context()
	if !h.ownsList(ctx, listUUID, c.Get("user_id").(string)) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "List not found or unauthorized"})
	}

	batchParams := make([]database.UpdateListGameOrderBatchParams, 0, len(req.GameIDs))
	for index, gameID := range req.GameIDs {
		batchParams = append(batchParams, database.UpdateListGameOrderBatchParams{
			ListID:     listUUID,
			GameID:     gameID,
			OrderIndex: int32(index),
		})
	}

	br := h.DB.UpdateListGameOrderBatch(ctx, batchParams)
	var batchErr error
	br.Exec(func(_ int, err error) {
		if err != nil && batchErr == nil {
			batchErr = err
		}
	})
	_ = br.Close()

	if batchErr != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to reorder games"})
	}

	_ = h.DB.TouchListUpdatedAt(ctx, listUUID)
	return c.JSON(http.StatusOK, map[string]string{"message": "List order updated"})
}

func (h *ListHandler) ownsList(ctx context.Context, listUUID pgtype.UUID, userIDString string) bool {
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		return false
	}
	listInfo, err := h.DB.GetListByID(ctx, listUUID)
	if err != nil {
		return false
	}
	return listInfo.UserID == userUUID
}

func (h *ListHandler) fetchUserLists(ctx context.Context, userUUID pgtype.UUID) ([]models.ListSummaryResult, error) {
	rows, err := h.DB.GetUserLists(ctx, userUUID)
	if err != nil {
		return nil, err
	}

	results := make([]models.ListSummaryResult, 0, len(rows))
	for _, r := range rows {
		results = append(results, models.ListSummaryResult{
			ID:          r.ID.String(),
			Title:       r.Title,
			Description: r.Description.String,
			GameCount:   r.GameCount,
			CreatedAt:   r.CreatedAt.Time,
			UpdatedAt:   r.UpdatedAt.Time,
		})
	}
	return results, nil
}

func (h *ListHandler) fetchUserListsWithGame(ctx context.Context, userUUID pgtype.UUID, gameID int64) ([]models.ListSummaryResult, error) {
	rows, err := h.DB.GetUserListsWithGame(ctx, database.GetUserListsWithGameParams{
		UserID: userUUID,
		GameID: gameID,
	})
	if err != nil {
		return nil, err
	}

	results := make([]models.ListSummaryResult, 0, len(rows))
	for _, r := range rows {
		results = append(results, models.ListSummaryResult{
			ID:           r.ID.String(),
			Title:        r.Title,
			Description:  r.Description.String,
			GameCount:    r.GameCount,
			CreatedAt:    r.CreatedAt.Time,
			UpdatedAt:    r.UpdatedAt.Time,
			ContainsGame: r.ContainsGame,
		})
	}
	return results, nil
}
