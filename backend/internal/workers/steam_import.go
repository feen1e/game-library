package workers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/igdb"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/feen1e/game-library/backend/internal/tasks"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	steamOwnedGamesURL = "https://api.steampowered.com/IPlayerService/GetOwnedGames/v0001/"
	steamWishlistURL   = "https://api.steampowered.com/IWishlistService/GetWishlist/v1/"

	igdbSteamSource = 1   // external_game_source of Steam in IGDB
	igdbChunkSize   = 500 // IGDB limits responses to max 500 games

	// games played for longer than this are marked as played instead of backlog
	playedThresholdMinutes = 10
)

type SteamImportProcessor struct {
	DB   *database.Queries
	Pool *pgxpool.Pool
	IGDB *igdb.Client
	// RedisClient is used to report the import status; nil disables reporting
	RedisClient *redis.Client
}

// steamApp is a single application from a Steam library or wishlist.
type steamApp struct {
	AppID           int64
	PlaytimeMinutes int
}

// importResult is the final status of an import that did not fail with an error.
type importResult struct {
	state    string
	reason   string
	imported int
	skipped  int
}

func (p *SteamImportProcessor) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var payload tasks.SteamImportPayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("failed to parse task payload: %v: %w", err, asynq.SkipRetry)
	}

	source := payload.Source
	if source == "" {
		source = tasks.SourceLibrary
	}
	if source != tasks.SourceLibrary && source != tasks.SourceWishlist {
		return fmt.Errorf("unknown import source %q: %w", source, asynq.SkipRetry)
	}

	p.setStatus(ctx, source, payload.UserID, tasks.ImportStatus{State: tasks.StateRunning})

	result, err := p.runImport(ctx, source, payload)
	if err != nil {
		if isFinalAttempt(ctx, err) {
			reason := tasks.ReasonSteamUnavailable
			if errors.Is(err, asynq.SkipRetry) {
				reason = tasks.ReasonInternalError
			}
			p.setStatus(ctx, source, payload.UserID, tasks.ImportStatus{State: tasks.StateFailed, Reason: reason})
		}
		return err
	}

	p.setStatus(ctx, source, payload.UserID, tasks.ImportStatus{
		State:    result.state,
		Reason:   result.reason,
		Imported: result.imported,
		Skipped:  result.skipped,
	})
	return nil
}

