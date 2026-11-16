package tasks

import (
	"encoding/json"
	"time"

	"github.com/hibiken/asynq"
)

const (
	TypeImportSteamGames = "steam:import"
)

type SteamImportPayload struct {
	UserID  string `json:"user_id"`
	SteamID string `json:"steam_id"`
	Source  string `json:"source,omitempty"` // Source is SourceLibrary or SourceWishlist; empty value means SourceLibrary

}

// NewSteamImportTask creates a task importing the owned games (library) of a Steam user.
func NewSteamImportTask(userID, steamID string) (*asynq.Task, error) {
	return newSteamTask(userID, steamID, SourceLibrary)
}

// NewSteamWishlistImportTask creates a task importing the wishlist of a Steam user.
func NewSteamWishlistImportTask(userID, steamID string) (*asynq.Task, error) {
	return newSteamTask(userID, steamID, SourceWishlist)
}

func newSteamTask(userID, steamID, source string) (*asynq.Task, error) {
	payload, err := json.Marshal(SteamImportPayload{
		UserID:  userID,
		SteamID: steamID,
		Source:  source,
	})
	if err != nil {
		return nil, err
	}

	return asynq.NewTask(
		TypeImportSteamGames,
		payload,
		asynq.MaxRetry(3),
		asynq.Timeout(5*time.Minute),
		asynq.Unique(10*time.Minute),
	), nil
}
