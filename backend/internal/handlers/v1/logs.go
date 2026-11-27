package v1

import (
	"net/http"
	"strconv"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

type LogHandler struct {
	DB *database.Queries
}

// POST /api/v1/me/logs
func (h *LogHandler) UpsertLog(c *echo.Context) error {
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		c.Logger().Error("Failed to parse user UUID from context", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	var req CreateLogRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON payload"})
	}
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}

	ctx := c.Request().Context()
	gameExists, _ := h.DB.GameExists(ctx, req.GameID)
	if !gameExists {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "Game with provided ID not found"})
	}

	var rating pgtype.Int2
	if req.Rating != nil {
		rating = pgtype.Int2{Int16: *req.Rating, Valid: true}
	}

	var review pgtype.Text
	if req.Review != nil {
		review = pgtype.Text{String: *req.Review, Valid: true}
	}

	var playtime pgtype.Numeric
	if req.Playtime != nil {
		if err := playtime.Scan(*req.Playtime); err != nil || !playtime.Valid {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Playtime must be a number of hours"})
		}
		if hours, err := playtime.Float64Value(); err != nil || hours.Float64 < 0 {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Playtime cannot be negative"})
		}
	}

	logEntry, err := h.DB.UpsertUserLog(ctx, database.UpsertUserLogParams{
		UserID:          userUUID,
		GameID:          req.GameID,
		Status:          database.LogStatus(req.Status),
		Rating:          rating,
		Review:          review,
		Playtime:        playtime,
		ContainsSpoiler: req.ContainsSpoiler,
	})

	if err != nil {
		c.Logger().Error("Database error during upsert", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to save game log"})
	}

	return c.JSON(http.StatusOK, logEntry)
}

// DELETE /api/v1/me/logs/:game_id
func (h *LogHandler) DeleteLog(c *echo.Context) error {
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		c.Logger().Error("Failed to parse user UUID from context", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	gameIDString := c.Param("game_id")
	gameID, err := strconv.ParseInt(gameIDString, 10, 64)
	if err != nil || gameID < 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	ctx := c.Request().Context()
	exists, err := h.DB.LogExists(ctx, database.LogExistsParams{
		UserID: userUUID,
		GameID: gameID,
	})
	if err != nil {
		c.Logger().Error("Failed to check if log exists", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to delete log"})
	}
	if !exists {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "Log not found"})
	}

	err = h.DB.DeleteUserLog(ctx, database.DeleteUserLogParams{
		UserID: userUUID,
		GameID: gameID,
	})

	if err != nil {
		c.Logger().Error("Failed to delete user log", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to delete log"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Log deleted successfully"})
}

func (h *LogHandler) GetLog(c *echo.Context) error {
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		c.Logger().Error("Failed to parse user UUID from context", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	gameIDString := c.Param("game_id")
	gameID, err := strconv.ParseInt(gameIDString, 10, 64)
	if err != nil || gameID < 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	ctx := c.Request().Context()
	log, err := h.DB.GetUserLogForGame(ctx, database.GetUserLogForGameParams{
		UserID: userUUID,
		GameID: gameID,
	})

	if err != nil {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "Log not found"})
	}
	return c.JSON(http.StatusOK, log)
}
