package models

type SteamGamesResponse struct {
	Response struct {
		Games []struct {
			AppID           int64 `json:"appid"`
			PlaytimeForever int   `json:"playtime_forever"`
		} `json:"games"`
	} `json:"response"`
}

type IGDBExternalMatch struct {
	ID            int64              `json:"id"`
	Name          string             `json:"name"`
	Cover         IGDBCover          `json:"cover"`
	ExternalGames []IGDBExternalGame `json:"external_games"`
}
