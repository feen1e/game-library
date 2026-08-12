-- name: GetAccountByProviderUserID :one
SELECT
    id,
    user_id,
    provider,
    provider_user_id,
    created_at
FROM accounts
WHERE provider = $1 AND provider_user_id = $2;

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

-- name: CreateAccount :one
INSERT INTO accounts (
    user_id,
    provider,
    provider_user_id
) VALUES (
    $1, $2, $3
)
RETURNING id, user_id, provider, provider_user_id;

-- name: GetUserByProviderAccount :one
SELECT
    u.id,
    u.username,
    u.email,
    u.avatar_url,
    u.bio,
    u.role,
    u.created_at,
    u.updated_at
FROM users u
JOIN accounts a ON u.id = a.user_id
WHERE a.provider = $1 AND a.provider_user_id = $2;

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
