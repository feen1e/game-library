package models

import "github.com/feen1e/game-library/backend/internal/tasks"

type SteamGamesResponse struct {
	Response struct {
		// GameCount is nil when the profile is private; public profile without games returns 0
		GameCount *int `json:"game_count"`
		Games     []struct {
			AppID           int64 `json:"appid"`
			PlaytimeForever int   `json:"playtime_forever"`
		} `json:"games"`
	} `json:"response"`
}

type SteamWishlistResponse struct {
	Response struct {
		Items []struct {
			AppID     int64 `json:"appid"`
			Priority  int   `json:"priority"`
			DateAdded int64 `json:"date_added"`
		} `json:"items"`
	} `json:"response"`
}

type IGDBExternalMatch struct {
	ID            int64              `json:"id"`
	Name          string             `json:"name"`
	Cover         IGDBCover          `json:"cover"`
	ExternalGames []IGDBExternalGame `json:"external_games"`
}

type ImportStatusResponse struct {
	Library  *tasks.ImportStatus `json:"library"`
	Wishlist *tasks.ImportStatus `json:"wishlist"`
}

// IsPrivate reports whether Steam hid the owned games because of the profile privacy settings.
func (r *SteamGamesResponse) IsPrivate() bool {
	return r.Response.GameCount == nil && len(r.Response.Games) == 0
}
