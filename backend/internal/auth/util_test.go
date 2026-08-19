package auth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeUsername(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"Normal name", "Alex", "alex"},
		{"With spaces", "Alex G", "alexg"},
		{"With invalid characters", "alex!g@", "alexg"},
		{"Trims underscores and hyphens", "-alex_g_", "alex_g"},
		{"Empty string fallback", "", "user"},
		{"Empty after sanitize fallback", "!@#", "user"},
		{"Truncates over 15 characters", "this_is_a_very_long_username", "this_is_a_very_"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := sanitizeUsername(tc.input)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestGenerateRandomSuffix(t *testing.T) {
	result := generateRandomSuffix(2)
	assert.Len(t, result, 4)

	result2 := generateRandomSuffix(2)
	assert.NotEqual(t, result, result2, "Suffixes should be random")
}
