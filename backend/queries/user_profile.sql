-- name: GetUserStats :one
SELECT
    u.id,
    u.username,
    u.avatar_url,
    u.bio,
    COUNT(l.game_id)::int AS total_games,
    COUNT(CASE WHEN l.status = 'backlog' THEN 1 END)::int AS backlog_games,
    COUNT(CASE WHEN l.status = 'played' THEN 1 END)::int AS played_games,
    COUNT(CASE WHEN l.status = 'playing' THEN 1 END)::int AS playing_games,
    COUNT(CASE WHEN l.status = 'completed' THEN 1 END)::int AS completed_games,
    COUNT(CASE WHEN l.status = 'retired' THEN 1 END)::int AS retired_games,
    COUNT(CASE WHEN l.status = 'shelved' THEN 1 END)::int AS shelved_games,
    COUNT(CASE WHEN l.status = 'dropped' THEN 1 END)::int AS dropped_games,
    COUNT(CASE WHEN l.status = 'wishlist' THEN 1 END)::int AS wishlist_games,
    COALESCE(SUM(l.playtime), 0)::numeric AS total_playtime_hours
FROM users u
LEFT JOIN user_logs l ON u.id = l.user_id
WHERE u.id = sqlc.arg(user_id)
GROUP BY u.id;

-- name: GetUserLibraryPage :many
SELECT
    g.id,
    g.title,
    g.cover_id,
    l.status,
    l.rating,
    l.playtime,
    l.updated_at
FROM user_logs l
JOIN games g ON l.game_id = g.id
WHERE l.user_id = @user_id
  AND (sqlc.narg(status)::log_status IS NULL OR l.status = sqlc.narg(status)::log_status)
  AND (sqlc.narg(search)::text IS NULL OR g.title ILIKE '%' || sqlc.narg(search)::text || '%')
ORDER BY
    CASE WHEN @sort::text = 'title' THEN LOWER(g.title) END ASC,
    CASE WHEN @sort::text = 'playtime' THEN l.playtime END DESC NULLS LAST,
    CASE WHEN @sort::text = 'rating' THEN l.rating END DESC NULLS LAST,
    l.updated_at DESC,
    g.id ASC
LIMIT @page_limit OFFSET @page_offset;

-- name: GetUserLibraryCounts :many
SELECT
    l.status,
    COUNT(*)::int4 AS game_count
FROM user_logs l
JOIN games g ON l.game_id = g.id
WHERE l.user_id = @user_id
  AND (sqlc.narg(search)::text IS NULL OR g.title ILIKE '%' || sqlc.narg(search)::text || '%')
GROUP BY l.status;

-- name: GetUserRecentLibrary :many
SELECT
    g.id,
    g.title,
    g.cover_id,
    ul.status,
    ul.rating,
    ul.playtime,
    ul.updated_at
FROM user_logs ul
JOIN games g ON ul.game_id = g.id
WHERE ul.user_id = @user_id
ORDER BY ul.updated_at DESC
LIMIT 10;

-- name: GetUserRecentLists :many
SELECT
    l.id,
    l.title,
    l.description,
    l.created_at,
    l.updated_at,
    COUNT(lg.game_id)::int4 AS game_count
FROM lists l
LEFT JOIN list_games lg ON l.id = lg.list_id
WHERE l.user_id = @user_id
GROUP BY l.id
ORDER BY l.updated_at DESC
LIMIT 10;

-- name: GetUserReviews :many
SELECT
    g.id AS game_id,
    g.title AS game_title,
    g.cover_id,
    ul.rating,
    ul.review,
    ul.contains_spoiler,
    ul.updated_at
FROM user_logs ul
JOIN games g ON ul.game_id = g.id
WHERE ul.user_id = @user_id
  AND ul.review IS NOT NULL
  AND TRIM(ul.review) != ''
ORDER BY ul.updated_at DESC
LIMIT @review_limit OFFSET @review_offset;
