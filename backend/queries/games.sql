-- name: UpsertGame :exec
INSERT INTO games (id, title, cover_id, steam_app_id)
VALUES (sqlc.arg(id), sqlc.arg(title), sqlc.arg(cover_id), sqlc.arg(steam_app_id))
ON CONFLICT (id) DO UPDATE
SET title = EXCLUDED.title,
    cover_id = EXCLUDED.cover_id,
    steam_app_id = COALESCE(games.steam_app_id, EXCLUDED.steam_app_id),
    updated_at = NOW();

-- name: UpsertGameBatch :batchexec
INSERT INTO games (id, title, cover_id, steam_app_id)
VALUES (sqlc.arg(id), sqlc.arg(title), sqlc.arg(cover_id), sqlc.arg(steam_app_id))
ON CONFLICT (id) DO UPDATE
SET title = EXCLUDED.title,
    cover_id = EXCLUDED.cover_id,
    steam_app_id = COALESCE(games.steam_app_id, EXCLUDED.steam_app_id),
    updated_at = NOW();

-- name: GameExists :one
SELECT EXISTS (
    SELECT 1
    FROM games
    WHERE id = sqlc.arg(game_id)
);

-- name: GetGamesBySteamIDs :many
SELECT id, steam_app_id
FROM games
WHERE steam_app_id = ANY(sqlc.arg(steam_app_ids)::bigint[]);

-- name: GetAverageRatingForGame :one
SELECT COALESCE(AVG(rating), 0)::float8
FROM user_logs
WHERE game_id = sqlc.arg(game_id) AND rating IS NOT NULL;
