package models

// IGDBCover represents a cover image id of a game returned while searching IGDB
type IGDBCover struct {
	ImageID string `json:"image_id"`
}

type IGDBExternalGame struct {
	GameSource int    `json:"external_game_source"`
	UID        string `json:"uid"`
}

// IGDBGame represents a game found by searching IGDB for the purpose of preparing GameSearchResult and upserting into database
type IGDBGame struct {
	ID               int64              `json:"id"`
	Name             string             `json:"name"`
	Cover            IGDBCover          `json:"cover"`
	FirstReleaseDate int64              `json:"first_release_date"`
	ExternalGames    []IGDBExternalGame `json:"external_games"`
}

// GameSearchResult represents a game found by searching IGDB in a format returned to frontend
type GameSearchResult struct {
	ID          int64   `json:"id"`
	Title       string  `json:"name"`
	CoverURL    string  `json:"cover_url"`
	ReleaseDate *string `json:"release_date,omitempty"`
	Year        int     `json:"year,omitempty"`
}

// IGDBItem is used to represent a named item returned by IGDB, like genre or platform
type IGDBItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type IGDBScreenshot struct {
	ID      int64  `json:"id"`
	ImageID string `json:"image_id"`
}

// IGDBGameDetails represents additional information about a game returned by IGDB
type IGDBGameDetails struct {
	ID                int64            `json:"id"`
	Name              string           `json:"name"`
	Summary           string           `json:"summary"`
	Storyline         string           `json:"storyline"`
	FirstReleaseDate  int64            `json:"first_release_date"`
	Cover             IGDBCover        `json:"cover"`
	Genres            []IGDBItem       `json:"genres"`
	Platforms         []IGDBItem       `json:"platforms"`
	Screenshots       []IGDBScreenshot `json:"screenshots"`
	InvolvedCompanies []struct {
		Developer bool `json:"developer"`
		Publisher bool `json:"publisher"`
		Company   struct {
			Name string `json:"name"`
		} `json:"company"`
	} `json:"involved_companies"`
}

// GameDetailsResult represents additional information about a game in a format returned to frontend
type GameDetailsResult struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	Storyline   string   `json:"storyline,omitempty"`
	CoverURL    string   `json:"cover_url"`
	ReleaseDate *string  `json:"release_date,omitempty"`
	Rating      *float64 `json:"rating,omitempty"`
	Genres      []string `json:"genres"`
	Platforms   []string `json:"platforms"`
	Developers  []string `json:"developers"`
	Publishers  []string `json:"publishers"`
	Screenshots []string `json:"screenshots"`
}
