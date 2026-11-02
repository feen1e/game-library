package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/igdb"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
)

type GameHandler struct {
	DB          *database.Queries
	RedisClient *redis.Client
	IGDB        *igdb.Client
}

// GET /api/v1/games/search?q=game-name&limit=20&page=1
func (h *GameHandler) Search(c *echo.Context) error {
	searchQuery := c.QueryParam("q")
	if strings.TrimSpace(searchQuery) == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Search query cannot be empty"})
	}
	searchQuery = strings.ReplaceAll(searchQuery, `"`, `\"`)

	var limit uint64 = 20
	if searchLimit := strings.TrimSpace(c.QueryParam("limit")); searchLimit != "" {
		convLimit, err := strconv.ParseUint(searchLimit, 10, 64)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Limit must be a number"})
		}
		limit = max(20, min(100, convLimit))
	}
	var page uint64 = 1
	if searchPage := strings.TrimSpace(c.QueryParam("page")); searchPage != "" {
		convPage, err := strconv.ParseUint(searchPage, 10, 64)
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Page must be a number"})
		}
		page = max(1, convPage)
	}

	// game_type: 0 = Main game, 8 = Remake, 9 = Remaster, 10 = Expanded game
	// version_parent = null on Main games to filter out gold/ultimate/etc editions
	igdbQuery := fmt.Sprintf(`
		search "%s";
		fields id, name, cover.image_id, first_release_date, external_games.external_game_source, external_games.uid;
		where cover != null & ((game_type = 0 & version_parent = null) | game_type = (8, 9, 10));;
		limit %d;
		offset %d;
	`, searchQuery, limit, limit*(page-1))

	ctx := c.Request().Context()

	rawJson, err := h.IGDB.Post(ctx, "games", igdbQuery)
	if err != nil {
		c.Logger().Error("IGDB search failed", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to search games"})
	}

	var igdbGames []models.IGDBGame
	if err := json.Unmarshal(rawJson, &igdbGames); err != nil {
		c.Logger().Error("Failed to parse IGDB response", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to parse game data"})
	}

	results := make([]models.GameSearchResult, 0, len(igdbGames))
	for _, game := range igdbGames {
		var year int
		var releaseDate *string
		if game.FirstReleaseDate > 0 {
			releaseTime := time.Unix(game.FirstReleaseDate, 0).UTC()
			year = releaseTime.Year()
			formattedDate := releaseTime.Format("2006-01-02")
			releaseDate = &formattedDate
		}

		coverUrl := fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", game.Cover.ImageID)

		results = append(results, models.GameSearchResult{
			ID:          game.ID,
			Title:       game.Name,
			CoverURL:    coverUrl,
			ReleaseDate: releaseDate,
			Year:        year,
		})
	}

	go func(games []models.IGDBGame) {
		bgCtx := context.Background()
		for _, g := range games {
			var coverID string
			if g.Cover.ImageID != "" {
				coverID = g.Cover.ImageID
			}

			var steamAppID pgtype.Int8
			for _, ext := range g.ExternalGames {
				if ext.GameSource == 1 {
					if parsedID, err := strconv.ParseInt(ext.UID, 10, 64); err == nil {
						steamAppID = pgtype.Int8{
							Int64: parsedID,
							Valid: true,
						}
					}
					break
				}
			}

			err := h.DB.UpsertGame(bgCtx, database.UpsertGameParams{
				ID:    g.ID,
				Title: g.Name,
				CoverID: pgtype.Text{
					String: coverID,
					Valid:  coverID != "",
				},
				SteamAppID: steamAppID,
			})

			if err != nil {
				c.Logger().Warn("Failed to background upsert game", "game_id", g.ID, "error", err)
			}
		}
	}(igdbGames)

	return c.JSON(http.StatusOK, results)
}

// GET /api/v1/games/:game_id
func (h *GameHandler) GetDetails(c *echo.Context) error {
	paramID := c.Param("game_id")

	gameID, err := strconv.ParseInt(paramID, 10, 64)
	if err != nil || gameID < 0 {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "Invalid game ID"})
	}

	ctx := c.Request().Context()
	redisKey := fmt.Sprintf("game:details:%d", gameID)

	cachedData, err := h.RedisClient.Get(ctx, redisKey).Result()
	if err == nil || cachedData != "" {
		c.Response().Header().Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		return c.String(http.StatusOK, cachedData)
	}

	igdbQuery := fmt.Sprintf(`
		fields id, name, summary, storyline, first_release_date, cover.image_id, genres.name, platforms.name, screenshots.image_id, involved_companies.company.name, involved_companies.developer, involved_companies.publisher;
		where id = %d;
		limit 1;
	`, gameID)

	rawJSON, err := h.IGDB.Post(ctx, "games", igdbQuery)
	if err != nil {
		c.Logger().Error("Failed to fetch game details from IGDB", "game_id", gameID, "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to fetch game details"})
	}

	var igdbResults []models.IGDBGameDetails
	if err := json.Unmarshal(rawJSON, &igdbResults); err != nil || len(igdbResults) == 0 {
		return c.JSON(http.StatusNotFound, map[string]string{"error": "Game not found"})
	}

	rawGame := igdbResults[0]

	var coverURL string
	if rawGame.Cover.ImageID != "" {
		coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_1080p/%s.jpg", rawGame.Cover.ImageID)
	}

	screenshots := make([]string, 0, len(rawGame.Screenshots))
	for _, screenshot := range rawGame.Screenshots {
		if screenshot.ImageID != "" {
			screenshots = append(screenshots, fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_1080p/%s.jpg", screenshot.ImageID))
		}
	}

	genres := make([]string, 0, len(rawGame.Genres))
	for _, genre := range rawGame.Genres {
		genres = append(genres, genre.Name)
	}

	platforms := make([]string, 0, len(rawGame.Platforms))
	for _, platform := range rawGame.Platforms {
		platforms = append(platforms, platform.Name)
	}

	developers := make([]string, 0)
	publishers := make([]string, 0)
	for _, ic := range rawGame.InvolvedCompanies {
		companyName := strings.TrimSpace(ic.Company.Name)
		if companyName == "" {
			continue
		}
		if ic.Developer && !slices.Contains(developers, companyName) {
			developers = append(developers, companyName)
		}
		if ic.Publisher && !slices.Contains(publishers, companyName) {
			publishers = append(publishers, companyName)
		}
	}

	var releaseDate *string
	if rawGame.FirstReleaseDate > 0 {
		formattedDate := time.Unix(rawGame.FirstReleaseDate, 0).UTC().Format("2006-01-02")
		releaseDate = &formattedDate
	}

	var rating *float64

	avgRating, err := h.DB.GetAverageRatingForGame(ctx, gameID)
	if err != nil {
		c.Logger().Error("Failed to fetch average rating", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	// Check if the database returned a real number or NULL
	if avgRating > 0 {
		rating = &avgRating
	} else {
		rating = nil
	}

	response := models.GameDetailsResult{
		ID:          gameID,
		Title:       rawGame.Name,
		Summary:     rawGame.Summary,
		Storyline:   rawGame.Storyline,
		CoverURL:    coverURL,
		ReleaseDate: releaseDate,
		Rating:      rating,
		Genres:      genres,
		Platforms:   platforms,
		Developers:  developers,
		Publishers:  publishers,
		Screenshots: screenshots,
	}

	if responseBytes, err := json.Marshal(response); err == nil {
		err = h.RedisClient.Set(ctx, redisKey, responseBytes, 7*24*time.Hour).Err()
		if err != nil {
			c.Logger().Warn("Failed to save game details to Redis", "game_id", gameID, "err", err)
		}
	}

	return c.JSON(http.StatusOK, response)
}

// endpoints for homepage

// GET /api/v1/games/recent-releases
func (h *GameHandler) GetRecentReleases(c *echo.Context) error {
	ctx := c.Request().Context()
	const redisKey = "games:recent_releases"

	if cached, err := h.RedisClient.Get(ctx, redisKey).Result(); err == nil && cached != "" {
		c.Response().Header().Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		return c.String(http.StatusOK, cached)
	}

	now := time.Now().UTC()
	fourteenDaysAgo := now.AddDate(0, 0, -14)

	igdbQuery := fmt.Sprintf(`
		fields id, name, cover.image_id, first_release_date, external_games.external_game_source, external_games.uid;
		where cover != null
		  & ((game_type = 0 & version_parent = null) | game_type = (8, 9))
		  & first_release_date >= %d
		  & first_release_date <= %d;
		sort first_release_date desc;
		limit 12;
	`, fourteenDaysAgo.Unix(), now.Unix())

	results, err := h.fetchAndCacheIGDBList(c, igdbQuery, redisKey, 6*time.Hour)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to fetch recent releases"})
	}

	return c.JSON(http.StatusOK, results)
}

// GET /api/v1/games/upcoming-releases
func (h *GameHandler) GetUpcomingReleases(c *echo.Context) error {
	ctx := c.Request().Context()
	const redisKey = "games:upcoming_releases"

	if cached, err := h.RedisClient.Get(ctx, redisKey).Result(); err == nil && cached != "" {
		c.Response().Header().Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		return c.String(http.StatusOK, cached)
	}

	now := time.Now().UTC()
	sevenDaysFromNow := now.AddDate(0, 0, 7)

	igdbQuery := fmt.Sprintf(`
		fields id, name, cover.image_id, first_release_date, external_games.external_game_source, external_games.uid;
		where cover != null
		  & ((game_type = 0 & version_parent = null) | game_type = (8, 9))
		  & first_release_date > %d
		  & first_release_date <= %d;
		sort first_release_date asc;
		limit 12;
	`, now.Unix(), sevenDaysFromNow.Unix())

	results, err := h.fetchAndCacheIGDBList(c, igdbQuery, redisKey, 6*time.Hour)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to fetch upcoming releases"})
	}

	return c.JSON(http.StatusOK, results)
}

