package tasks

import (
	"encoding/json"

	"github.com/hibiken/asynq"
)

const (
	TypeImportSteamGames = "steam:import"
)

type SteamImportPayload struct {
	UserID  string `json:"user_id"`
	SteamID string `json:"steam_id"`
}

func NewSteamImportTask(userID, steamID string) (*asynq.Task, error) {
	payload, err := json.Marshal(SteamImportPayload{
		UserID:  userID,
		SteamID: steamID,
	})
	if err != nil {
		return nil, err
	}

	return asynq.NewTask(TypeImportSteamGames, payload, asynq.MaxRetry(3)), nil
}
