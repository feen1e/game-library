-- name: CreateUser :one
INSERT INTO users (
    username,
    email,
    password_hash,
    avatar_url
) VALUES (
    $1, $2, $3, $4
)
RETURNING id, username, email, password_hash, avatar_url, bio, role, created_at, updated_at;

-- name: GetUserByUsername :one
SELECT id, username, avatar_url, bio, role, created_at
FROM users
WHERE LOWER(username) = LOWER($1);

-- name: GetUserByID :one
SELECT
    id,
    username,
    email,
    avatar_url,
    bio,
    role,
    created_at,
    updated_at
FROM users
WHERE id = $1;
