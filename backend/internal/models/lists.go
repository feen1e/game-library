package models

import "time"

type FavoriteGameResult struct {
	GameID   int64  `json:"game_id"`
	Title    string `json:"title"`
	CoverURL string `json:"cover_url"`
	Position int16  `json:"position"`
}

type SetFavoritesRequest struct {
	GameIDs []int64 `json:"game_ids" validate:"required,max=5"`
}

type ListSummaryResult struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	GameCount    int64     `json:"game_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	ContainsGame bool      `json:"contains_game,omitempty"`
}

type ListGameItem struct {
	GameID     int64     `json:"game_id"`
	Title      string    `json:"title"`
	CoverURL   string    `json:"cover_url"`
	OrderIndex int32     `json:"order_index"`
	AddedAt    time.Time `json:"added_at"`
}

type ListDetailsResult struct {
	ID          string         `json:"id"`
	UserID      string         `json:"user_id"`
	Username    string         `json:"username"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	Games       []ListGameItem `json:"games"`
}

type CreateOrUpdateListRequest struct {
	Title       string `json:"title" validate:"required,min=1,max=120"`
	Description string `json:"description" validate:"max=2000"`
}

type AddGameToListRequest struct {
	GameID int64 `json:"game_id" validate:"required,gt=0"`
}

type ReorderListGamesRequest struct {
	GameIDs []int64 `json:"game_ids" validate:"required"`
}
