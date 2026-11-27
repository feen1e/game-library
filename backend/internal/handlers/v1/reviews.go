package v1

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

const foreignKeyViolation = "23503"

type ReviewHandler struct {
	DB *database.Queries
}

// GET /api/v1/games/:game_id/ratings
func (h *ReviewHandler) GetGameRatings(c *echo.Context) error {
	gameID, err := strconv.ParseInt(c.Param("game_id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	ctx := c.Request().Context()
	rows, err := h.DB.GetGameRatingDistribution(ctx, gameID)
	if err != nil {
		c.Logger().Error("Failed to get game rating distribution", "error", err, "game_id", gameID)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to fetch ratings"})
	}

	response := models.RatingDistributionResult{
		RatingCounts: make(map[int16]int64),
	}

	var totalScore int64
	for _, r := range rows {
		if r.Rating.Valid {
			ratingValue := r.Rating.Int16
			response.RatingCounts[ratingValue] = r.Count
			response.TotalRatings += int(r.Count)
			totalScore += int64(ratingValue) * r.Count
		}
	}

	if response.TotalRatings > 0 {
		avg := float64(totalScore) / float64(response.TotalRatings)
		response.AverageRating = math.Round(avg*10) / 10
	}

	return c.JSON(http.StatusOK, response)
}

// GET /api/v1/games/:game_id/reviews?sort={kudos|time}&page=1&limit=20&rating=[1,10]
func (h *ReviewHandler) GetGameReviews(c *echo.Context) error {
	gameID, err := strconv.ParseInt(c.Param("game_id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	page, err := strconv.Atoi(c.QueryParam("page"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid \"page\" value"})
	}
	if page < 1 {
		page = 1
	}

	limit, err := strconv.Atoi(c.QueryParam("limit"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid \"limit\" value"})
	}
	limit = max(20, min(limit, 50))
	offset := int32((page - 1) * limit)

	var ratingFilter pgtype.Int2
	if filterString := c.QueryParam("rating"); filterString != "" {
		if value, err := strconv.ParseInt(filterString, 10, 16); err == nil {
			ratingFilter = pgtype.Int2{Int16: int16(value), Valid: true}
		} else {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid \"rating\" value"})
		}
	}

	var currentUserUUID pgtype.UUID
	if userIDString, ok := c.Get("user_id").(string); ok && userIDString != "" {
		if err := currentUserUUID.Scan(userIDString); err != nil {
			c.Logger().Error("Failed to parse user UUID from context", "error", err)
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
		}
	}

	ctx := c.Request().Context()
	sortMode := c.QueryParam("sort")
	if sortMode != "kudos" && sortMode != "time" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid \"sort\" value"})
	}

	reviewRows := []models.SingleReview{}
	var fetchError error

	if sortMode == "kudos" {
		rows, err := h.DB.GetReviewsByKudos(ctx, database.GetReviewsByKudosParams{
			CurrentUserID: currentUserUUID,
			GameID:        gameID,
			RatingFilter:  ratingFilter,
			ReviewLimit:   int32(limit),
			ReviewOffset:  offset,
		})

		fetchError = err
		for _, r := range rows {
			reviewRows = append(reviewRows, mapReviewByKudosRow(r))
		}
	} else {
		rows, err := h.DB.GetReviewsByTime(ctx, database.GetReviewsByTimeParams{
			CurrentUserID: currentUserUUID,
			GameID:        gameID,
			RatingFilter:  ratingFilter,
			ReviewLimit:   int32(limit),
			ReviewOffset:  offset,
		})

		fetchError = err
		for _, r := range rows {
			reviewRows = append(reviewRows, mapReviewByTimeRow(r))
		}
	}

	if fetchError != nil {
		c.Logger().Error("Failed to fetch reviews", "error", fetchError, "game_id", gameID)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to fetch reviews"})
	}

	if reviewRows == nil {
		reviewRows = []models.SingleReview{}
	}

	return c.JSON(http.StatusOK, reviewRows)
}

// POST /api/v1/me/kudos/game/:review_game_id/review/:review_user_id
func (h *ReviewHandler) GiveKudos(c *echo.Context) error {
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		c.Logger().Error("Failed to parse user UUID from context", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	reviewGameID, err := strconv.ParseInt(c.Param("review_game_id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	var reviewUserUUID pgtype.UUID
	reviewUserIDString := c.Param("review_user_id")
	if err := reviewUserUUID.Scan(reviewUserIDString); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid review poster's user id"})
	}

	ctx := c.Request().Context()
	err = h.DB.AddKudosToReview(ctx, database.AddKudosToReviewParams{
		UserID:       userUUID,
		ReviewGameID: reviewGameID,
		ReviewUserID: reviewUserUUID,
	})

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "Review not found"})
	}
	if err != nil {
		c.Logger().Error("Failed to add kudos to review", "error", err, "review_game_id", reviewGameID, "review_user_id", reviewUserIDString)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to give kudos to the review"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Kudos given successfully"})
}

