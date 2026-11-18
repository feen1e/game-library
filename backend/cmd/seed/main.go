// Plik wyegenrowany przez sztuczną inteligencję
//
// Command seed fills the development database with sample data, so every feature of the application
// can be tried out: libraries with all statuses (large enough for pagination), ratings, reviews with
// kudos and spoilers, lists, favorite games, follows, linked identity providers and guest-visible profiles.
//
// Games are fetched from IGDB (the most rated games), so covers and game details pages work.
// All seeded users share the password printed at the end.
//
// When STEAM_API_KEY is set, the command also checks a list of public Steam profiles of Valve employees
// (linked from valvesoftware.com/en/people) and creates a user with an empty library for every profile
// whose games are public, so the Steam import (library and wishlist) can be tested on real data.
//
// Usage (from the backend directory):
//
//	go run ./cmd/seed -reset
//
// Flags:
//
//	-reset      remove all users and games first (and their sessions, import statuses in Redis)
//	-games N    number of games fetched from IGDB (default 150, max 500)
//	-users N    total number of users, including the named ones (default 40)
//	-seed N     random seed; the same seed and games give the same data (default 2026)
//	-no-steam   skip checking the public Steam profiles
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/feen1e/game-library/backend/internal/igdb"
	"github.com/feen1e/game-library/backend/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
)

// SeedPassword is the password of every seeded user with local credentials.
const SeedPassword = "dev-password-2026"

const steamSource = 1 // IGDB external_game_source of Steam

type seedGame struct {
	id         int64
	title      string
	coverID    string
	steamAppID int64 // 0 when the game is not on Steam
	quality    int   // average rating the game "deserves", used to generate believable ratings
}

type seedUser struct {
	id          string
	username    string
	email       string
	bio         string
	role        string
	hasPassword bool
	providers   []string // "google" and/or "steam"
	librarySize int      // -1 = random
	listCount   int      // -1 = random
	steamID     string   // real SteamID64 of the linked Steam account; empty = fake identifier
	createdAt   time.Time
}

type seedLog struct {
	userID    string
	gameID    int64
	status    string
	rating    *int16
	review    *string
	playtime  float64
	spoiler   bool
	createdAt time.Time
	updatedAt time.Time
}

