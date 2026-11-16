package v1

import (
	"errors"
	"net/http"
	"time"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/feen1e/game-library/backend/internal/tasks"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
)

// an import marked as queued or running for longer than this is treated as stale
const importStaleAfter = 15 * time.Minute

type ImportHandler struct {
	DB          *database.Queries
	AsynqClient *asynq.Client
	RedisClient *redis.Client
}

// POST /api/v1/me/import/steam
func (h *ImportHandler) ImportSteamGames(c *echo.Context) error {
	return h.enqueueImport(c, tasks.SourceLibrary, "Steam import started in the background. Your library will update soon.")
}

// POST /api/v1/me/import/steam/wishlist
func (h *ImportHandler) ImportSteamWishlist(c *echo.Context) error {
	return h.enqueueImport(c, tasks.SourceWishlist, "Steam wishlist import started in the background. Your library will update soon.")
}

// GET /api/v1/me/import/steam/status
func (h *ImportHandler) GetSteamImportStatus(c *echo.Context) error {
	ctx := c.Request().Context()
	userIDString := c.Get("user_id").(string)

	library, err := tasks.GetImportStatus(ctx, h.RedisClient, tasks.SourceLibrary, userIDString)
	if err != nil {
		c.Logger().Error("Failed to read library import status", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to read import status"})
	}
	wishlist, err := tasks.GetImportStatus(ctx, h.RedisClient, tasks.SourceWishlist, userIDString)
	if err != nil {
		c.Logger().Error("Failed to read wishlist import status", "error", err)
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to read import status"})
	}

	return c.JSON(http.StatusOK, models.ImportStatusResponse{Library: library, Wishlist: wishlist})
}

func (h *ImportHandler) enqueueImport(c *echo.Context, source string, message string) error {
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

	current, err := tasks.GetImportStatus(ctx, h.RedisClient, source, userIDString)
	if err != nil {
		c.Logger().Warn("Failed to read import status", "error", err)
	}
	if current.IsInProgress(importStaleAfter) {
		return c.JSON(http.StatusConflict, map[string]string{"error": "Steam import is already in progress"})
	}

	var task *asynq.Task
	if source == tasks.SourceWishlist {
		task, err = tasks.NewSteamWishlistImportTask(userIDString, steamAccount.ProviderUserID)
	} else {
		task, err = tasks.NewSteamImportTask(userIDString, steamAccount.ProviderUserID)
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to create import task"})
	}

	if err := tasks.SetImportStatus(ctx, h.RedisClient, source, userIDString, tasks.ImportStatus{State: tasks.StateQueued}); err != nil {
		c.Logger().Warn("Failed to save import status", "error", err)
	}

	info, err := h.AsynqClient.Enqueue(task)
	if errors.Is(err, asynq.ErrDuplicateTask) {
		return c.JSON(http.StatusConflict, map[string]string{"error": "Steam import is already in progress"})
	}
	if err != nil {
		c.Logger().Error("Failed to enqueue Steam import task", "error", err)
		_ = tasks.SetImportStatus(ctx, h.RedisClient, source, userIDString, tasks.ImportStatus{
			State:  tasks.StateFailed,
			Reason: tasks.ReasonInternalError,
		})
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "Failed to queue import task"})
	}
	c.Logger().Info("Enqueued Steam import", "task_id", info.ID, "queue", info.Queue, "source", source)

	return c.JSON(http.StatusAccepted, map[string]string{"message": message})
}