// DELETE /api/v1/me/kudos/game/:review_game_id/review/:review_user_id
func (h *ReviewHandler) RemoveKudos(c *echo.Context) error {
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		c.Logger().Error("Failed to parse user UUID from context", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	reviewGameID, err := strconv.ParseInt(c.Param("review_game_id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	var reviewUserUUID pgtype.UUID
	reviewUserIDString := c.Param("review_user_id")
	if err := reviewUserUUID.Scan(reviewUserIDString); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid review poster's user id"})
	}

	ctx := c.Request().Context()
	err = h.DB.RemoveKudosFromReview(ctx, database.RemoveKudosFromReviewParams{
		UserID:       userUUID,
		ReviewGameID: reviewGameID,
		ReviewUserID: reviewUserUUID,
	})

	if err != nil {
		c.Logger().Error("Failed to remove kudos from review", "error", err, "review_game_id", reviewGameID, "review_user_id", reviewUserIDString)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to remove kudos from the review"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Kudos removed successfully"})
}

func mapReviewByKudosRow(r database.GetReviewsByKudosRow) models.SingleReview {
	var avatar *string
	if r.AvatarUrl.Valid {
		avatar = &r.AvatarUrl.String
	}
	var rating *int16
	if r.Rating.Valid {
		rating = &r.Rating.Int16
	}
	return models.SingleReview{
		UserID:          r.UserID.String(),
		Username:        r.Username,
		AvatarURL:       avatar,
		Rating:          rating,
		Review:          r.Review.String,
		ContainsSpoiler: r.ContainsSpoiler,
		KudosCount:      r.KudosCount,
		HasKudos:        r.HasKudos,
		UpdatedAt:       r.UpdatedAt.Time.Format("2006-01-02"),
	}
}

func mapReviewByTimeRow(r database.GetReviewsByTimeRow) models.SingleReview {
	var avatar *string
	if r.AvatarUrl.Valid {
		avatar = &r.AvatarUrl.String
	}
	var rating *int16
	if r.Rating.Valid {
		rating = &r.Rating.Int16
	}
	return models.SingleReview{
		UserID:          r.UserID.String(),
		Username:        r.Username,
		AvatarURL:       avatar,
		Rating:          rating,
		Review:          r.Review.String,
		ContainsSpoiler: r.ContainsSpoiler,
		KudosCount:      r.KudosCount,
		HasKudos:        r.HasKudos,
		UpdatedAt:       r.UpdatedAt.Time.Format("2006-01-02"),
	}
}

// endpoints for homepage

// GET /api/v1/reviews/popular
func (h *ReviewHandler) GetPopularReviews(c *echo.Context) error {
	ctx := c.Request().Context()

	var viewerUUID pgtype.UUID
	if userIDString := c.Get("user_id"); userIDString != nil {
		if userIDString, ok := userIDString.(string); ok {
			_ = viewerUUID.Scan(userIDString)
		}
	}

	rows, err := h.DB.GetPopularReviews(ctx, database.GetPopularReviewsParams{
		CurrentUserID: viewerUUID,
		ReviewLimit:   10,
	})
	if err != nil {
		c.Logger().Error("failed to fetch popular reviews", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load popular reviews"})
	}

	reviews := make([]models.PopularReviewResult, 0, len(rows))
	for _, row := range rows {
		var avatar *string
		if row.AvatarUrl.Valid {
			avatar = &row.AvatarUrl.String
		}

		var coverURL string
		if row.CoverID.Valid && row.CoverID.String != "" {
			coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", row.CoverID.String)
		}

		var rating *int16
		if row.Rating.Valid {
			rating = &row.Rating.Int16
		}

		reviews = append(reviews, models.PopularReviewResult{
			UserID:          row.UserID.String(),
			Username:        row.Username,
			AvatarURL:       avatar,
			GameID:          row.GameID,
			GameTitle:       row.GameTitle,
			CoverURL:        coverURL,
			Rating:          rating,
			Review:          row.Review.String,
			ContainsSpoiler: row.ContainsSpoiler,
			KudosCount:      row.KudosCount,
			HasKudos:        row.HasKudos,
			UpdatedAt:       row.UpdatedAt.Time,
		})
	}

	return c.JSON(http.StatusOK, reviews)
}