func main() {
	reset := flag.Bool("reset", false, "remove all users and games before seeding")
	gameCount := flag.Int("games", 150, "number of games fetched from IGDB (max 500)")
	userCount := flag.Int("users", 40, "total number of users")
	randomSeed := flag.Uint64("seed", 2026, "random seed")
	noSteam := flag.Bool("no-steam", false, "skip checking the public Steam profiles")
	flag.Parse()

	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalf("Error loading .env file: %v", err)
	}
	if os.Getenv("ENV") == "production" {
		log.Fatal("Refusing to seed: ENV is set to production")
	}
	if *gameCount < 20 || *gameCount > 500 {
		log.Fatal("-games must be between 20 and 500")
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("Unable to connect to database: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("Database unreachable: %v", err)
	}

	redisClient := redis.NewClient(&redis.Options{Addr: os.Getenv("REDIS_ADDRESS")})
	defer func() { _ = redisClient.Close() }()
	if err := redisClient.Ping(ctx).Err(); err != nil {
		log.Fatalf("Redis unreachable: %v", err)
	}

	r := rand.New(rand.NewPCG(*randomSeed, *randomSeed^0x5eed))

	igdbClient := igdb.NewClient(redisClient, os.Getenv("IGDB_CLIENT_ID"), os.Getenv("IGDB_CLIENT_SECRET"))
	log.Printf("Fetching %d games from IGDB...", *gameCount)
	games, err := fetchGames(ctx, igdbClient, *gameCount, r)
	if err != nil {
		log.Fatalf("Failed to fetch games from IGDB: %v", err)
	}
	log.Printf("Fetched %d games", len(games))

	passwordHash, err := argon2id.CreateHash(SeedPassword, argon2id.DefaultParams)
	if err != nil {
		log.Fatalf("Failed to hash the password: %v", err)
	}

	var steamProfiles []steamProfile
	if apiKey := os.Getenv("STEAM_API_KEY"); apiKey != "" && !*noSteam {
		log.Printf("Checking %d public Steam profiles...", len(steamCandidates))
		steamProfiles = discoverSteamProfiles(ctx, apiKey)
		log.Printf("Found %d Steam profiles with public games", len(steamProfiles))
	} else {
		log.Print("Skipping Steam profiles (STEAM_API_KEY is not set or -no-steam was used)")
	}

	users := buildUsers(*userCount, steamProfiles, r)
	logs := buildLogs(users, games, r)
	lists := buildLists(users, logs, games, r)

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Fatalf("Failed to start a transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if *reset {
		log.Print("Removing existing users and games...")
		if _, err := tx.Exec(ctx, "TRUNCATE users, games CASCADE"); err != nil {
			log.Fatalf("Failed to reset the database: %v", err)
		}
	}

	steps := []struct {
		name string
		run  func() error
	}{
		{"games", func() error { return insertGames(ctx, tx, games) }},
		{"users", func() error { return insertUsers(ctx, tx, users, passwordHash) }},
		{"linked accounts", func() error { return insertAccounts(ctx, tx, users) }},
		{"library entries and reviews", func() error { return insertLogs(ctx, tx, logs) }},
		{"kudos", func() error { return insertKudos(ctx, tx, users, logs, r) }},
		{"follows", func() error { return insertFollows(ctx, tx, users, r) }},
		{"lists", func() error { return insertLists(ctx, tx, lists) }},
		{"favorite games", func() error { return insertFavorites(ctx, tx, users, logs) }},
	}
	for _, step := range steps {
		if err := step.run(); err != nil {
			log.Fatalf("Failed to insert %s: %v", step.name, err)
		}
		log.Printf("Inserted %s", step.name)
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("Failed to commit: %v", err)
	}

	if *reset {
		// sessions and import statuses of the removed users are no longer valid
		for _, pattern := range []string{"session:*", "user_sessions:*", "import:steam:*"} {
			if err := deleteRedisKeys(ctx, redisClient, pattern); err != nil {
				log.Printf("Warning: failed to remove Redis keys %s: %v", pattern, err)
			}
		}
	}

	reviewCount := 0
	for _, l := range logs {
		if l.review != nil {
			reviewCount++
		}
	}

	fmt.Println()
	fmt.Printf("Seeded %d games, %d users, %d library entries, %d reviews, %d lists.\n",
		len(games), len(users), len(logs), reviewCount, len(lists))
	fmt.Println()
	fmt.Printf("Password of every user with local credentials: %s\n", SeedPassword)
	fmt.Println("Useful accounts (log in with username or email):")
	fmt.Println("  demo        admin, large library (pagination), lists, favorites, Google and Steam linked")
	fmt.Println("  alice, bob  regular users with reviews, lists and follows")
	fmt.Println("  newbie      empty library, no lists, follows nobody (empty states)")
	fmt.Println("  googlesteam no password, Google and Steam linked (one provider can be unlinked)")
	fmt.Println("  steamonly   no password, only Steam linked (unlinking is refused)")
	fmt.Println("The linked Google accounts and the Steam accounts of the users above are fake: signing in")
	fmt.Println("through Google or Steam and the Steam import do not work for them.")

	if len(steamProfiles) > 0 {
		fmt.Println()
		fmt.Println("Users linked to real public Steam profiles (empty library, use Settings > Steam sync):")
		for _, p := range steamProfiles {
			wishlist := "private or empty"
			if p.wishlistCount > 0 {
				wishlist = strconv.Itoa(p.wishlistCount)
			}
			fmt.Printf("  %-24s %s, %d games, wishlist: %s\n", p.username(), p.label, p.gameCount, wishlist)
		}
	}
}

