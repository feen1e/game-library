package models

type RatingDistributionResult struct {
	AverageRating float64         `json:"average_rating"`
	TotalRatings  int             `json:"total_ratings"`
	RatingCounts  map[int16]int64 `json:"rating_counts"`
}

type SingleReview struct {
	UserID          string  `json:"user_id"`
	Username        string  `json:"username"`
	AvatarURL       *string `json:"avatar_url,omitempty"`
	Rating          *int16  `json:"rating,omitempty"`
	Review          string  `json:"review"`
	ContainsSpoiler bool    `json:"contains_spoiler"`
	KudosCount      int32   `json:"kudos_count"`
	HasKudos        bool    `json:"has_kudos"` // true if active user already gave kudos to this review
	UpdatedAt       string  `json:"updated_at"`
}
