package models

import "time"

type FollowUserItem struct {
	Username   string    `json:"username"`
	AvatarURL  *string   `json:"avatar_url,omitempty"`
	Bio        string    `json:"bio,omitempty"`
	FollowedAt time.Time `json:"followed_at"`
}

type FollowStatsResult struct {
	FollowersCount int32 `json:"followers_count"`
	FollowingCount int32 `json:"following_count"`
	IsFollowing    bool  `json:"is_following"`
}

type FeedGameItem struct {
	GameID   int64  `json:"game_id"`
	Title    string `json:"title"`
	CoverURL string `json:"cover_url"`
	Rating   *int16 `json:"rating,omitempty"`
}

type FeedItemResult struct {
	EventType       string         `json:"event_type"` // "library" or "review"
	Username        string         `json:"username"`
	AvatarURL       *string        `json:"avatar_url,omitempty"`
	Status          string         `json:"status"`
	GameCount       int32          `json:"game_count"`
	Games           []FeedGameItem `json:"games"` // Capped to 10 preview items for bulk imports
	Rating          *int16         `json:"rating,omitempty"`
	Review          string         `json:"review,omitempty"`
	ContainsSpoiler bool           `json:"contains_spoiler,omitempty"`
	UpdatedAt       time.Time      `json:"updated_at"`
}
