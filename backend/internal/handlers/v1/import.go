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
}
