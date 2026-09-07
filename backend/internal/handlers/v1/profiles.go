package v1

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

type ProfileHandler struct {
	DB *database.Queries
}

// GET /api/v1/me
func (h *ProfileHandler) GetMyProfile(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	response, err := h.fetchUserStats(ctx, userUUID)
	if err != nil {
		c.Logger().Error("failed to fetch user stats", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load profile"})
	}

	return c.JSON(http.StatusOK, response)
}

// GET /api/v1/profile/:username
func (h *ProfileHandler) GetProfile(c *echo.Context) error {
	ctx := c.Request().Context()
	username := c.Param("username")
	user, err := h.DB.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user by username", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to find user"})
	}

	result, err := h.fetchUserStats(ctx, user.ID)
	if err != nil {
		c.Logger().Error("failed to fetch user stats", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load profile"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/me/library
func (h *ProfileHandler) GetMyLibrary(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	result, err := h.fetchLibrary(ctx, userUUID)
	if err != nil {
		c.Logger().Error("failed to fetch user library", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load library"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/profile/:username/library
func (h *ProfileHandler) GetLibrary(c *echo.Context) error {
	ctx := c.Request().Context()
	username := c.Param("username")
	user, err := h.DB.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user by username", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to find user"})
	}

	result, err := h.fetchLibrary(ctx, user.ID)
	if err != nil {
		c.Logger().Error("failed to fetch user library", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load library"})
	}

	return c.JSON(http.StatusOK, result)
}

func (h *ProfileHandler) fetchUserStats(ctx context.Context, userUUID pgtype.UUID) (models.UserStatsResult, error) {
	stats, err := h.DB.GetUserStats(ctx, userUUID)
	if err != nil {
		return models.UserStatsResult{}, err
	}

	var totalPlaytime float64
	if stats.TotalPlaytimeHours.Valid {
		rat := new(big.Rat)
		rat.SetInt(stats.TotalPlaytimeHours.Int)
		totalPlaytime, _ = rat.Float64()
	}

	var avatar *string
	if stats.AvatarUrl.Valid {
		avatar = &stats.AvatarUrl.String
	}

	response := models.UserStatsResult{
		Username:           stats.Username,
		AvatarURL:          avatar,
		Bio:                stats.Bio.String,
		TotalGames:         stats.TotalGames,
		PlayedGames:        stats.PlayedGames,
		BacklogGames:       stats.BacklogGames,
		PlayingGames:       stats.PlayingGames,
		TotalPlaytimeHours: totalPlaytime,
	}

	return response, nil
}

func (h *ProfileHandler) fetchLibrary(ctx context.Context, userUUID pgtype.UUID) ([]models.LibraryGameResult, error) {
	rows, err := h.DB.GetUserLibrary(ctx, userUUID)
	if err != nil {
		return []models.LibraryGameResult{}, err
	}

	library := make([]models.LibraryGameResult, 0, len(rows))
	for _, row := range rows {
		var coverURL string
		if row.CoverID.Valid {
			coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", row.CoverID.String)
		}

		var rating *int16
		if row.Rating.Valid {
			rating = &row.Rating.Int16
		}

		var playtime float64
		if row.Playtime.Valid {
			rat := new(big.Rat)
			rat.SetInt(row.Playtime.Int)
			playtime, _ = rat.Float64()
		}

		library = append(library, models.LibraryGameResult{
			GameID:    row.ID,
			Title:     row.Title,
			CoverURL:  coverURL,
			Status:    string(row.Status),
			Rating:    rating,
			Playtime:  playtime,
			UpdatedAt: row.UpdatedAt.Time,
		})
	}

	return library, nil
}
