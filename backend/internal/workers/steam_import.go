package workers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/igdb"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/feen1e/game-library/backend/internal/tasks"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SteamImportProcessor struct {
	DB   *database.Queries
	Pool *pgxpool.Pool
	IGDB *igdb.Client
}

func (p *SteamImportProcessor) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var payload tasks.SteamImportPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("failed to parse task payload: %v: %w", err, asynq.SkipRetry)
	}

	var userUUID pgtype.UUID
	_ = userUUID.Scan(payload.UserID)

	steamAPIKey := os.Getenv("STEAM_API_KEY")
	steamURL := fmt.Sprintf("https://api.steampowered.com/IPlayerService/GetOwnedGames/v0001/?key=%s&steamid=%s&format=json", steamAPIKey, payload.SteamID)
	res, err := http.Get(steamURL)
	if err != nil || res.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to fetch from steam: %w", err)
	}
	defer func() {
		_ = res.Body.Close()
	}()

	var steamData models.SteamGamesResponse
	if err := json.NewDecoder(res.Body).Decode(&steamData); err != nil {
		return fmt.Errorf("failed to decode steam data: %v: %w", err, asynq.SkipRetry)
	}

	if len(steamData.Response.Games) == 0 {
		return nil
	}

	var allSteamAppIDs []int64
	playtimeMap := make(map[int64]int) // AppID to playtime in minutes
	for _, game := range steamData.Response.Games {
		allSteamAppIDs = append(allSteamAppIDs, game.AppID)
		playtimeMap[game.AppID] = game.PlaytimeForever
	}

	existingGames, err := p.DB.GetGamesBySteamIDs(ctx, allSteamAppIDs)
	if err != nil {
		return fmt.Errorf("db error fetching existing games: %w", err)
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

		rawJSON, err := p.IGDB.Post(ctx, "games", igdbQuery)
		if err != nil {
			return fmt.Errorf("igdb fetch failed: %w", err)
		}

		var matchedGames []models.IGDBExternalMatch
		_ = json.Unmarshal(rawJSON, &matchedGames)

		var gameBatchParams []database.UpsertGameBatchParams

		for _, game := range matchedGames {
			var steamAppID int64
			for _, eg := range game.ExternalGames {
				if eg.GameSource == 1 {
					steamAppID, _ = strconv.ParseInt(eg.UID, 10, 64)
					break
				}
			}

			if steamAppID > 0 {
				localGameMap[steamAppID] = game.ID
			}

			gameBatchParams = append(gameBatchParams, database.UpsertGameBatchParams{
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
		}

		batchResults := p.DB.UpsertGameBatch(ctx, gameBatchParams)

		var batchErr error
		batchResults.Exec(func(i int, err error) {
			if err != nil && batchErr == nil {
				batchErr = fmt.Errorf("failed to insert game: %d: %w", i, err)
			}
		})
		if err := batchResults.Close(); err != nil {
			return fmt.Errorf("failed to close game upser batch: %w", err)
		}
		if batchErr != nil {
			return batchErr
		}
	}

	var logBatchParams []database.UpsertUserLogBatchParams

	for steamAppID, igdbGameID := range localGameMap {
		minutes := playtimeMap[steamAppID]
		playtimeHours := fmt.Sprintf("%.1f", float64(minutes)/60.0)
		var numericPlaytime pgtype.Numeric
		_ = numericPlaytime.Scan(playtimeHours)

		status := database.LogStatusBacklog
		if minutes > 10 {
			status = database.LogStatusPlayed
		}

		logBatchParams = append(logBatchParams, database.UpsertUserLogBatchParams{
			UserID:   userUUID,
			GameID:   igdbGameID,
			Status:   status,
			Playtime: numericPlaytime,
		})
	}

	logResults := p.DB.UpsertUserLogBatch(ctx, logBatchParams)
	var logBatchErr error
	logResults.Exec(func(i int, err error) {
		if err != nil && logBatchErr == nil {
			logBatchErr = fmt.Errorf("failed to insert log: %d: %w", i, err)
		}
	})

	if err := logResults.Close(); err != nil {
		return fmt.Errorf("failed to close log upsert batch: %w", err)
	}
	if logBatchErr != nil {
		return logBatchErr
	}

	return nil
}
