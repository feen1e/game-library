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

// PATCH /api/v1/me/profile
func (h *ProfileHandler) UpdateProfile(c *echo.Context) error {
	var req UpdateProfileRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid JSON format"})
	}
	req.Bio = strings.TrimSpace(req.Bio)
	if err := c.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Bio can be at most 500 characters long"})
	}

	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	err := h.DB.UpdateUserBio(c.Request().Context(), database.UpdateUserBioParams{
		UserID: userUUID,
		Bio:    pgtype.Text{String: req.Bio, Valid: true},
	})
	if err != nil {
		c.Logger().Error("Failed to update bio", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to update profile"})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Profile updated successfully"})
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

// GET /api/v1/me/library?page=1&limit=48&status=playing&q=zelda&sort=title
func (h *ProfileHandler) GetMyLibrary(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	query, err := parseLibraryQuery(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	result, err := h.fetchLibrary(ctx, userUUID, query)
	if err != nil {
		c.Logger().Error("failed to fetch user library", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load library"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/profile/:username/library?page=1&limit=48&status=playing&q=zelda&sort=title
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

	query, err := parseLibraryQuery(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	result, err := h.fetchLibrary(ctx, user.ID, query)
	if err != nil {
		c.Logger().Error("failed to fetch user library", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load library"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/me/reviews?page=1&limit=20
func (h *ProfileHandler) GetMyReviews(c *echo.Context) error {
	limit, offset, err := parsePagination(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	result, err := h.fetchUserReviews(ctx, userUUID, limit, offset)
	if err != nil {
		c.Logger().Error("failed to fetch user reviews", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load reviews"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/profile/:username/reviews?page=1&limit=20
func (h *ProfileHandler) GetReviews(c *echo.Context) error {
	limit, offset, err := parsePagination(c)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
	}

	ctx := c.Request().Context()
	username := c.Param("username")
	user, err := h.DB.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user by username", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to find user"})
	}

	result, err := h.fetchUserReviews(ctx, user.ID, limit, offset)
	if err != nil {
		c.Logger().Error("failed to fetch user reviews", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load reviews"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/me/accounts
func (h *ProfileHandler) GetMyAuthInfo(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	if err := userUUID.Scan(userIDString); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Invalid user ID"})
	}

	authInfo, err := h.DB.GetUserAuthInfo(ctx, userUUID)
	if err != nil {
		c.Logger().Error("failed to fetch user auth info", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load account info"})
	}

	accounts, err := h.DB.GetUserLinkedProviders(ctx, userUUID)
	if err != nil {
		c.Logger().Error("failed to fetch linked providers", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load linked accounts"})
	}

	providers := make([]string, 0, len(accounts))
	for _, acc := range accounts {
		providers = append(providers, string(acc.Provider))
	}

	return c.JSON(http.StatusOK, models.AuthInfoResponse{
		Email:           authInfo.Email.String,
		HasPassword:     authInfo.HasPassword.Bool,
		LinkedProviders: providers,
	})
}

// GET /api/v1/me/library/recent
func (h *ProfileHandler) GetMyRecentLibrary(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	result, err := h.fetchRecentLibrary(ctx, userUUID)
	if err != nil {
		c.Logger().Error("failed to fetch recent user library", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load recent library"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/profile/:username/library/recent
func (h *ProfileHandler) GetRecentLibrary(c *echo.Context) error {
	ctx := c.Request().Context()
	username := c.Param("username")
	user, err := h.DB.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user by username", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to find user"})
	}

	result, err := h.fetchRecentLibrary(ctx, user.ID)
	if err != nil {
		c.Logger().Error("failed to fetch recent user library", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load recent library"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/me/lists/recent
func (h *ProfileHandler) GetMyRecentLists(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	result, err := h.fetchRecentLists(ctx, userUUID)
	if err != nil {
		c.Logger().Error("failed to fetch recent user lists", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load recent lists"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/profile/:username/lists/recent
func (h *ProfileHandler) GetRecentLists(c *echo.Context) error {
	ctx := c.Request().Context()
	username := c.Param("username")
	user, err := h.DB.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user by username", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to find user"})
	}

	result, err := h.fetchRecentLists(ctx, user.ID)
	if err != nil {
		c.Logger().Error("failed to fetch recent user lists", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load recent lists"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/me/reviews/recent
func (h *ProfileHandler) GetMyRecentReviews(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	result, err := h.fetchUserReviews(ctx, userUUID, 10, 0)
	if err != nil {
		c.Logger().Error("failed to fetch recent user reviews", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load recent reviews"})
	}

	return c.JSON(http.StatusOK, result)
}

// GET /api/v1/profile/:username/reviews/recent
func (h *ProfileHandler) GetRecentReviews(c *echo.Context) error {
	ctx := c.Request().Context()
	username := c.Param("username")
	user, err := h.DB.GetUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "user not found"})
	} else if err != nil {
		c.Logger().Error("failed to find user by username", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to find user"})
	}

	result, err := h.fetchUserReviews(ctx, user.ID, 10, 0)
	if err != nil {
		c.Logger().Error("failed to fetch recent user reviews", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "failed to load recent reviews"})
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
		if f8, err := stats.TotalPlaytimeHours.Float64Value(); err == nil {
			totalPlaytime = f8.Float64
		}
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
		BacklogGames:       stats.BacklogGames,
		PlayedGames:        stats.PlayedGames,
		PlayingGames:       stats.PlayingGames,
		CompletedGames:     stats.CompletedGames,
		RetiredGames:       stats.RetiredGames,
		ShelvedGames:       stats.ShelvedGames,
		DroppedGames:       stats.DroppedGames,
		WishlistGames:      stats.WishlistGames,
		TotalPlaytimeHours: totalPlaytime,
	}

	return response, nil
}

const (
	defaultLibraryPageSize int64 = 48
	maxLibrarySearchLength int   = 100
)

var librarySortOptions = map[string]bool{"updated": true, "title": true, "playtime": true, "rating": true}

var libraryStatuses = map[string]database.LogStatus{
	string(database.LogStatusBacklog):   database.LogStatusBacklog,
	string(database.LogStatusPlaying):   database.LogStatusPlaying,
	string(database.LogStatusPlayed):    database.LogStatusPlayed,
	string(database.LogStatusCompleted): database.LogStatusCompleted,
	string(database.LogStatusRetired):   database.LogStatusRetired,
	string(database.LogStatusShelved):   database.LogStatusShelved,
	string(database.LogStatusDropped):   database.LogStatusDropped,
	string(database.LogStatusWishlist):  database.LogStatusWishlist,
}

type libraryQuery struct {
	limit  int32
	offset int32
	status database.NullLogStatus
	search pgtype.Text
	sort   string
}

// escapeLike escapes the wildcard characters of a LIKE pattern
func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func parseLibraryQuery(c *echo.Context) (libraryQuery, error) {
	query := libraryQuery{sort: "updated"}

	limit, offset, err := parsePaginationWithDefault(c, defaultLibraryPageSize)
	if err != nil {
		return query, err
	}
	query.limit, query.offset = limit, offset

	if rawStatus := strings.TrimSpace(c.QueryParam("status")); rawStatus != "" && rawStatus != "all" {
		status, ok := libraryStatuses[rawStatus]
		if !ok {
			return query, errors.New("invalid status")
		}
		query.status = database.NullLogStatus{LogStatus: status, Valid: true}
	}

	if search := strings.TrimSpace(c.QueryParam("q")); search != "" {
		if len([]rune(search)) > maxLibrarySearchLength {
			return query, fmt.Errorf("search query can be at most %d characters long", maxLibrarySearchLength)
		}
		query.search = pgtype.Text{String: escapeLike(search), Valid: true}
	}

	if rawSort := strings.TrimSpace(c.QueryParam("sort")); rawSort != "" {
		if !librarySortOptions[rawSort] {
			return query, errors.New("sort must be one of: updated, title, playtime, rating")
		}
		query.sort = rawSort
	}

	return query, nil
}

func (h *ProfileHandler) fetchLibrary(ctx context.Context, userUUID pgtype.UUID, query libraryQuery) (models.LibraryPageResult, error) {
	countRows, err := h.DB.GetUserLibraryCounts(ctx, database.GetUserLibraryCountsParams{
		UserID: userUUID,
		Search: query.search,
	})
	if err != nil {
		return models.LibraryPageResult{}, err
	}

	counts := map[string]int32{"all": 0}
	for status := range libraryStatuses {
		counts[status] = 0
	}
	for _, row := range countRows {
		counts[string(row.Status)] = row.GameCount
		counts["all"] += row.GameCount
	}

	total := counts["all"]
	if query.status.Valid {
		total = counts[string(query.status.LogStatus)]
	}

	result := models.LibraryPageResult{
		Games:  []models.LibraryGameResult{},
		Total:  total,
		Counts: counts,
	}
	if query.offset >= total {
		return result, nil
	}

	rows, err := h.DB.GetUserLibraryPage(ctx, database.GetUserLibraryPageParams{
		UserID:     userUUID,
		Status:     query.status,
		Search:     query.search,
		Sort:       query.sort,
		PageLimit:  query.limit,
		PageOffset: query.offset,
	})
	if err != nil {
		return models.LibraryPageResult{}, err
	}

	result.Games = make([]models.LibraryGameResult, 0, len(rows))
	for _, row := range rows {
		result.Games = append(result.Games, toLibraryGameResult(
			row.ID, row.Title, row.CoverID, row.Status, row.Rating, row.Playtime, row.UpdatedAt,
		))
	}

	return result, nil
}

func toLibraryGameResult(
	gameID int64,
	title string,
	coverID pgtype.Text,
	status database.LogStatus,
	rating pgtype.Int2,
	playtime pgtype.Numeric,
	updatedAt pgtype.Timestamptz,
) models.LibraryGameResult {
	var coverURL string
	if coverID.Valid {
		coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", coverID.String)
	}

	var ratingValue *int16
	if rating.Valid {
		r := rating.Int16
		ratingValue = &r
	}

	var hours float64
	if playtime.Valid {
		if f8, err := playtime.Float64Value(); err == nil {
			hours = f8.Float64
		}
	}

	return models.LibraryGameResult{
		GameID:    gameID,
		Title:     title,
		CoverURL:  coverURL,
		Status:    string(status),
		Rating:    ratingValue,
		Playtime:  hours,
		UpdatedAt: updatedAt.Time,
	}
}

func (h *ProfileHandler) fetchRecentLibrary(ctx context.Context, userUUID pgtype.UUID) ([]models.LibraryGameResult, error) {
	rows, err := h.DB.GetUserRecentLibrary(ctx, userUUID)
	if err != nil {
		return []models.LibraryGameResult{}, err
	}

	library := make([]models.LibraryGameResult, 0, len(rows))
	for _, row := range rows {
		library = append(library, toLibraryGameResult(
			row.ID, row.Title, row.CoverID, row.Status, row.Rating, row.Playtime, row.UpdatedAt,
		))
	}

	return library, nil
}

func (h *ProfileHandler) fetchRecentLists(ctx context.Context, userUUID pgtype.UUID) ([]models.UserListResult, error) {
	rows, err := h.DB.GetUserRecentLists(ctx, userUUID)
	if err != nil {
		return []models.UserListResult{}, err
	}

	lists := make([]models.UserListResult, 0, len(rows))
	for _, row := range rows {
		lists = append(lists, models.UserListResult{
			ID:          row.ID.String(),
			Title:       row.Title,
			Description: row.Description.String,
			GameCount:   row.GameCount,
			CreatedAt:   row.CreatedAt.Time,
			UpdatedAt:   row.UpdatedAt.Time,
		})
	}

	return lists, nil
}

func (h *ProfileHandler) fetchUserReviews(ctx context.Context, userUUID pgtype.UUID, limit int32, offset int32) ([]models.UserReviewResult, error) {
	rows, err := h.DB.GetUserReviews(ctx, database.GetUserReviewsParams{
		UserID:       userUUID,
		ReviewLimit:  limit,
		ReviewOffset: offset,
	})
	if err != nil {
		return []models.UserReviewResult{}, err
	}

	reviews := make([]models.UserReviewResult, 0, len(rows))
	for _, row := range rows {
		var coverURL string
		if row.CoverID.Valid && row.CoverID.String != "" {
			coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", row.CoverID.String)
		}

		var rating *int16
		if row.Rating.Valid {
			rating = &row.Rating.Int16
		}

		reviews = append(reviews, models.UserReviewResult{
			GameID:          row.GameID,
			GameTitle:       row.GameTitle,
			CoverURL:        coverURL,
			Rating:          rating,
			Review:          row.Review.String,
			ContainsSpoiler: row.ContainsSpoiler,
			UpdatedAt:       row.UpdatedAt.Time,
		})
	}

	return reviews, nil
}

func parsePagination(c *echo.Context) (int32, int32, error) {
	return parsePaginationWithDefault(c, 20)
}

// parsePaginationWithDefault reads the page and limit query parameters and returns the limit and offset
func parsePaginationWithDefault(c *echo.Context, defaultLimit int64) (int32, int32, error) {
	limit := defaultLimit
	if rawLimit := strings.TrimSpace(c.QueryParam("limit")); rawLimit != "" {
		parsed, err := strconv.ParseInt(rawLimit, 10, 32)
		if err != nil || parsed <= 0 {
			return 0, 0, errors.New("limit must be a positive number")
		}
		limit = min(100, parsed)
	}

	var page int64 = 1
	if rawPage := strings.TrimSpace(c.QueryParam("page")); rawPage != "" {
		parsed, err := strconv.ParseInt(rawPage, 10, 32)
		if err != nil || parsed <= 0 {
			return 0, 0, errors.New("page must be a positive number")
		}
		page = parsed
	}

	offset := (page - 1) * limit
	return int32(limit), int32(offset), nil
}
