-- name: UpsertGame :exec
INSERT INTO games (id, title, cover_id)
VALUES (sqlc.arg(id), sqlc.arg(title), sqlc.arg(cover_id))
ON CONFLICT (id) DO UPDATE
SET title = EXCLUDED.title,
    cover_id = EXCLUDED.cover_id,
    updated_at = NOW();

-- name: GameExists :one
SELECT EXISTS (
    SELECT 1
    FROM games
    WHERE id = sqlc.arg(game_id)
);