// fetchGames downloads the most rated main games with a cover from IGDB.
func fetchGames(ctx context.Context, client *igdb.Client, count int, r *rand.Rand) ([]seedGame, error) {
	query := fmt.Sprintf(`
		fields id, name, cover.image_id, external_games.external_game_source, external_games.uid;
		where cover != null & game_type = 0 & version_parent = null & total_rating_count > 100;
		sort total_rating_count desc;
		limit %d;
	`, count)

	rawJSON, err := client.Post(ctx, "games", query)
	if err != nil {
		return nil, err
	}

	var igdbGames []models.IGDBGame
	if err := json.Unmarshal(rawJSON, &igdbGames); err != nil {
		return nil, fmt.Errorf("unexpected IGDB response: %w", err)
	}
	if len(igdbGames) < 20 {
		return nil, fmt.Errorf("IGDB returned only %d games", len(igdbGames))
	}

	usedSteamIDs := map[int64]bool{}
	games := make([]seedGame, 0, len(igdbGames))
	for _, g := range igdbGames {
		game := seedGame{
			id:      g.ID,
			title:   g.Name,
			coverID: g.Cover.ImageID,
			quality: 5 + r.IntN(5), // 5..9
		}
		for _, ext := range g.ExternalGames {
			if ext.GameSource != steamSource {
				continue
			}
			// steam_app_id is unique, so an app id shared by two games is stored only once
			if appID, err := strconv.ParseInt(ext.UID, 10, 64); err == nil && !usedSteamIDs[appID] {
				game.steamAppID = appID
				usedSteamIDs[appID] = true
			}
			break
		}
		games = append(games, game)
	}
	return games, nil
}

func buildUsers(total int, steamProfiles []steamProfile, r *rand.Rand) []seedUser {
	now := time.Now()
	named := []seedUser{
		{username: "demo", role: "admin", hasPassword: true, providers: []string{"google", "steam"},
			librarySize: 110, listCount: 5,
			bio: "Demo account of the game library. Mostly RPGs, metroidvanias and anything with a good story."},
		{username: "alice", bio: "Completionist. If it has achievements, I will get all of them."},
		{username: "bob", bio: "Shooters on weekdays, strategy games on weekends."},
		{username: "carol", bio: "Indie games enjoyer. Short, weird and beautiful is my favorite genre."},
		{username: "dave", bio: "Retro collector and speedrun watcher."},
		{username: "erin", bio: "Cozy games and long open worlds."},
		{username: "frank", bio: "I play everything badly but with great enthusiasm."},
		{username: "grace", bio: "Soulslike veteran. Git gud, then write a review."},
		{username: "heidi", bio: ""},
		{username: "ivan", bio: "Backlog: infinite. Time: none."},
		{username: "judy", bio: "Puzzle and narrative games. Reviews may contain feelings."},
		{username: "newbie", bio: "", librarySize: 0, listCount: 0},
		{username: "googlesteam", hasPassword: false, providers: []string{"google", "steam"},
			bio: "Signs in only with Google or Steam."},
		{username: "steamonly", hasPassword: false, providers: []string{"steam"},
			bio: "Signs in only with Steam."},
	}

	users := make([]seedUser, 0, max(total, len(named)))
	for i := range named {
		u := named[i]
		if u.username != "newbie" && u.username != "demo" {
			u.librarySize, u.listCount = -1, -1
		}
		if u.username != "googlesteam" && u.username != "steamonly" {
			u.hasPassword = true
		}
		users = append(users, u)
	}
	// users for testing the Steam import; they do not count towards -users
	for _, p := range steamProfiles {
		users = append(users, seedUser{
			username:    p.username(),
			bio:         "Linked to the public Steam profile of " + p.label + ". Import the library in Settings.",
			hasPassword: true,
			providers:   []string{"steam"},
			steamID:     p.steamID,
			librarySize: 0,
			listCount:   0,
		})
	}
	generated := total - len(named)
	for i := 1; i <= generated; i++ {
		users = append(users, seedUser{
			username:    fmt.Sprintf("player%02d", i),
			hasPassword: true,
			librarySize: -1,
			listCount:   -1,
		})
	}

	for i := range users {
		users[i].id = uuid.NewString()
		users[i].email = users[i].username + "@example.com"
		if users[i].role == "" {
			users[i].role = "user"
		}
		users[i].createdAt = now.Add(-randomDuration(r, 200*24*time.Hour, 400*24*time.Hour))
	}
	return users
}

