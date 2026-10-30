-- name: FollowUser :exec
INSERT INTO followers (follower_id, following_id)
VALUES (@follower_id, @following_id)
ON CONFLICT (follower_id, following_id) DO NOTHING;

-- name: UnfollowUser :execrows
DELETE FROM followers
WHERE follower_id = @follower_id AND following_id = @following_id;

-- name: IsFollowing :one
SELECT EXISTS (
    SELECT 1
    FROM followers
    WHERE follower_id = @follower_id AND following_id = @following_id
) AS is_following;

-- name: GetFollowCounts :one
SELECT
    (SELECT COUNT(*)::int4 FROM followers f WHERE f.following_id = @user_id) AS followers_count,
    (SELECT COUNT(*)::int4 FROM followers f WHERE f.follower_id = @user_id) AS following_count;

-- name: GetUserFollowers :many
SELECT
    u.username,
    u.avatar_url,
    u.bio,
    f.created_at AS followed_at
FROM followers f
JOIN users u ON f.follower_id = u.id
WHERE f.following_id = @user_id
ORDER BY f.created_at DESC
LIMIT @follow_limit OFFSET @follow_offset;

-- name: GetUserFollowing :many
SELECT
    u.username,
    u.avatar_url,
    u.bio,
    f.created_at AS followed_at
FROM followers f
JOIN users u ON f.following_id = u.id
WHERE f.follower_id = @user_id
ORDER BY f.created_at DESC
LIMIT @follow_limit OFFSET @follow_offset;

-- name: GetFollowingFeed :many
SELECT
    u.id AS user_id,
    u.username,
    u.avatar_url,
    ul.status,
    BOOL_OR(ul.review IS NOT NULL AND TRIM(ul.review) != '')::bool AS is_review,
    COUNT(ul.game_id)::int4 AS game_count,
    COALESCE(MAX(ul.rating), 0)::int2 AS rating,
    COALESCE(MAX(ul.review), '')::text AS review,
    BOOL_OR(COALESCE(ul.contains_spoiler, false))::bool AS contains_spoiler,
    MAX(ul.updated_at)::timestamptz AS updated_at,
    jsonb_agg(
        jsonb_build_object(
            'game_id', g.id,
            'title', g.title,
            'cover_id', COALESCE(g.cover_id, ''),
            'rating', ul.rating
        ) ORDER BY ul.updated_at DESC
    )::jsonb AS games_json
FROM followers f
JOIN user_logs ul ON f.following_id = ul.user_id
JOIN users u ON ul.user_id = u.id
JOIN games g ON ul.game_id = g.id
WHERE f.follower_id = @user_id
GROUP BY
    u.id,
    u.username,
    u.avatar_url,
    ul.status,
    CASE
        WHEN ul.review IS NOT NULL AND TRIM(ul.review) != '' THEN ul.game_id
        ELSE 0::bigint
    END,
    date_bin('10 minutes', ul.updated_at, TIMESTAMPTZ '2020-01-01 00:00:00Z')
ORDER BY MAX(ul.updated_at) DESC
LIMIT @feed_limit OFFSET @feed_offset;
