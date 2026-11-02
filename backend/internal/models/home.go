package models

import "time"

type PopularGameResult struct {
	GameID        int64    `json:"game_id"`
	Title         string   `json:"title"`
	CoverURL      string   `json:"cover_url"`
	RecentPlayers int32    `json:"recent_players"`
	TotalPlayers  int32    `json:"total_players"`
	AverageRating *float64 `json:"average_rating,omitempty"`
}

type PopularReviewResult struct {
	UserID          string    `json:"user_id"`
	Username        string    `json:"username"`
	AvatarURL       *string   `json:"avatar_url,omitempty"`
	GameID          int64     `json:"game_id"`
	GameTitle       string    `json:"game_title"`
	CoverURL        string    `json:"cover_url"`
	Rating          *int16    `json:"rating,omitempty"`
	Review          string    `json:"review"`
	ContainsSpoiler bool      `json:"contains_spoiler"`
	KudosCount      int32     `json:"kudos_count"`
	HasKudos        bool      `json:"has_kudos"`
	UpdatedAt       time.Time `json:"updated_at"`
}
