-- name: CreateUser :one
INSERT INTO users (
    username,
    email,
    password_hash,
    avatar_url
) VALUES (
    sqlc.arg(username),
    LOWER(sqlc.narg(email)),
    sqlc.narg(password_hash),
    sqlc.narg(avatar_url)
)
RETURNING id, username, email, password_hash, avatar_url, bio, role, created_at, updated_at;

-- name: UpdateUserCredentials :exec
UPDATE users
SET
    email = COALESCE(sqlc.arg(email), email),
    password_hash = sqlc.arg(password_hash),
    updated_at = NOW()
WHERE id = sqlc.arg(user_id);

-- name: GetUserByUsername :one
SELECT
    id,
    username,
    avatar_url,
    bio,
    role,
    created_at
FROM users
WHERE LOWER(username) = LOWER(sqlc.arg(username));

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
WHERE id = sqlc.arg(user_id);

-- name: GetUserByIdentifier :one
SELECT
    id,
    username,
    email,
    password_hash,
    role
FROM users
WHERE LOWER(username) = LOWER(sqlc.arg(identifier)) OR LOWER(email) = LOWER(sqlc.arg(identifier));

-- name: GetUserCredentials :one
SELECT id, username, email, password_hash
FROM users
WHERE id = @user_id;

-- name: UpdateUsername :exec
UPDATE users
SET username = @username
WHERE id = @user_id;

-- name: UpdateUserEmail :exec
UPDATE users
SET email = LOWER(sqlc.narg(email))
WHERE id = @user_id;

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = @password_hash
WHERE id = @user_id;

-- name: UpdateUserBio :exec
UPDATE users
SET bio = @bio,
    updated_at = NOW()
WHERE id = @user_id;

-- name: DeleteUser :execrows
DELETE FROM users
WHERE id = @user_id;