var statusWeights = []struct {
	status string
	weight int
}{
	{"backlog", 22}, {"playing", 8}, {"played", 18}, {"completed", 22},
	{"retired", 4}, {"shelved", 7}, {"dropped", 7}, {"wishlist", 12},
}

func pickStatus(r *rand.Rand) string {
	total := 0
	for _, s := range statusWeights {
		total += s.weight
	}
	n := r.IntN(total)
	for _, s := range statusWeights {
		if n < s.weight {
			return s.status
		}
		n -= s.weight
	}
	return "backlog"
}

// playtimeRange returns the range of hours played for a status.
func playtimeRange(status string) (float64, float64) {
	switch status {
	case "playing":
		return 1, 40
	case "played":
		return 2, 60
	case "completed":
		return 8, 120
	case "retired":
		return 60, 900
	case "shelved", "dropped":
		return 0.5, 12
	default: // backlog, wishlist
		return 0, 0
	}
}

func buildLogs(users []seedUser, games []seedGame, r *rand.Rand) []seedLog {
	now := time.Now()
	var logs []seedLog

	for _, u := range users {
		size := u.librarySize
		if size < 0 {
			size = 12 + r.IntN(55)
		}
		size = min(size, len(games))

		for _, gi := range pickGameIndexes(len(games), size, r) {
			game := games[gi]
			status := pickStatus(r)

			// 40% of the entries were changed in the last 30 days (popular games, feed)
			var age time.Duration
			if r.IntN(100) < 40 {
				age = randomDuration(r, time.Hour, 30*24*time.Hour)
			} else {
				age = randomDuration(r, 30*24*time.Hour, 180*24*time.Hour)
			}
			updatedAt := now.Add(-age)
			if updatedAt.Before(u.createdAt) {
				updatedAt = u.createdAt.Add(time.Hour)
			}
			createdAt := updatedAt.Add(-randomDuration(r, 0, 60*24*time.Hour))
			if createdAt.Before(u.createdAt) {
				createdAt = u.createdAt
			}

			entry := seedLog{
				userID:    u.id,
				gameID:    game.id,
				status:    status,
				createdAt: createdAt,
				updatedAt: updatedAt,
			}

			if low, high := playtimeRange(status); high > 0 {
				entry.playtime = math.Round((low+r.Float64()*(high-low))*10) / 10
			}

			if status != "backlog" && status != "wishlist" && r.IntN(100) < 75 {
				rating := game.quality + r.IntN(5) - 2
				if status == "dropped" {
					rating -= 3
				}
				rating = min(max(rating, 1), 10)
				value := int16(rating)
				entry.rating = &value

				if r.IntN(100) < 40 {
					text, spoiler := pickReview(rating, r)
					entry.review = &text
					entry.spoiler = spoiler
				}
			}

			logs = append(logs, entry)
		}
	}
	return logs
}

// pickGameIndexes picks unique games, favoring the most rated ones (first in the list),
// so popular games have many players and ratings.
func pickGameIndexes(gameCount, size int, r *rand.Rand) []int {
	picked := make(map[int]bool, size)
	result := make([]int, 0, size)
	for len(result) < size {
		i := int(float64(gameCount) * math.Pow(r.Float64(), 1.7))
		if i >= gameCount || picked[i] {
			// fall back to a uniformly random game, so large libraries do not loop for long
			i = r.IntN(gameCount)
			if picked[i] {
				continue
			}
		}
		picked[i] = true
		result = append(result, i)
	}
	return result
}

