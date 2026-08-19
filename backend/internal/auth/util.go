package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var sanitizeRegexp = regexp.MustCompile("[^a-z0-9_-]+")
var uuidRegexp = regexp.MustCompile("[^a-z0-9]+")

func GenerateUniqueUsername(gothNickname string, context context.Context, queries *database.Queries) string {
	base := sanitizeUsername(gothNickname)
	if !isUsernameTaken(base, context, queries) {
		return base
	}

	maxAttempts := 5
	for range maxAttempts {
		suffix := generateRandomSuffix(2)
		candidate := fmt.Sprintf("%s-%s", base, suffix)
		if !isUsernameTaken(candidate, context, queries) {
			return candidate
		}

	}
	return uuidRegexp.ReplaceAllString(uuid.New().String(), "")
}

func sanitizeUsername(username string) string {
	lower := strings.ToLower(username)
	sanitized := sanitizeRegexp.ReplaceAllString(lower, "")
	sanitized = strings.Trim(sanitized, "_-")

	if sanitized == "" {
		sanitized = "user"
	}

	if len(sanitized) > 15 {
		sanitized = sanitized[:15]
	}

	return sanitized
}

func generateRandomSuffix(length int) string {
	bytes := make([]byte, length)

	_, err := rand.Read(bytes)
	if err != nil {
		return "0000"
	}
	return hex.EncodeToString(bytes)
}

func isUsernameTaken(username string, context context.Context, queries *database.Queries) bool {
	_, err := queries.GetUserByUsername(context, username)
	return err != pgx.ErrNoRows
}