func (p *SteamImportProcessor) runImport(ctx context.Context, source string, payload tasks.SteamImportPayload) (*importResult, error) {
	var userUUID pgtype.UUID
	if err := userUUID.Scan(payload.UserID); err != nil {
		return nil, fmt.Errorf("invalid user id in payload: %v: %w", err, asynq.SkipRetry)
	}

	apiKey := os.Getenv("STEAM_API_KEY")

	var apps []steamApp
	switch source {
	case tasks.SourceWishlist:
		wishlist, err := fetchWishlist(ctx, apiKey, payload.SteamID)
		if err != nil {
			return nil, err
		}
		if len(wishlist.Response.Items) == 0 {
			// Steam returns empty response for both empty and private wishlists
			return &importResult{state: tasks.StateCompleted, reason: tasks.ReasonEmptyOrPrivate}, nil
		}
		for _, item := range wishlist.Response.Items {
			apps = append(apps, steamApp{AppID: item.AppID})
		}

	default:
		owned, err := fetchOwnedGames(ctx, apiKey, payload.SteamID)
		if err != nil {
			return nil, err
		}
		if owned.IsPrivate() {
			log.Printf("steam import: game details of steam_id=%s are private", payload.SteamID)
			return &importResult{state: tasks.StateFailed, reason: tasks.ReasonPrivateProfile}, nil
		}
		for _, game := range owned.Response.Games {
			apps = append(apps, steamApp{AppID: game.AppID, PlaytimeMinutes: game.PlaytimeForever})
		}
	}

	if len(apps) == 0 {
		return &importResult{state: tasks.StateCompleted}, nil
	}

	gameIDs, err := p.mapSteamAppsToGames(ctx, apps)
	if err != nil {
		return nil, err
	}

	logBatchParams := make([]database.UpsertUserLogBatchParams, 0, len(gameIDs))
	for _, app := range apps {
		igdbGameID, ok := gameIDs[app.AppID]
		if !ok {
			continue
		}

		var numericPlaytime pgtype.Numeric
		_ = numericPlaytime.Scan(fmt.Sprintf("%.1f", float64(app.PlaytimeMinutes)/60.0))

		status := database.LogStatusBacklog
		switch {
		case source == tasks.SourceWishlist:
			status = database.LogStatusWishlist
		case app.PlaytimeMinutes > playedThresholdMinutes:
			status = database.LogStatusPlayed
		}

		logBatchParams = append(logBatchParams, database.UpsertUserLogBatchParams{
			UserID:   userUUID,
			GameID:   igdbGameID,
			Status:   status,
			Playtime: numericPlaytime,
		})
	}

	// several Steam apps (e.g. editions) can map to the same IGDB game
	logBatchParams = dedupeLogParams(logBatchParams)

	if len(logBatchParams) > 0 {
		logResults := p.DB.UpsertUserLogBatch(ctx, logBatchParams)
		var logBatchErr error
		logResults.Exec(func(i int, err error) {
			if err != nil && logBatchErr == nil {
				logBatchErr = fmt.Errorf("failed to insert log: %d: %w", i, err)
			}
		})
		if err := logResults.Close(); err != nil {
			return nil, fmt.Errorf("failed to close log upsert batch: %w", err)
		}
		if logBatchErr != nil {
			return nil, logBatchErr
		}
	}

	matchedApps := 0
	for _, app := range apps {
		if _, ok := gameIDs[app.AppID]; ok {
			matchedApps++
		}
	}

	return &importResult{
		state:    tasks.StateCompleted,
		imported: len(logBatchParams),
		skipped:  len(apps) - matchedApps,
	}, nil
}