var positiveReviews = []string{
	"One of the best games I have ever played. The world is full of small details and every hour felt worth it.",
	"Fantastic pacing from start to finish. I finished it in a week because I could not put it down.",
	"The soundtrack alone is worth the price. Combined with the art direction it is an unforgettable experience.",
	"Great mechanics that keep getting deeper. By the end I was doing things I did not think were possible at the start.",
	"Rarely do I care about characters this much. The writing is sharp, funny and surprisingly emotional.",
	"Excellent level design. Every area teaches you something new without ever holding your hand.",
	"A masterpiece. I have already started a second playthrough.",
	"Polished, generous and fun. Exactly what I wanted after a long week.",
}

var mixedReviews = []string{
	"Solid game with a great first half, but the last few hours drag on for too long.",
	"I liked the combat a lot, the story not so much. Worth playing on sale.",
	"Beautiful to look at, but the side content is repetitive. Stick to the main quest.",
	"Good ideas, uneven execution. Some sections are brilliant, others are a chore.",
	"Fun with friends, much less so alone.",
	"The difficulty spikes are rough, but beating them felt amazing.",
}

var negativeReviews = []string{
	"Could not get into it. The controls feel sluggish and the opening hours are slow.",
	"Too many bugs on release, I gave up after the third crash.",
	"Overhyped. It is not bad, it is just not for me.",
	"The grind ruined it for me. I stopped when progress started to feel like a second job.",
}

var spoilerReviews = []string{
	"The final twist completely changes how you see the first chapter. I did not see it coming at all.",
	"I was not ready for what happens to the main character at the end of act two.",
}

// pickReview returns a review text matching the rating and whether it contains spoilers.
func pickReview(rating int, r *rand.Rand) (string, bool) {
	if r.IntN(100) < 10 {
		return spoilerReviews[r.IntN(len(spoilerReviews))], true
	}
	switch {
	case rating >= 8:
		return positiveReviews[r.IntN(len(positiveReviews))], false
	case rating >= 5:
		return mixedReviews[r.IntN(len(mixedReviews))], false
	default:
		return negativeReviews[r.IntN(len(negativeReviews))], false
	}
}

type seedList struct {
	id          string
	userID      string
	title       string
	description string
	gameIDs     []int64
	createdAt   time.Time
}

var listTemplates = []struct{ title, description string }{
	{"All-time favorites", "The games I keep coming back to."},
	{"Best stories", "Games worth playing for the writing alone."},
	{"Cozy evenings", "Relaxing games for the end of a long day."},
	{"To play next", "Next up from the backlog, in this order."},
	{"Hardest games I finished", "Pain, suffering and eventually victory."},
	{"Great soundtracks", ""},
	{"Short but sweet", "Can be finished in a weekend."},
	{"Couch co-op", "Games to play with friends on one screen."},
}

func buildLists(users []seedUser, logs []seedLog, games []seedGame, r *rand.Rand) []seedList {
	libraries := map[string][]int64{}
	for _, l := range logs {
		libraries[l.userID] = append(libraries[l.userID], l.gameID)
	}

	now := time.Now()
	var lists []seedList
	for _, u := range users {
		count := u.listCount
		if count < 0 {
			count = r.IntN(4)
		}
		for _, ti := range r.Perm(len(listTemplates))[:min(count, len(listTemplates))] {
			library := libraries[u.id]
			size := 4 + r.IntN(12)

			seen := map[int64]bool{}
			var gameIDs []int64
			for _, i := range r.Perm(len(library)) {
				if len(gameIDs) >= size {
					break
				}
				gameIDs = append(gameIDs, library[i])
				seen[library[i]] = true
			}
			// lists can also contain games outside the library
			for len(gameIDs) < size {
				id := games[r.IntN(len(games))].id
				if !seen[id] {
					seen[id] = true
					gameIDs = append(gameIDs, id)
				}
			}

			lists = append(lists, seedList{
				id:          uuid.NewString(),
				userID:      u.id,
				title:       listTemplates[ti].title,
				description: listTemplates[ti].description,
				gameIDs:     gameIDs,
				createdAt:   now.Add(-randomDuration(r, time.Hour, 120*24*time.Hour)),
			})
		}
	}
	return lists
}

