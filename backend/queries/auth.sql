-- name: CreateAccount :one
INSERT INTO accounts (
    user_id,
    provider,
    provider_user_id
) VALUES (
    @user_id, @provider, @provider_user_id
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
WHERE provider = @provider AND provider_user_id = @provider_user_id;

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
WHERE a.provider = @provider AND a.provider_user_id = @provider_user_id;

-- name: GetProviderAccountByProvider :one
SELECT user_id, provider_user_id
FROM accounts
WHERE user_id = sqlc.arg(user_id) AND provider = sqlc.arg(provider);

-- name: GetUserLinkedProviders :many
SELECT provider, created_at
FROM accounts
WHERE user_id = @user_id
ORDER BY created_at ASC;

-- name: GetUserAuthInfo :one
SELECT email, (password_hash IS NOT NULL AND password_hash != '') AS has_password
FROM users
WHERE id = @user_id;

-- name: DeleteProviderAccount :execrows
DELETE FROM accounts AS target
WHERE target.user_id = @user_id
  AND target.provider = @provider
  AND (
    EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = @user_id AND u.password_hash IS NOT NULL AND u.password_hash != ''
    )
    OR EXISTS (
        SELECT 1 FROM accounts other
        WHERE other.user_id = @user_id AND other.provider != @provider
    )
  );
