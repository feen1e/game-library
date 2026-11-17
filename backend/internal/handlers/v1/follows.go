package v1

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

const maxFeedPreviewGames = 10

type FollowsHandler struct {
	DB *database.Queries
}

type rawFeedGame struct {
	GameID  int64  `json:"game_id"`
	Title   string `json:"title"`
	CoverID string `json:"cover_id"`
	Rating  *int16 `json:"rating"`
}

// POST /api/v1/profile/:username/follow
func (h *FollowsHandler) FollowUser(c *echo.Context) error {
	ctx := c.Request().Context()
	followerIDString := c.Get("user_id").(string)
	var followerUUID pgtype.UUID
	_ = followerUUID.Scan(followerIDString)

	targetUsername := c.Param("username")
	targetUser, err := h.DB.GetUserByUsername(ctx, targetUsername)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user to follow", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to follow user"})
	}

	if followerUUID == targetUser.ID {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "you cannot follow yourself"})
	}

	err = h.DB.FollowUser(ctx, database.FollowUserParams{
		FollowerID:  followerUUID,
		FollowingID: targetUser.ID,
	})
	if err != nil {
		c.Logger().Error("failed to follow user", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to follow user"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "followed user"})
}

// DELETE /api/v1/profile/:username/follow
func (h *FollowsHandler) UnfollowUser(c *echo.Context) error {
	ctx := c.Request().Context()
	followerIDString := c.Get("user_id").(string)
	var followerUUID pgtype.UUID
	_ = followerUUID.Scan(followerIDString)

	targetUsername := c.Param("username")
	targetUser, err := h.DB.GetUserByUsername(ctx, targetUsername)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user to unfollow", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to unfollow user"})
	}

	_, err = h.DB.UnfollowUser(ctx, database.UnfollowUserParams{
		FollowerID:  followerUUID,
		FollowingID: targetUser.ID,
	})
	if err != nil {
		c.Logger().Error("failed to unfollow user", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to unfollow user"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "unfollowed user"})
}

// GET /api/v1/me/follow-stats
func (h *FollowsHandler) GetMyFollowStats(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	counts, err := h.DB.GetFollowCounts(ctx, userUUID)
	if err != nil {
		c.Logger().Error("failed to get follow counts", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load follow stats"})
	}

	return c.JSON(http.StatusOK, models.FollowStatsResult{
		FollowersCount: counts.FollowersCount,
		FollowingCount: counts.FollowingCount,
		IsFollowing:    false,
	})
}

// GET /api/v1/profile/:username/follow-stats
func (h *FollowsHandler) GetFollowStats(c *echo.Context) error {
	ctx := c.Request().Context()
	// the endpoint is available to guests, so the viewer may be missing
	viewerIDString, _ := c.Get("user_id").(string)
	var viewerUUID pgtype.UUID
	if viewerIDString != "" {
		_ = viewerUUID.Scan(viewerIDString)
	}

	targetUsername := c.Param("username")
	targetUser, err := h.DB.GetUserByUsername(ctx, targetUsername)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load follow stats"})
	}

	counts, err := h.DB.GetFollowCounts(ctx, targetUser.ID)
	if err != nil {
		c.Logger().Error("failed to get follow counts", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load follow stats"})
	}

	var isFollowing bool
	if viewerUUID.Valid && viewerUUID != targetUser.ID {
		isFollowing, err = h.DB.IsFollowing(ctx, database.IsFollowingParams{
			FollowerID:  viewerUUID,
			FollowingID: targetUser.ID,
		})
		if err != nil {
			c.Logger().Error("failed to check following status", "error", err)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load follow stats"})
		}
	}

	return c.JSON(http.StatusOK, models.FollowStatsResult{
		FollowersCount: counts.FollowersCount,
		FollowingCount: counts.FollowingCount,
		IsFollowing:    isFollowing,
	})
}

// GET /api/v1/me/followers?page=1&limit=20
func (h *FollowsHandler) GetMyFollowers(c *echo.Context) error {
	limit, offset, err := parsePagination(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	result, err := h.fetchFollowers(ctx, userUUID, limit, offset)
	if err != nil {
		c.Logger().Error("failed to fetch followers", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load followers"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/profile/:username/followers?page=1&limit=20
func (h *FollowsHandler) GetFollowers(c *echo.Context) error {
	limit, offset, err := parsePagination(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	ctx := c.Request().Context()
	targetUser, err := h.DB.GetUserByUsername(ctx, c.Param("username"))
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to find user"})
	}

	result, err := h.fetchFollowers(ctx, targetUser.ID, limit, offset)
	if err != nil {
		c.Logger().Error("failed to fetch followers", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load followers"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/me/following?page=1&limit=20
func (h *FollowsHandler) GetMyFollowing(c *echo.Context) error {
	limit, offset, err := parsePagination(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	result, err := h.fetchFollowing(ctx, userUUID, limit, offset)
	if err != nil {
		c.Logger().Error("failed to fetch following", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load following"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/profile/:username/following?page=1&limit=20
func (h *FollowsHandler) GetFollowing(c *echo.Context) error {
	limit, offset, err := parsePagination(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	ctx := c.Request().Context()
	targetUser, err := h.DB.GetUserByUsername(ctx, c.Param("username"))
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to find user"})
	}

	result, err := h.fetchFollowing(ctx, targetUser.ID, limit, offset)
	if err != nil {
		c.Logger().Error("failed to fetch following", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load following"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/me/feed/recent
func (h *FollowsHandler) GetMyRecentFeed(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	feed, err := h.fetchFeed(ctx, userUUID, 10, 0)
	if err != nil {
		c.Logger().Error("failed to fetch recent feed", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load recent feed"})
	}

	return c.JSON(http.StatusOK, feed)
}

// GET /api/v1/me/feed?page=1&limit=20
func (h *FollowsHandler) GetMyFeed(c *echo.Context) error {
	limit, offset, err := parsePagination(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	feed, err := h.fetchFeed(ctx, userUUID, limit, offset)
	if err != nil {
		c.Logger().Error("failed to fetch feed", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load feed"})
	}

	return c.JSON(http.StatusOK, feed)
}

func (h *FollowsHandler) fetchFollowers(ctx context.Context, userUUID pgtype.UUID, limit int32, offset int32) ([]models.FollowUserItem, error) {
	rows, err := h.DB.GetUserFollowers(ctx, database.GetUserFollowersParams{
		UserID:       userUUID,
		FollowLimit:  limit,
		FollowOffset: offset,
	})
	if err != nil {
		return []models.FollowUserItem{}, err
	}

	result := make([]models.FollowUserItem, 0, len(rows))
	for _, row := range rows {
		var avatar *string
		if row.AvatarUrl.Valid {
			avatar = &row.AvatarUrl.String
		}
		result = append(result, models.FollowUserItem{
			Username:   row.Username,
			AvatarURL:  avatar,
			Bio:        row.Bio.String,
			FollowedAt: row.FollowedAt.Time,
		})
	}

	return result, nil
}

func (h *FollowsHandler) fetchFollowing(ctx context.Context, userUUID pgtype.UUID, limit int32, offset int32) ([]models.FollowUserItem, error) {
	rows, err := h.DB.GetUserFollowing(ctx, database.GetUserFollowingParams{
		UserID:       userUUID,
		FollowLimit:  limit,
		FollowOffset: offset,
	})
	if err != nil {
		return []models.FollowUserItem{}, err
	}

	result := make([]models.FollowUserItem, 0, len(rows))
	for _, row := range rows {
		var avatar *string
		if row.AvatarUrl.Valid {
			avatar = &row.AvatarUrl.String
		}
		result = append(result, models.FollowUserItem{
			Username:   row.Username,
			AvatarURL:  avatar,
			Bio:        row.Bio.String,
			FollowedAt: row.FollowedAt.Time,
		})
	}

	return result, nil
}

func (h *FollowsHandler) fetchFeed(ctx context.Context, followerUUID pgtype.UUID, limit int32, offset int32) ([]models.FeedItemResult, error) {
	rows, err := h.DB.GetFollowingFeed(ctx, database.GetFollowingFeedParams{
		UserID:     followerUUID,
		FeedLimit:  limit,
		FeedOffset: offset,
	})
	if err != nil {
		return []models.FeedItemResult{}, err
	}

	feed := make([]models.FeedItemResult, 0, len(rows))
	for _, row := range rows {
		var avatar *string
		if row.AvatarUrl.Valid {
			avatar = &row.AvatarUrl.String
		}

		var rawGames []rawFeedGame
		_ = json.Unmarshal(row.GamesJson, &rawGames)

		// Cap the preview slice to at most 10 games
		previewCount := min(len(rawGames), maxFeedPreviewGames)
		games := make([]models.FeedGameItem, 0, previewCount)
		for i := range previewCount {
			rg := rawGames[i]
			var coverURL string
			if rg.CoverID != "" {
				coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", rg.CoverID)
			}
			games = append(games, models.FeedGameItem{
				GameID:   rg.GameID,
				Title:    rg.Title,
				CoverURL: coverURL,
				Rating:   rg.Rating,
			})
		}

		eventType := "library"
		if row.IsReview {
			eventType = "review"
		}

		var topLevelRating *int16
		if row.GameCount == 1 && row.Rating > 0 {
			r := row.Rating
			topLevelRating = &r
		}

		feed = append(feed, models.FeedItemResult{
			EventType:       eventType,
			Username:        row.Username,
			AvatarURL:       avatar,
			Status:          string(row.Status),
			GameCount:       row.GameCount,
			Games:           games,
			Rating:          topLevelRating,
			Review:          row.Review,
			ContainsSpoiler: row.ContainsSpoiler,
			UpdatedAt:       row.UpdatedAt.Time,
		})
	}

	return feed, nil
}
