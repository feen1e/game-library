package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"
)

const (
	SessionCookieName = "session_id"
	SessionTTL        = 7 * 24 * time.Hour
)

func isProduction() bool {
	return os.Getenv("ENV") == "production"
}

// ClearSessionCookie removes the session cookie from the browser
func ClearSessionCookie(c *echo.Context) {
	c.SetCookie(&http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isProduction(),
		SameSite: http.SameSiteLaxMode,
	})
}

func CreateSession(c *echo.Context, redisClient *redis.Client, userID pgtype.UUID) error {
	session := generateUUID()

	b := userID.Bytes
	userIDString := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])

	// Redis - Key: "session:{session}" | Value: "userIDString"
	// Redis - Key: "user_sessions:{userIDString}" | Set of the user's session ids
	ctx := c.Request().Context()
	pipe := redisClient.TxPipeline()
	pipe.Set(ctx, sessionKey(session), userIDString, SessionTTL)
	pipe.SAdd(ctx, userSessionsKey(userIDString), session)
	pipe.Expire(ctx, userSessionsKey(userIDString), SessionTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("failed to save session in Redis: %w", err)
	}

	c.SetCookie(&http.Cookie{
		Name:     SessionCookieName,
		Value:    session,
		Path:     "/",
		Expires:  time.Now().Add(SessionTTL),
		HttpOnly: true,
		Secure:   isProduction(),
		SameSite: http.SameSiteLaxMode,
	})

	return nil
}

func generateUUID() string {
	sessionUUID := []byte(uuidRegexp.ReplaceAllString(uuid.New().String(), ""))
	return base64.URLEncoding.EncodeToString(sessionUUID)
}

func sessionKey(session string) string {
	return "session:" + session
}

func userSessionsKey(userID string) string {
	return "user_sessions:" + userID
}

// DeleteSession removes a single session (logout)
func DeleteSession(ctx context.Context, redisClient *redis.Client, session string) error {
	userID, err := redisClient.Get(ctx, sessionKey(session)).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}

	pipe := redisClient.TxPipeline()
	pipe.Del(ctx, sessionKey(session))
	if userID != "" {
		pipe.SRem(ctx, userSessionsKey(userID), session)
	}
	_, err = pipe.Exec(ctx)
	return err
}

// DeleteUserSessions removes all sessions of the user except the one passed in keepSession
func DeleteUserSessions(ctx context.Context, redisClient *redis.Client, userID string, keepSession string) error {
	sessions, err := redisClient.SMembers(ctx, userSessionsKey(userID)).Result()
	if err != nil {
		return err
	}

	pipe := redisClient.TxPipeline()
	for _, session := range sessions {
		if session == keepSession {
			continue
		}
		pipe.Del(ctx, sessionKey(session))
		pipe.SRem(ctx, userSessionsKey(userID), session)
	}
	if keepSession == "" {
		pipe.Del(ctx, userSessionsKey(userID))
	}
	_, err = pipe.Exec(ctx)
	return err
}
