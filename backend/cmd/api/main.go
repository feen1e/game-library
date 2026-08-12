package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/feen1e/game-library/backend/internal/auth"
	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatalf("Error loading .env file: %v", err)
		return
	}

	context := context.Background()

	databaseURL := os.Getenv("DATABASE_URL")
	pool, err := pgxpool.New(context, databaseURL)
	if err != nil {
		log.Fatalf("Unable to connect to database %v", err)
		return
	}
	defer pool.Close()

	err = pool.Ping(context)
	if err != nil {
		log.Fatalf("Database unreachable: %v", err)
		return
	}

	auth.InitializeProviders()
	dbQueries := database.New(pool)

	e := echo.New()

	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:     []string{"http://localhost:5173"},
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
		AllowCredentials: true,
	}))

	e.GET("/", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "Hello, World!"})
	})

	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	authHandler := &v1.AuthHandler{
		Pool: pool,
		DB:   dbQueries,
	}

	v1api := e.Group("/api/v1")
	v1api.GET("/auth/:provider", authHandler.Login)
	v1api.GET("/auth/:provider/callback", authHandler.Callback)

	if err := e.Start(":1323"); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