// GET /api/v1/games/popular
func (h *GameHandler) GetPopularGames(c *echo.Context) error {
	ctx := c.Request().Context()

	rows, err := h.DB.GetPopularGames(ctx, 12)
	if err != nil {
		c.Logger().Error("failed to fetch popular games", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to load popular games"})
	}

	results := make([]models.PopularGameResult, 0, len(rows))
	for _, row := range rows {
		var coverURL string
		if row.CoverID.Valid && row.CoverID.String != "" {
			coverURL = fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", row.CoverID.String)
		}

		var avgRating *float64
		if row.AverageRating > 0 {
			r := row.AverageRating
			avgRating = &r
		}

		results = append(results, models.PopularGameResult{
			GameID:        row.ID,
			Title:         row.Title,
			CoverURL:      coverURL,
			RecentPlayers: row.RecentPlayers,
			TotalPlayers:  row.TotalPlayers,
			AverageRating: avgRating,
		})
	}

	return c.JSON(http.StatusOK, results)
}

func (h *GameHandler) fetchAndCacheIGDBList(c *echo.Context, igdbQuery string, redisKey string, ttl time.Duration) ([]models.GameSearchResult, error) {
	ctx := c.Request().Context()

	rawJSON, err := h.IGDB.Post(ctx, "games", igdbQuery)
	if err != nil {
		c.Logger().Error("IGDB query failed", "key", redisKey, "error", err)
		return nil, err
	}

	var igdbGames []models.IGDBGame
	if err := json.Unmarshal(rawJSON, &igdbGames); err != nil {
		c.Logger().Error("Failed to parse IGDB response", "key", redisKey, "error", err)
		return nil, err
	}

	results := make([]models.GameSearchResult, 0, len(igdbGames))
	for _, game := range igdbGames {
		var year int
		var releaseDate *string
		if game.FirstReleaseDate > 0 {
			releaseTime := time.Unix(game.FirstReleaseDate, 0).UTC()
			year = releaseTime.Year()
			formatted := releaseTime.Format("2006-01-02")
			releaseDate = &formatted
		}

		coverURL := fmt.Sprintf("https://images.igdb.com/igdb/image/upload/t_cover_big/%s.jpg", game.Cover.ImageID)

		results = append(results, models.GameSearchResult{
			ID:          game.ID,
			Title:       game.Name,
			CoverURL:    coverURL,
			ReleaseDate: releaseDate,
			Year:        year,
		})
	}

	h.upsertGamesAsync(c, igdbGames)

	if responseBytes, err := json.Marshal(results); err == nil {
		if err := h.RedisClient.Set(ctx, redisKey, responseBytes, ttl).Err(); err != nil {
			c.Logger().Warn("Failed to cache IGDB list in Redis", "key", redisKey, "error", err)
		}
	}

	return results, nil
}

func (h *GameHandler) upsertGamesAsync(c *echo.Context, games []models.IGDBGame) {
	go func(games []models.IGDBGame) {
		bgCtx := context.Background()
		for _, g := range games {
			var coverID string
			if g.Cover.ImageID != "" {
				coverID = g.Cover.ImageID
			}

			var steamAppID pgtype.Int8
			for _, ext := range g.ExternalGames {
				if ext.GameSource == 1 {
					if parsedID, err := strconv.ParseInt(ext.UID, 10, 64); err == nil {
						steamAppID = pgtype.Int8{
							Int64: parsedID,
							Valid: true,
						}
					}
					break
				}
			}

			err := h.DB.UpsertGame(bgCtx, database.UpsertGameParams{
				ID:    g.ID,
				Title: g.Name,
				CoverID: pgtype.Text{
					String: coverID,
					Valid:  coverID != "",
				},
				SteamAppID: steamAppID,
			})
			if err != nil {
				c.Logger().Warn("Failed to background upsert game", "game_id", g.ID, "error", err)
			}
		}
	}(games)
}
