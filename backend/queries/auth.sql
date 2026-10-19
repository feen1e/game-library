-- name: CreateAccount :one
INSERT INTO accounts (
    user_id,
    provider,
    provider_user_id
) VALUES (
    $1, $2, $3
)
RETURNING id, user_id, provider, provider_user_id;

-- name: GetAccountByProviderUserID :one
SELECT
    id,
    user_id,
    provider,
    provider_user_id,
    created_at
FROM accounts
WHERE provider = $1 AND provider_user_id = $2;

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

-- name: GetProviderAccountByProvider :one
SELECT user_id, provider_user_id
FROM accounts
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider);

-- name: GetUserLinkedProviders :many
SELECT provider, created_at
FROM accounts
WHERE user_id = $1
ORDER BY created_at ASC;

-- name: GetUserAuthInfo :one
SELECT email, (password_hash IS NOT NULL AND password_hash != '') AS has_password
FROM users
WHERE id = $1;
