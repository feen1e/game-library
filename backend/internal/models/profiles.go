package models

import "time"

type UserStatsResult struct {
	Username           string  `json:"username"`
	AvatarURL          *string `json:"avatar_url,omitempty"`
	Bio                string  `json:"bio,omitempty"`
	TotalGames         int32   `json:"total_games"`
	BacklogGames       int32   `json:"backlog_games"`
	PlayedGames        int32   `json:"played_games"`
	PlayingGames       int32   `json:"playing_games"`
	CompletedGames     int32   `json:"completed_games"`
	RetiredGames       int32   `json:"retired_games"`
	ShelvedGames       int32   `json:"shelved_games"`
	DroppedGames       int32   `json:"dropped_games"`
	WishlistGames      int32   `json:"wishlist_games"`
	TotalPlaytimeHours float64 `json:"total_playtime_hours"`
}

type LibraryGameResult struct {
	GameID    int64     `json:"game_id"`
	Title     string    `json:"title"`
	CoverURL  string    `json:"cover_url"`
	Status    string    `json:"status"`
	Rating    *int16    `json:"rating,omitempty"`
	Playtime  float64   `json:"playtime"`
	UpdatedAt time.Time `json:"updated_at"`
}

// LibraryPageResult is one page of a user's library. Total is the number of games matching the status and search filters,
// Counts holds the number of games per status matching only the search filter
type LibraryPageResult struct {
	Games  []LibraryGameResult `json:"games"`
	Total  int32               `json:"total"`
	Counts map[string]int32    `json:"counts"`
}

type UserListResult struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	GameCount   int32     `json:"game_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type UserReviewResult struct {
	GameID          int64     `json:"game_id"`
	GameTitle       string    `json:"game_title"`
	CoverURL        string    `json:"cover_url"`
	Rating          *int16    `json:"rating,omitempty"`
	Review          string    `json:"review"`
	ContainsSpoiler bool      `json:"contains_spoiler"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type AuthInfoResponse struct {
	Email           string   `json:"email"`
	HasPassword     bool     `json:"has_password"`
	LinkedProviders []string `json:"linked_providers"`
}
