-- name: GetPopularGames :many
SELECT
    g.id,
    g.title,
    g.cover_id,
    COUNT(ul.user_id) FILTER (WHERE ul.updated_at >= NOW() - INTERVAL '30 days')::int4 AS recent_players,
    COUNT(ul.user_id)::int4 AS total_players,
    COALESCE(AVG(ul.rating), 0)::float8 AS average_rating
FROM games g
JOIN user_logs ul ON g.id = ul.game_id
GROUP BY g.id
ORDER BY
    recent_players DESC,
    total_players DESC,
    average_rating DESC
LIMIT @game_limit;

-- name: GetPopularReviews :many
SELECT
    u.id AS user_id,
    u.username,
    u.avatar_url,
    g.id AS game_id,
    g.title AS game_title,
    g.cover_id,
    ul.rating,
    ul.review,
    ul.contains_spoiler,
    ul.updated_at,
    COUNT(rk.user_id)::int4 AS kudos_count,
    COALESCE(BOOL_OR(rk.user_id = sqlc.narg(current_user_id)::uuid), false)::bool AS has_kudos
FROM user_logs ul
JOIN users u ON ul.user_id = u.id
JOIN games g ON ul.game_id = g.id
LEFT JOIN review_kudos rk
    ON rk.review_game_id = ul.game_id AND rk.review_user_id = ul.user_id
WHERE ul.review IS NOT NULL
  AND TRIM(ul.review) != ''
GROUP BY u.id, u.username, u.avatar_url, g.id, g.title, g.cover_id, ul.rating, ul.review, ul.contains_spoiler, ul.updated_at
ORDER BY
    (ul.updated_at >= NOW() - INTERVAL '30 days') DESC,
    COUNT(rk.user_id) DESC,
    ul.updated_at DESC
LIMIT @review_limit;
