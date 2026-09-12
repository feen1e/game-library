package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/feen1e/game-library/backend/internal/auth"
	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/handlers/middleware"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/feen1e/game-library/backend/internal/igdb"
	"github.com/feen1e/game-library/backend/internal/validators"
	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	echoMiddleware "github.com/labstack/echo/v5/middleware"
	"github.com/redis/go-redis/v9"
)

type RequestValidator struct {
	validator *validator.Validate
}

func (rv RequestValidator) Validate(i any) error {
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

	// initialize igdb, auth provider and echo
	igdbClientID := os.Getenv("IGDB_CLIENT_ID")
	igdbClientSecret := os.Getenv("IGDB_CLIENT_SECRET")
	igdbClient := igdb.NewClient(redisClient, igdbClientID, igdbClientSecret)

	auth.InitializeProviders()

	e := echo.New()

	v := validator.New()
	err = v.RegisterValidation("username", validators.ValidateUsername)
	if err != nil {
		log.Fatalf("Failed to register custom validator: %v", err)
	}

	e.Validator = &RequestValidator{validator: v}

	e.Use(echoMiddleware.RequestLogger())
	e.Use(echoMiddleware.Recover())
	e.Use(echoMiddleware.CORSWithConfig(echoMiddleware.CORSConfig{
		AllowOrigins:     []string{"http://localhost:5173"},
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
		AllowCredentials: true,
	}))

	authHandler := &v1.AuthHandler{
		Pool:        pool,
		DB:          dbQueries,
		RedisClient: redisClient,
	}

	gameHandler := &v1.GameHandler{
		DB:          dbQueries,
		RedisClient: redisClient,
		IGDB:        igdbClient,
	}

	logHandler := &v1.LogHandler{
		DB: dbQueries,
	}

	importHandler := &v1.ImportHandler{
		DB:   dbQueries,
		IGDB: igdbClient,
	}

	profileHandler := &v1.ProfileHandler{
		DB: dbQueries,
	}

	reviewHandler := &v1.ReviewHandler{
		DB: dbQueries,
	}

	authMiddleware := middleware.RequireAuth(redisClient)

	e.GET("/", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "Hello, World!"})
	}, authMiddleware) // middleware test

	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	v1api := e.Group("/api/v1")
	v1private := e.Group("/api/v1", authMiddleware)

	// auth
	v1api.GET("/auth/:provider", authHandler.SocialLogin)
	v1api.GET("/auth/:provider/callback", authHandler.Callback)
	v1api.POST("/auth/register", authHandler.Register)
	v1api.POST("/auth/login", authHandler.Login)
	v1api.POST("/auth/logout", authHandler.Logout)

	// games
	v1api.GET("/games/search", gameHandler.Search)
	v1api.GET("/games/:game_id", gameHandler.GetDetails)

	// logs
	v1private.POST("/me/logs", logHandler.UpsertLog)
	v1private.DELETE("/me/logs/:game_id", logHandler.DeleteLog)

	// imports
	v1private.POST("/me/import/steam", importHandler.ImportSteamGames)

	// profiles
	v1private.GET("/me", profileHandler.GetMyProfile)
	v1private.GET("/me/library", profileHandler.GetMyLibrary)
	v1private.GET("/profile/:username", profileHandler.GetProfile)
	v1private.GET("/profile/:username/library", profileHandler.GetLibrary)

	// ratings & reviews
	v1api.GET("/games/:game_id/ratings", reviewHandler.GetGameRatings)
	v1api.GET("/games/:game_id/reviews", reviewHandler.GetGameReviews)
	v1private.POST("/me/kudos/game/:review_game_id/review/:review_user_id", reviewHandler.GiveKudos)
	v1private.DELETE("/me/kudos/game/:review_game_id/review/:review_user_id", reviewHandler.RemoveKudos)

	if err := e.Start(":1323"); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
