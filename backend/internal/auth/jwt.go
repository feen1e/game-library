package auth

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
)

func GenerateJWT(userID pgtype.UUID) (string, error) {
	// Convert pgtype.UUID to string
	b := userID.Bytes
	uuidString := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])

	claims := jwt.MapClaims{
		"sub": uuidString,                                // subject
		"exp": time.Now().Add(24 * time.Hour * 7).Unix(), // expiration
		"iat": time.Now().Unix(),                         // issued at
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return "", errors.New("FATAL: JWT_SECRET environmental variable is not set")
	}

	return token.SignedString([]byte(secret))
}

func SetJWTCookie(c *echo.Context, userID pgtype.UUID) error {
	token, err := GenerateJWT(userID)
	if err != nil {
		return fmt.Errorf("failed to generate JWT: %v", err)
	}
	c.SetCookie(&http.Cookie{
		Name:     "session_token",
		Value:    token,
		Path:     "/",
		Expires:  time.Now().Add(24 * time.Hour * 7),
		HttpOnly: true,
		Secure:   false, //os.Getenv("ENV") == "production",
		SameSite: http.SameSiteLaxMode,
	})

	return nil
}
