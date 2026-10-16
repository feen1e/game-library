package v1

import (
	"net/http"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/igdb"
	"github.com/feen1e/game-library/backend/internal/tasks"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

type ImportHandler struct {
	DB          *database.Queries
	IGDB        *igdb.Client
	AsynqClient *asynq.Client
}

// POST /api/v1/me/import/steam
func (h *ImportHandler) ImportSteamGames(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)

	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	steamAccount, err := h.DB.GetProviderAccountByProvider(ctx, database.GetProviderAccountByProviderParams{
		UserID:   userUUID,
		Provider: database.AuthProviderSteam,
	})
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "No Steam account linked"})
	}

	task, err := tasks.NewSteamImportTask(userIDString, steamAccount.ProviderUserID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to create import task"})
	}

	info, err := h.AsynqClient.Enqueue(task)
	if err != nil {
		c.Logger().Error("Failed to enqueue Steam import task", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to queue import task"})
	}
	c.Logger().Info("Enqueued Steam import", "task_id", info.ID, "queue", info.Queue)

	return c.JSON(http.StatusAccepted, map[string]string{"message": "Steam import started in the background. Your library will update soon."})

	/* ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)
	var userUUID pgtype.UUID
	_ = userUUID.Scan(userIDString)

	steamID, err := h.DB.GetProviderAccountByProvider(ctx, database.GetProviderAccountByProviderParams{
		UserID:   userUUID,
		Provider: database.AuthProviderSteam,
	})
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "No Steam account linked to this user"})
	}

	steamAPIKey := os.Getenv("STEAM_API_KEY")
	steamURL := fmt.Sprintf("https://api.steampowered.com/IPlayerService/GetOwnedGames/v0001/?key=%s&steamid=%s&format=json", steamAPIKey, steamID.ProviderUserID)
	res, err := http.Get(steamURL)
	if err != nil || res.StatusCode != http.StatusOK {
		c.Logger().Error("Failed to get games from Steam", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to get games from Steam"})
	}
	defer func() {
		_ = res.Body.Close()
	}()

	var steamData models.SteamGamesResponse
	if err := json.NewDecoder(res.Body).Decode(&steamData); err != nil {
		c.Logger().Error("Failed to parse Steam data", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to parse Steam data"})
	}

	if len(steamData.Response.Games) == 0 {
		return c.JSON(http.StatusOK, map[string]string{"message": "No games found on Steam account"})
	}

	var allSteamAppIDs []int64
	playtimeMap := make(map[int64]int) // AppID to playtime in minutes
	for _, game := range steamData.Response.Games {
		allSteamAppIDs = append(allSteamAppIDs, game.AppID)
		playtimeMap[game.AppID] = game.PlaytimeForever
	}

	existingGames, err := h.DB.GetGamesBySteamIDs(ctx, allSteamAppIDs)
	if err != nil {
		c.Logger().Error("Failed to fetch existing games from the DB while importing Steam data", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Internal server error"})
	}

	localGameMap := make(map[int64]int64) // Map SteamAppID to IGDB ID
	for _, g := range existingGames {
		if g.SteamAppID.Valid {
			localGameMap[g.SteamAppID.Int64] = g.ID
		}
	}

	var missingSteamAppIDs []string
	for _, appID := range allSteamAppIDs {
		if _, exists := localGameMap[appID]; !exists {
			missingSteamAppIDs = append(missingSteamAppIDs, fmt.Sprintf("%d", appID))
		}
	}

	chunkSize := 500 // IGDB limits responses to max 500 games
	for i := 0; i < len(missingSteamAppIDs); i += chunkSize {
		end := min(i+chunkSize, len(missingSteamAppIDs))
		chunk := missingSteamAppIDs[i:end]

		igdbQuery := fmt.Sprintf(`
			fields id, name, cover.image_id, external_games.external_game_source, external_games.uid;
			where external_games.external_game_source = 1 & external_games.uid = (%s);
			limit 500;
		`, strings.Join(chunk, ","))

		rawJSON, err := h.IGDB.Post(ctx, "games", igdbQuery)
		if err != nil {
			c.Logger().Error("Failed to fetch chunk data from IGDB in Steam import", "error", err)
			continue
		}

		var matchedGames []models.IGDBExternalMatch
		_ = json.Unmarshal(rawJSON, &matchedGames)

		for _, game := range matchedGames {
			var steamAppID int64
			if len(game.ExternalGames) > 0 {
				for i, eg := range game.ExternalGames {
					if eg.GameSource == 1 {
						steamAppID, _ = strconv.ParseInt(game.ExternalGames[i].UID, 10, 64)
						break
					}
				}
			}

			err := h.DB.UpsertGame(ctx, database.UpsertGameParams{
				ID:    game.ID,
				Title: game.Name,
				CoverID: pgtype.Text{
					String: game.Cover.ImageID,
					Valid:  game.Cover.ImageID != "",
				},
				SteamAppID: pgtype.Int8{
					Int64: steamAppID,
					Valid: steamAppID > 0,
				},
			})

			if err == nil && steamAppID > 0 {
				localGameMap[steamAppID] = game.ID
			}
		}
	}

	importedCount := 0
	for steamAppID, igdbGameID := range localGameMap {
		minutes := playtimeMap[steamAppID]
		playtimeHours := fmt.Sprintf("%.1f", float64(minutes)/60.0)
		var numericPlaytime pgtype.Numeric
		_ = numericPlaytime.Scan(playtimeHours)

		status := database.LogStatusBacklog
		if minutes > 10 {
			status = database.LogStatusPlayed
		}

		_, err := h.DB.UpsertUserLog(ctx, database.UpsertUserLogParams{
			UserID:   userUUID,
			GameID:   igdbGameID,
			Status:   status,
			Playtime: numericPlaytime,
		})

		if err == nil {
			importedCount++
		} else {
			c.Logger().Error("Error when upserting log while importing from Steam", "error", err)
		}
	}

	return c.JSON(http.StatusOK, map[string]string{
		"message": fmt.Sprintf("Imported %d Steam games", importedCount),
	}) */
}
