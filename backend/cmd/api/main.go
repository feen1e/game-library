package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/feen1e/game-library/backend/internal/auth"
	"github.com/feen1e/game-library/backend/internal/database"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/redis/go-redis/v9"
)

type RequestValidator struct {
	validator *validator.Validate
}

func (rv RequestValidator) Validate(i interface{}) error {
	return rv.validator.Struct(i)
}

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatalf("Error loading .env file: %v", err)
		return
	}

	context := context.Background()

	// initialize database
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

	dbQueries := database.New(pool)

	// initialzie redis
	redisAddress := os.Getenv("REDIS_ADDRESS")
	redisClient := redis.NewClient(&redis.Options{
		Addr: redisAddress,
		DB:   0,
	})

	defer func() {
		err := redisClient.Close()
		if err != nil {
			log.Printf("Error closing Redis client: %v", err)
		}
	}()

	err = redisClient.Ping(context).Err()
	if err != nil {
		log.Fatalf("Redis unreachable: %v", err)
		return
	}

	// initialize auth provider and echo
	auth.InitializeProviders()

	e := echo.New()
	e.Validator = &RequestValidator{validator: validator.New()}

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
		Pool:        pool,
		DB:          dbQueries,
		RedisClient: redisClient,
	}

	v1api := e.Group("/api/v1")
	v1api.GET("/auth/:provider", authHandler.SocialLogin)
	v1api.GET("/auth/:provider/callback", authHandler.Callback)
	v1api.POST("/auth/register", authHandler.Register)
	v1api.POST("/auth/login", authHandler.Login)
	v1api.POST("/auth/logout", authHandler.Logout)

	if err := e.Start(":1323"); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