func insertGames(ctx context.Context, tx pgx.Tx, games []seedGame) error {
	batch := &pgx.Batch{}
	for _, g := range games {
		var steamAppID *int64
		if g.steamAppID != 0 {
			steamAppID = &g.steamAppID
		}
		batch.Queue(`
			INSERT INTO games (id, title, cover_id, steam_app_id)
			VALUES ($1, $2, NULLIF($3, ''), $4)
			ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title, cover_id = EXCLUDED.cover_id`,
			g.id, g.title, g.coverID, steamAppID)
	}
	return tx.SendBatch(ctx, batch).Close()
}

func insertUsers(ctx context.Context, tx pgx.Tx, users []seedUser, passwordHash string) error {
	batch := &pgx.Batch{}
	for _, u := range users {
		var hash *string
		if u.hasPassword {
			hash = &passwordHash
		}
		batch.Queue(`
			INSERT INTO users (id, username, email, password_hash, bio, role, created_at, updated_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6::role, $7, $7)`,
			u.id, u.username, u.email, hash, u.bio, u.role, u.createdAt)
	}
	return tx.SendBatch(ctx, batch).Close()
}

func insertAccounts(ctx context.Context, tx pgx.Tx, users []seedUser) error {
	batch := &pgx.Batch{}
	for i, u := range users {
		for _, provider := range u.providers {
			// fake identifiers: they only show up as linked accounts in the settings
			providerUserID := fmt.Sprintf("seed-%s-%d", provider, i)
			if provider == "steam" {
				providerUserID = u.steamID
				if providerUserID == "" {
					providerUserID = strconv.FormatInt(76561190000000000+int64(i), 10)
				}
			}
			batch.Queue(`
				INSERT INTO accounts (user_id, provider, provider_user_id, created_at)
				VALUES ($1::uuid, $2::auth_provider, $3, $4)`,
				u.id, provider, providerUserID, u.createdAt)
		}
	}
	return tx.SendBatch(ctx, batch).Close()
}

func insertLogs(ctx context.Context, tx pgx.Tx, logs []seedLog) error {
	batch := &pgx.Batch{}
	for _, l := range logs {
		batch.Queue(`
			INSERT INTO user_logs
				(user_id, game_id, status, rating, review, playtime, contains_spoiler, created_at, updated_at)
			VALUES ($1::uuid, $2, $3::log_status, $4, $5, $6, $7, $8, $9)`,
			l.userID, l.gameID, l.status, l.rating, l.review, l.playtime, l.spoiler, l.createdAt, l.updatedAt)
	}
	return tx.SendBatch(ctx, batch).Close()
}

func insertKudos(ctx context.Context, tx pgx.Tx, users []seedUser, logs []seedLog, r *rand.Rand) error {
	batch := &pgx.Batch{}
	for _, l := range logs {
		if l.review == nil {
			continue
		}
		// most reviews get a few kudos, some get many, so sorting by kudos is visible
		count := r.IntN(4)
		if r.IntN(100) < 20 {
			count = 5 + r.IntN(15)
		}
		for _, ui := range r.Perm(len(users))[:min(count, len(users))] {
			if users[ui].id == l.userID {
				continue
			}
			batch.Queue(`
				INSERT INTO review_kudos (user_id, review_user_id, review_game_id, created_at)
				VALUES ($1::uuid, $2::uuid, $3, $4)`,
				users[ui].id, l.userID, l.gameID, l.updatedAt.Add(randomDuration(r, time.Minute, 72*time.Hour)))
		}
	}
	return tx.SendBatch(ctx, batch).Close()
}

