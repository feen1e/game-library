-- name: UpsertUserLog :one
INSERT INTO user_logs(
    user_id,
    game_id,
    status,
    rating,
    review,
    playtime,
    contains_spoiler
) VALUES (
    sqlc.arg(user_id),
    sqlc.arg(game_id),
    sqlc.arg(status),
    sqlc.arg(rating),
    sqlc.arg(review),
    COALESCE(sqlc.narg(playtime)::numeric, 0),
    sqlc.arg(contains_spoiler)
) ON CONFLICT (user_id, game_id) DO UPDATE
SET status = EXCLUDED.status,
    rating = EXCLUDED.rating,
    review = EXCLUDED.review,
    playtime = COALESCE(sqlc.narg(playtime)::numeric, user_logs.playtime),
    contains_spoiler = EXCLUDED.contains_spoiler,
    updated_at = NOW()
RETURNING *;

-- name: UpsertUserLogBatch :batchexec
INSERT INTO user_logs (user_id, game_id, status, playtime)
VALUES (@user_id, @game_id, @status, @playtime)
ON CONFLICT (user_id, game_id) DO UPDATE
SET playtime = GREATEST(user_logs.playtime, EXCLUDED.playtime)
WHERE user_logs.playtime IS DISTINCT FROM GREATEST(user_logs.playtime, EXCLUDED.playtime);

-- name: DeleteUserLog :exec
DELETE FROM user_logs
WHERE user_id = sqlc.arg(user_id) AND game_id = sqlc.arg(game_id);

-- name: LogExists :one
SELECT EXISTS (
    SELECT 1
    FROM user_logs
    WHERE user_id = sqlc.arg(user_id) AND game_id = sqlc.arg(game_id)
);

-- name: GetUserLogs :many
SELECT
    user_id,
    game_id,
    status,
    rating,
    review,
    playtime,
    contains_spoiler,
    created_at,
    updated_at
FROM user_logs
WHERE user_id = sqlc.arg(user_id);

-- name: GetUserLogForGame :one
SELECT
    user_id,
    game_id,
    status,
    rating,
    review,
    playtime,
    contains_spoiler,
    created_at,
    updated_at
FROM user_logs
WHERE user_id = @user_id AND game_id = @game_id;
