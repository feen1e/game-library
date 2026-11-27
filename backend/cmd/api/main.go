package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/feen1e/game-library/backend/internal/auth"
	"github.com/feen1e/game-library/backend/internal/database"
	"github.com/feen1e/game-library/backend/internal/handlers/middleware"
	v1 "github.com/feen1e/game-library/backend/internal/handlers/v1"
	"github.com/feen1e/game-library/backend/internal/igdb"
	"github.com/feen1e/game-library/backend/internal/tasks"
	"github.com/feen1e/game-library/backend/internal/validators"
	"github.com/feen1e/game-library/backend/internal/workers"
	"github.com/go-playground/validator/v10"
	"github.com/hibiken/asynq"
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
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalf("Error loading .env file: %v", err)
	}

	ctx := context.Background()

	// initialize database
	databaseURL := os.Getenv("DATABASE_URL")
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("Unable to connect to database %v", err)
		return
	}
	defer pool.Close()

	err = pool.Ping(ctx)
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

	err = redisClient.Ping(ctx).Err()
	if err != nil {
		log.Fatalf("Redis unreachable: %v", err)
		return
	}

	// initialize igdb, auth provider and echo
	igdbClientID := os.Getenv("IGDB_CLIENT_ID")
	igdbClientSecret := os.Getenv("IGDB_CLIENT_SECRET")
	igdbClient := igdb.NewClient(redisClient, igdbClientID, igdbClientSecret)

	auth.InitializeProviders()

	asynqRedisOptions := asynq.RedisClientOpt{Addr: redisAddress}
	asynqClient := asynq.NewClient(asynqRedisOptions)
	defer func() {
		if err := asynqClient.Close(); err != nil {
			log.Printf("Warning: error while closing Asynq client: %v", err)
		}
	}()

	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:5173"
	}

	e := echo.New()

	v := validator.New()
	err = v.RegisterValidation("username", validators.ValidateUsername)
	if err != nil {
		log.Fatalf("Failed to register custom validator: %v", err)
	}

	e.Validator = &RequestValidator{validator: v}

	// Behind a reverse proxy the client address is read from X-Forwarded-For
	// Only enable behind a trusted proxy, otherwise it could be spoofed
	if os.Getenv("TRUST_PROXY_HEADERS") == "true" {
		e.IPExtractor = echo.ExtractIPFromXFFHeader()
	} else {
		e.IPExtractor = echo.ExtractIPDirect()
	}

	e.Use(echoMiddleware.RequestLogger())
	e.Use(echoMiddleware.Recover())
	e.Use(echoMiddleware.CORSWithConfig(echoMiddleware.CORSConfig{
		AllowOrigins:     []string{frontendURL},
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
		AllowCredentials: true,
	}))

	authHandler := &v1.AuthHandler{
		Pool:        pool,
		DB:          dbQueries,
		RedisClient: redisClient,
		FrontendURL: frontendURL,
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
		DB:          dbQueries,
		AsynqClient: asynqClient,
		RedisClient: redisClient,
	}

	profileHandler := &v1.ProfileHandler{
		DB: dbQueries,
	}

	reviewHandler := &v1.ReviewHandler{
		DB: dbQueries,
	}

	listHandler := &v1.ListHandler{
		DB:   dbQueries,
		Pool: pool,
	}

	followsHandler := &v1.FollowsHandler{
		DB: dbQueries,
	}

	authMiddleware := middleware.RequireAuth(redisClient)
	optionalAuthMiddleware := middleware.OptionalAuth(redisClient)

	var noLimit echo.MiddlewareFunc = func(next echo.HandlerFunc) echo.HandlerFunc { return next }
	apiLimit, loginLimit, registerLimit, credentialsLimit := noLimit, noLimit, noLimit, noLimit
	if os.Getenv("RATE_LIMIT_ENABLED") != "false" {
		apiLimit = middleware.RateLimit(redisClient, middleware.RateLimitConfig{
			Name: "api", Limit: 600, Window: time.Minute, Skipper: middleware.SkipNonAPI,
		})
		// protects passwords against guessing
		loginLimit = middleware.RateLimit(redisClient, middleware.RateLimitConfig{
			Name: "login", Limit: 10, Window: time.Minute,
		})
		registerLimit = middleware.RateLimit(redisClient, middleware.RateLimitConfig{
			Name: "register", Limit: 10, Window: time.Hour,
		})
		// endpoints verifying the current password of a logged-in user
		credentialsLimit = middleware.RateLimit(redisClient, middleware.RateLimitConfig{
			Name: "credentials", Limit: 10, Window: 15 * time.Minute,
		})
	}
	e.Use(apiLimit)

	// e.GET("/", func(c *echo.Context) error {
	// 	return c.JSON(http.StatusOK, map[string]string{"message": "Hello, World!"})
	// }, authMiddleware) // middleware test

	// used by the container health check
	e.GET("/health", func(c *echo.Context) error {
		ctx := c.Request().Context()
		if err := pool.Ping(ctx); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "database unavailable"})
		}
		if err := redisClient.Ping(ctx).Err(); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "redis unavailable"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	v1api := e.Group("/api/v1")
	v1requiredAuth := e.Group("/api/v1", authMiddleware)
	v1optionalAuth := e.Group("/api/v1", optionalAuthMiddleware)

	// auth
	v1api.GET("/auth/:provider", authHandler.SocialLogin)
	v1api.GET("/auth/:provider/callback", authHandler.Callback)
	v1api.POST("/auth/register", authHandler.Register, registerLimit)
	v1api.POST("/auth/login", authHandler.Login, loginLimit)
	v1api.POST("/auth/logout", authHandler.Logout)
	v1requiredAuth.POST("/me/credentials", authHandler.SetCredentials, credentialsLimit)
	v1requiredAuth.PATCH("/me/username", authHandler.ChangeUsername)
	v1requiredAuth.PATCH("/me/email", authHandler.ChangeEmail, credentialsLimit)
	v1requiredAuth.PATCH("/me/password", authHandler.ChangePassword, credentialsLimit)
	v1requiredAuth.DELETE("/me", authHandler.DeleteAccount, credentialsLimit)

	// games
	v1api.GET("/games/search", gameHandler.Search)
	v1api.GET("/games/:game_id", gameHandler.GetDetails)
	v1api.GET("/games/recent-releases", gameHandler.GetRecentReleases)
	v1api.GET("/games/upcoming-releases", gameHandler.GetUpcomingReleases)
	v1api.GET("/games/popular", gameHandler.GetPopularGames)

	// logs
	v1requiredAuth.POST("/me/logs", logHandler.UpsertLog)
	v1requiredAuth.DELETE("/me/logs/:game_id", logHandler.DeleteLog)
	v1requiredAuth.GET("/me/logs/:game_id", logHandler.GetLog)

	// imports
	v1requiredAuth.POST("/me/import/steam", importHandler.ImportSteamGames)
	v1requiredAuth.POST("/me/import/steam/wishlist", importHandler.ImportSteamWishlist)
	v1requiredAuth.GET("/me/import/steam/status", importHandler.GetSteamImportStatus)

	// profiles
	v1requiredAuth.GET("/me", profileHandler.GetMyProfile)
	v1requiredAuth.PATCH("/me/profile", profileHandler.UpdateProfile)
	v1requiredAuth.GET("/me/library", profileHandler.GetMyLibrary)
	v1requiredAuth.GET("/me/accounts", profileHandler.GetMyAuthInfo)
	v1requiredAuth.DELETE("/me/accounts/:provider", authHandler.UnlinkProvider)
	v1requiredAuth.GET("/me/library/recent", profileHandler.GetMyRecentLibrary)
	v1requiredAuth.GET("/me/lists/recent", profileHandler.GetMyRecentLists)
	v1requiredAuth.GET("/me/reviews/recent", profileHandler.GetMyRecentReviews)
	v1requiredAuth.GET("/me/reviews", profileHandler.GetMyReviews)

	v1optionalAuth.GET("/profile/:username", profileHandler.GetProfile)
	v1optionalAuth.GET("/profile/:username/library", profileHandler.GetLibrary)
	v1optionalAuth.GET("/profile/:username/favorites", listHandler.GetUserFavorites)
	v1optionalAuth.GET("/profile/:username/lists", listHandler.GetUserLists)
	v1optionalAuth.GET("/profile/:username/reviews", profileHandler.GetReviews)
	v1optionalAuth.GET("/profile/:username/library/recent", profileHandler.GetRecentLibrary)
	v1optionalAuth.GET("/profile/:username/lists/recent", profileHandler.GetRecentLists)
	v1optionalAuth.GET("/profile/:username/reviews/recent", profileHandler.GetRecentReviews)

	// ratings & reviews
	v1api.GET("/games/:game_id/ratings", reviewHandler.GetGameRatings)
	v1optionalAuth.GET("/games/:game_id/reviews", reviewHandler.GetGameReviews)
	v1requiredAuth.POST("/me/kudos/game/:review_game_id/review/:review_user_id", reviewHandler.GiveKudos)
	v1requiredAuth.DELETE("/me/kudos/game/:review_game_id/review/:review_user_id", reviewHandler.RemoveKudos)
	v1optionalAuth.GET("/reviews/popular", reviewHandler.GetPopularReviews)

	// lists and favorites
	v1api.GET("/lists/:list_id", listHandler.GetListDetails)
	v1requiredAuth.GET("/me/favorites", listHandler.GetMyFavorites)
	v1requiredAuth.PUT("/me/favorites", listHandler.SetMyFavorites)
	v1requiredAuth.GET("/me/lists", listHandler.GetMyLists)
	v1requiredAuth.POST("/me/lists", listHandler.CreateList)
	v1requiredAuth.PATCH("/me/lists/:list_id", listHandler.UpdateList)
	v1requiredAuth.DELETE("/me/lists/:list_id", listHandler.DeleteList)
	v1requiredAuth.POST("/me/lists/:list_id/games", listHandler.AddGameToList)
	v1requiredAuth.DELETE("/me/lists/:list_id/games/:game_id", listHandler.RemoveGameFromList)
	v1requiredAuth.PUT("/me/lists/:list_id/games/reorder", listHandler.ReorderListGames)

	// follows and feed
	v1requiredAuth.GET("/me/follow-stats", followsHandler.GetMyFollowStats)
	v1requiredAuth.GET("/me/followers", followsHandler.GetMyFollowers)
	v1requiredAuth.GET("/me/following", followsHandler.GetMyFollowing)
	v1optionalAuth.GET("/profile/:username/follow-stats", followsHandler.GetFollowStats)
	v1optionalAuth.GET("/profile/:username/followers", followsHandler.GetFollowers)
	v1optionalAuth.GET("/profile/:username/following", followsHandler.GetFollowing)
	v1requiredAuth.POST("/profile/:username/follow", followsHandler.FollowUser)
	v1requiredAuth.DELETE("/profile/:username/follow", followsHandler.UnfollowUser)
	v1requiredAuth.GET("/me/feed/recent", followsHandler.GetMyRecentFeed)
	v1requiredAuth.GET("/me/feed", followsHandler.GetMyFeed)

	asynqServer := asynq.NewServer(
		asynqRedisOptions,
		asynq.Config{
			Concurrency: 10,
		},
	)

	asynqMux := asynq.NewServeMux()
	steamProcessor := &workers.SteamImportProcessor{
		DB:          dbQueries,
		Pool:        pool,
		IGDB:        igdbClient,
		RedisClient: redisClient,
	}

	asynqMux.HandleFunc(tasks.TypeImportSteamGames, steamProcessor.ProcessTask)

	go func() {
		if err := asynqServer.Run(asynqMux); err != nil {
			log.Fatalf("could not run asynq server: %v", err)
		}
	}()

	if err := e.Start(":1323"); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