func insertFollows(ctx context.Context, tx pgx.Tx, users []seedUser, r *rand.Rand) error {
	now := time.Now()
	follows := map[[2]int]bool{}

	for i, u := range users {
		if u.username == "newbie" {
			continue
		}
		count := 3 + r.IntN(10)
		if u.username == "demo" {
			count = 15
		}
		for _, j := range r.Perm(len(users))[:min(count, len(users))] {
			if j != i {
				follows[[2]int{i, j}] = true
			}
		}
		// demo has many followers, so the followers pages are paginated
		if u.username != "demo" && r.IntN(100) < 70 {
			follows[[2]int{i, 0}] = true
		}
	}

	batch := &pgx.Batch{}
	for pair := range follows {
		batch.Queue(`
			INSERT INTO followers (follower_id, following_id, created_at)
			VALUES ($1::uuid, $2::uuid, $3)`,
			users[pair[0]].id, users[pair[1]].id, now.Add(-randomDuration(r, time.Hour, 150*24*time.Hour)))
	}
	return tx.SendBatch(ctx, batch).Close()
}

func insertLists(ctx context.Context, tx pgx.Tx, lists []seedList) error {
	batch := &pgx.Batch{}
	for _, l := range lists {
		batch.Queue(`
			INSERT INTO lists (id, user_id, title, description, created_at, updated_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $5)`,
			l.id, l.userID, l.title, l.description, l.createdAt)
		for position, gameID := range l.gameIDs {
			batch.Queue(`
				INSERT INTO list_games (list_id, game_id, order_index, created_at)
				VALUES ($1::uuid, $2, $3, $4)`,
				l.id, gameID, position, l.createdAt)
		}
	}
	return tx.SendBatch(ctx, batch).Close()
}

// insertFavorites picks up to five of the best rated games of each user.
func insertFavorites(ctx context.Context, tx pgx.Tx, users []seedUser, logs []seedLog) error {
	best := map[string][]seedLog{}
	for _, l := range logs {
		if l.rating != nil && *l.rating >= 8 {
			best[l.userID] = append(best[l.userID], l)
		}
	}

	batch := &pgx.Batch{}
	for _, u := range users {
		candidates := best[u.id]
		for position := 1; position <= min(5, len(candidates)); position++ {
			batch.Queue(`
				INSERT INTO user_favorites (user_id, game_id, position)
				VALUES ($1::uuid, $2, $3)`,
				u.id, candidates[position-1].gameID, position)
		}
	}
	return tx.SendBatch(ctx, batch).Close()
}

func deleteRedisKeys(ctx context.Context, client *redis.Client, pattern string) error {
	iter := client.Scan(ctx, 0, pattern, 200).Iterator()
	for iter.Next(ctx) {
		if err := client.Del(ctx, iter.Val()).Err(); err != nil {
			return err
		}
	}
	return iter.Err()
}

// randomDuration returns a random duration in [low, high).
func randomDuration(r *rand.Rand, low, high time.Duration) time.Duration {
	if high <= low {
		return low
	}
	return low + time.Duration(r.Int64N(int64(high-low)))
}

// steamCandidates are public Steam profiles of Valve employees, linked from
// https://www.valvesoftware.com/en/people. A value is either a SteamID64 or a custom profile URL name.
// Whether their games and wishlists are public is checked every time the command runs.
var steamCandidates = []struct{ label, id string }{
	{"Sean Vanaman", "76561198009246617"},
	{"Jeremy Selan", "76561198041710321"},
	{"Alden Kroll", "alden"},
	{"Pierre-Loup Griffais", "plagman"},
	{"Al Farnsworth", "afarnsworth"},
	{"John Schoenick", "tehjill"},
	{"Dave Kircher", "them"},
	{"Phil Co", "philco"},
	{"Matt Rhoten", "mrhoten"},
	{"Eddie Parker", "eddieparker"},
	{"Thiago Vidotto", "tvidotto"},
	{"Johnny Deng", "diredesire"},
	{"Michael Baseflug", "theflug"},
	{"Martin Otten", "martino"},
	{"Matthew An", "anster"},
	{"Sahil Dhanju", "Vatyx"},
	{"Ria Hu", "shirafaye"},
	{"Nathan Kinnick", "etecoon3"},
	{"Steve Cardinali", "scardin3"},
	{"Adil Sardar", "adils_valve"},
}

