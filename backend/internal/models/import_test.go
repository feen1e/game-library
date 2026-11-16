package models

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSteamGamesResponse_IsPrivate(t *testing.T) {
	cases := []struct {
		name    string
		json    string
		private bool
	}{
		{"private profile returns empty response", `{"response":{}}`, true},
		{"public profile without games", `{"response":{"game_count":0}}`, false},
		{"public profile with games", `{"response":{"game_count":1,"games":[{"appid":10,"playtime_forever":5}]}}`, false},
		{"games without game_count", `{"response":{"games":[{"appid":10,"playtime_forever":5}]}}`, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var r SteamGamesResponse
			require.NoError(t, json.Unmarshal([]byte(tc.json), &r))
			assert.Equal(t, tc.private, r.IsPrivate())
		})
	}
}