// mapSteamAppsToGames returns a map from Steam app id to IGDB game id. Mappings already stored in the
// database are reused; the missing ones are fetched from IGDB in chunks and saved in the games table.
func (p *SteamImportProcessor) mapSteamAppsToGames(ctx context.Context, apps []steamApp) (map[int64]int64, error) {
	allSteamAppIDs := make([]int64, 0, len(apps))
	for _, app := range apps {
		allSteamAppIDs = append(allSteamAppIDs, app.AppID)
	}

	existingGames, err := p.DB.GetGamesBySteamIDs(ctx, allSteamAppIDs)
	if err != nil {
		return nil, fmt.Errorf("db error fetching existing games: %w", err)
	}

	gameIDs := make(map[int64]int64, len(apps)) // Steam app id -> IGDB id
	for _, g := range existingGames {
		if g.SteamAppID.Valid {
			gameIDs[g.SteamAppID.Int64] = g.ID
		}
	}

	var missingSteamAppIDs []string
	for _, appID := range allSteamAppIDs {
		if _, exists := gameIDs[appID]; !exists {
			missingSteamAppIDs = append(missingSteamAppIDs, strconv.FormatInt(appID, 10))
		}
	}

	for i := 0; i < len(missingSteamAppIDs); i += igdbChunkSize {
		end := min(i+igdbChunkSize, len(missingSteamAppIDs))
		chunk := missingSteamAppIDs[i:end]

		igdbQuery := fmt.Sprintf(`
			fields id, name, cover.image_id, external_games.external_game_source, external_games.uid;
			where external_games.external_game_source = %d & external_games.uid = (%s);
			limit %d;
		`, igdbSteamSource, strings.Join(chunk, ","), igdbChunkSize)

		rawJSON, err := p.IGDB.Post(ctx, "games", igdbQuery)
		if err != nil {
			return nil, fmt.Errorf("igdb fetch failed: %w", err)
		}

		var matchedGames []models.IGDBExternalMatch
		if err := json.Unmarshal(rawJSON, &matchedGames); err != nil {
			return nil, fmt.Errorf("failed to decode igdb response: %w", err)
		}
		if len(matchedGames) == 0 {
			continue
		}

		requested := make(map[string]bool, len(chunk))
		for _, id := range chunk {
			requested[id] = true
		}

		gameBatchParams := make([]database.UpsertGameBatchParams, 0, len(matchedGames))
		for _, game := range matchedGames {
			var storedSteamAppID int64
			for _, eg := range game.ExternalGames {
				if eg.GameSource != igdbSteamSource || !requested[eg.UID] {
					continue
				}
				appID, err := strconv.ParseInt(eg.UID, 10, 64)
				if err != nil {
					continue
				}
				gameIDs[appID] = game.ID
				if storedSteamAppID == 0 {
					storedSteamAppID = appID
				}
			}

			gameBatchParams = append(gameBatchParams, database.UpsertGameBatchParams{
				ID:    game.ID,
				Title: game.Name,
				CoverID: pgtype.Text{
					String: game.Cover.ImageID,
					Valid:  game.Cover.ImageID != "",
				},
				SteamAppID: pgtype.Int8{
					Int64: storedSteamAppID,
					Valid: storedSteamAppID > 0,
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
			return nil, fmt.Errorf("failed to close game upsert batch: %w", err)
		}
		if batchErr != nil {
			return nil, batchErr
		}
	}

	return gameIDs, nil
}

// dedupeLogParams keeps one entry per game, preferring the one with the longest playtime
func dedupeLogParams(params []database.UpsertUserLogBatchParams) []database.UpsertUserLogBatchParams {
	index := make(map[int64]int, len(params))
	result := make([]database.UpsertUserLogBatchParams, 0, len(params))

	for _, p := range params {
		i, seen := index[p.GameID]
		if !seen {
			index[p.GameID] = len(result)
			result = append(result, p)
			continue
		}
		if numericGreater(p.Playtime, result[i].Playtime) {
			result[i] = p
		}
	}
	return result
}

func numericGreater(a, b pgtype.Numeric) bool {
	af, errA := a.Float64Value()
	bf, errB := b.Float64Value()
	if errA != nil || errB != nil {
		return false
	}
	return af.Float64 > bf.Float64
}

func (p *SteamImportProcessor) setStatus(ctx context.Context, source, userID string, status tasks.ImportStatus) {
	if err := tasks.SetImportStatus(ctx, p.RedisClient, source, userID, status); err != nil {
		log.Printf("steam import: failed to save import status: %v", err)
	}
}

// isFinalAttempt reports whether asynq will not retry the task after this error.
func isFinalAttempt(ctx context.Context, err error) bool {
	if errors.Is(err, asynq.SkipRetry) {
		return true
	}
	retried, ok := asynq.GetRetryCount(ctx)
	maxRetry, okMax := asynq.GetMaxRetry(ctx)
	if !ok || !okMax {
		return true // not running inside asynq (tests)
	}
	return retried >= maxRetry
}

func fetchOwnedGames(ctx context.Context, apiKey, steamID string) (*models.SteamGamesResponse, error) {
	params := url.Values{}
	params.Set("key", apiKey)
	params.Set("steamid", steamID)
	params.Set("format", "json")

	var data models.SteamGamesResponse
	if err := steamGet(ctx, steamOwnedGamesURL, params, &data); err != nil {
		return nil, err
	}
	return &data, nil
}

func fetchWishlist(ctx context.Context, apiKey, steamID string) (*models.SteamWishlistResponse, error) {
	params := url.Values{}
	params.Set("key", apiKey)
	params.Set("steamid", steamID)

	var data models.SteamWishlistResponse
	if err := steamGet(ctx, steamWishlistURL, params, &data); err != nil {
		return nil, err
	}
	return &data, nil
}

// steamGet performs a GET request to the Steam Web API and decodes the JSON response into out.
func steamGet(ctx context.Context, endpoint string, params url.Values, out any) error {
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return fmt.Errorf("failed to build steam request: %v: %w", err, asynq.SkipRetry)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			err = urlErr.Err // strip URL containing the API key
		}
		return fmt.Errorf("failed to fetch from steam: %w", err)
	}
	defer func() {
		_ = res.Body.Close()
	}()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("steam api returned status %d", res.StatusCode)
	}

	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("failed to decode steam data: %v: %w", err, asynq.SkipRetry)
	}
	return nil
}
