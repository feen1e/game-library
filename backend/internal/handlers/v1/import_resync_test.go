package v1_test

import (
	"context"
	"testing"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/tasks"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorker_SteamReimportKeepsUserData(t *testing.T) {
	env := setupImportTestEnv(t)
	ctx := context.Background()
	userIDString := seedUser(t, env.DB)
	var userUUID pgtype.UUID
	require.NoError(t, userUUID.Scan(userIDString))

	require.NoError(t, env.DB.UpsertGame(ctx, database.UpsertGameParams{
		ID:         3000,
		Title:      "Already Owned",
		SteamAppID: pgtype.Int8{Int64: 30, Valid: true},
	}))

	var playtime pgtype.Numeric
	require.NoError(t, playtime.Scan("1.0"))
	_, err := env.DB.UpsertUserLog(ctx, database.UpsertUserLogParams{
		UserID:   userUUID,
		GameID:   3000,
		Status:   database.LogStatusCompleted,
		Rating:   pgtype.Int2{Int16: 9, Valid: true},
		Review:   pgtype.Text{String: "Loved it", Valid: true},
		Playtime: playtime,
	})
	require.NoError(t, err)

	importWithPlaytime := func(minutes string) database.GetUserLogsRow {
		t.Helper()
		task, err := tasks.NewSteamImportTask(userIDString, testSteamUserID)
		require.NoError(t, err)
		runWorkerWithSteamResponse(t, env,
			`{"response":{"game_count":1,"games":[{"appid":30,"playtime_forever":`+minutes+`}]}}`, task)

		logs, err := env.DB.GetUserLogs(ctx, userUUID)
		require.NoError(t, err)
		require.Len(t, logs, 1)
		return logs[0]
	}

	hours := func(n pgtype.Numeric) float64 {
		value, err := n.Float64Value()
		require.NoError(t, err)
		return value.Float64
	}

	t.Run("Updates the playtime and keeps status, rating and review", func(t *testing.T) {
		log := importWithPlaytime("600")
		assert.Equal(t, database.LogStatusCompleted, log.Status)
		assert.Equal(t, int16(9), log.Rating.Int16)
		assert.Equal(t, "Loved it", log.Review.String)
		assert.InDelta(t, 10.0, hours(log.Playtime), 0.001)
	})

	t.Run("Never lowers the playtime", func(t *testing.T) {
		log := importWithPlaytime("120")
		assert.InDelta(t, 10.0, hours(log.Playtime), 0.001)
		assert.Equal(t, database.LogStatusCompleted, log.Status)
	})

	status, err := tasks.GetImportStatus(ctx, env.RedisClient, tasks.SourceLibrary, userIDString)
	require.NoError(t, err)
	require.NotNil(t, status)
	assert.Equal(t, tasks.StateCompleted, status.State)
}
