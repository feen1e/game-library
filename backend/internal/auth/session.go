package auth

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
)

func CreateSession(c *echo.Context, redisClient *redis.Client, userID pgtype.UUID) error {
	session := generateUUID()

	b := userID.Bytes
	userIDString := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])

	// Redis - Key: "session:{session}" | Value: "userIDString"
	redisKey := fmt.Sprintf("session:%s", session)
	err := redisClient.Set(c.Request().Context(), redisKey, userIDString, 7*24*time.Hour).Err()

	if err != nil {
		return fmt.Errorf("failed to save session in Redis: %s", err)
	}

	c.SetCookie(&http.Cookie{
		Name:     "session_id",
		Value:    session,
		Path:     "/",
		Expires:  time.Now().Add(7 * 24 * time.Hour),
		HttpOnly: true,
		Secure:   os.Getenv("ENV") == "production",
		SameSite: http.SameSiteLaxMode,
	})

	return nil
}

func generateUUID() string {
	sessionUUID := []byte(uuidRegexp.ReplaceAllString(uuid.New().String(), ""))
	return base64.URLEncoding.EncodeToString(sessionUUID)
}