type steamProfile struct {
	label         string
	steamID       string
	gameCount     int
	wishlistCount int
}

// username returns the username of the seeded user linked to the profile, e.g. "steam-alden-kroll".
func (p steamProfile) username() string {
	name := strings.ToLower(strings.ReplaceAll(p.label, " ", "-"))
	return "steam-" + strings.Map(func(c rune) rune {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			return c
		}
		return -1
	}, name)
}

// discoverSteamProfiles returns the candidates whose owned games are public.
// Failures are only logged, because the Steam profiles are an optional part of the seed.
func discoverSteamProfiles(ctx context.Context, apiKey string) []steamProfile {
	client := &http.Client{Timeout: 15 * time.Second}
	var profiles []steamProfile

	for _, c := range steamCandidates {
		steamID := c.id
		if !isSteamID64(steamID) {
			var resolved struct {
				Response struct {
					SteamID string `json:"steamid"`
					Success int    `json:"success"`
				} `json:"response"`
			}
			err := steamGet(ctx, client, "https://api.steampowered.com/ISteamUser/ResolveVanityURL/v1/",
				url.Values{"key": {apiKey}, "vanityurl": {c.id}}, &resolved)
			if err != nil {
				log.Printf("  %s: failed to resolve the profile (%v)", c.label, err)
				continue
			}
			if resolved.Response.Success != 1 {
				log.Printf("  %s: profile not found, skipped", c.label)
				continue
			}
			steamID = resolved.Response.SteamID
		}

		var owned models.SteamGamesResponse
		err := steamGet(ctx, client, "https://api.steampowered.com/IPlayerService/GetOwnedGames/v0001/",
			url.Values{"key": {apiKey}, "steamid": {steamID}, "include_played_free_games": {"1"}}, &owned)
		if err != nil {
			log.Printf("  %s: failed to fetch games (%v)", c.label, err)
			continue
		}
		if owned.IsPrivate() || len(owned.Response.Games) == 0 {
			log.Printf("  %s: games are private or empty, skipped", c.label)
			continue
		}

		var wishlist models.SteamWishlistResponse
		if err := steamGet(ctx, client, "https://api.steampowered.com/IWishlistService/GetWishlist/v1/",
			url.Values{"key": {apiKey}, "steamid": {steamID}}, &wishlist); err != nil {
			log.Printf("  %s: failed to fetch the wishlist (%v)", c.label, err)
		}

		log.Printf("  %s: %d games, %d wishlist items", c.label, len(owned.Response.Games), len(wishlist.Response.Items))
		profiles = append(profiles, steamProfile{
			label:         c.label,
			steamID:       steamID,
			gameCount:     len(owned.Response.Games),
			wishlistCount: len(wishlist.Response.Items),
		})
	}
	return profiles
}

func isSteamID64(value string) bool {
	if len(value) != 17 || !strings.HasPrefix(value, "7656119") {
		return false
	}
	_, err := strconv.ParseUint(value, 10, 64)
	return err == nil
}

// steamGet performs a GET request to the Steam Web API and decodes the JSON response into out.
// Returned errors never contain the request URL, because it includes the Steam API key.
func steamGet(ctx context.Context, client *http.Client, endpoint string, params url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return errors.New("failed to build the request")
	}
	res, err := client.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err // strip the URL containing the API key
		}
		return err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(out)
}
