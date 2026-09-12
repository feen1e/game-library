-- name: GetGameRatingDistribution :many
SELECT rating, COUNT(*)
FROM user_logs
WHERE game_id = sqlc.arg(game_id) AND rating IS NOT NULL
GROUP BY rating
ORDER BY rating DESC;

-- name: GetReviewsByTime :many
SELECT
    ul.user_id, u.username, u.avatar_url, ul.rating,
    ul.review, ul.contains_spoiler, ul.updated_at,
    (SELECT COUNT(*)
    FROM review_kudos rk
    WHERE rk.review_user_id = ul.user_id AND rk.review_game_id = ul.game_id)::int
    AS kudos_count,
    (SELECT EXISTS(
        SELECT 1 FROM review_kudos rk2
        WHERE rk2.review_user_id = ul.user_id
            AND rk2.review_game_id = ul.game_id
            AND rk2.user_id = sqlc.narg(current_user_id)::uuid))::boolean
    AS has_kudos
FROM user_logs ul
JOIN users u ON ul.user_id = u.id
WHERE ul.game_id = sqlc.arg(game_id) AND ul.review IS NOT NULL AND ul.review != ''
    AND (sqlc.narg(rating_filter)::int2 IS NULL OR ul.rating = sqlc.narg(rating_filter))
ORDER BY ul.updated_at DESC
LIMIT sqlc.arg(review_limit) OFFSET sqlc.arg(review_offset);

-- name: GetReviewsByKudos :many
SELECT
    ul.user_id, u.username, u.avatar_url, ul.rating,
    ul.review, ul.contains_spoiler, ul.updated_at,
    (SELECT COUNT(*)
    FROM review_kudos rk
    WHERE rk.review_user_id = ul.user_id AND rk.review_game_id = ul.game_id)::int
    AS kudos_count,
    (SELECT EXISTS(
        SELECT 1 FROM review_kudos rk2
        WHERE rk2.review_user_id = ul.user_id
            AND rk2.review_game_id = ul.game_id
            AND rk2.user_id = sqlc.narg(current_user_id)::uuid))::boolean
    AS has_kudos
FROM user_logs ul
JOIN users u ON ul.user_id = u.id
WHERE ul.game_id = sqlc.arg(game_id) AND ul.review IS NOT NULL AND ul.review != ''
    AND (sqlc.narg(rating_filter)::int2 IS NULL OR ul.rating = sqlc.narg(rating_filter))
ORDER BY kudos_count DESC, ul.updated_at DESC
LIMIT sqlc.arg(review_limit) OFFSET sqlc.arg(review_offset);

-- name: AddKudosToReview :exec
INSERT INTO review_kudos (user_id, review_user_id, review_game_id)
VALUES (sqlc.arg(user_id), sqlc.arg(review_user_id), sqlc.arg(review_game_id))
ON CONFLICT DO NOTHING;

-- name: RemoveKudosFromReview :exec
DELETE FROM review_kudos
WHERE user_id = sqlc.arg(user_id) AND review_user_id = sqlc.arg(review_user_id) AND review_game_id = sqlc.arg(review_game_id);
