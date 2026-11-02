-- name: GetUserFavorites :many
SELECT
    uf.game_id,
    uf.position,
    g.title,
    g.cover_id
FROM user_favorites uf
JOIN games g ON uf.game_id = g.id
WHERE uf.user_id = @user_id
ORDER BY uf.position ASC;

-- name: ClearUserFavorites :exec
DELETE FROM user_favorites
WHERE user_id = @user_id;

-- name: InsertUserFavoritesBatch :batchexec
INSERT INTO user_favorites (user_id, game_id, position)
VALUES (@user_id, @game_id, @position);

-- name: CreateList :one
INSERT INTO lists (user_id, title, description)
VALUES (@user_id, @title, sqlc.narg(description))
RETURNING id, user_id, title, description, created_at, updated_at;

-- name: UpdateList :execrows
UPDATE lists
SET title = @title,
    description = sqlc.narg(description),
    updated_at = NOW()
WHERE id = @list_id AND user_id = @user_id;

-- name: DeleteList :execrows
DELETE FROM lists
WHERE id = @list_id AND user_id = @user_id;

-- name: GetUserLists :many
SELECT
    l.id,
    l.title,
    l.description,
    l.created_at,
    l.updated_at,
    COUNT(lg.game_id) AS game_count
FROM lists l
LEFT JOIN list_games lg ON l.id = lg.list_id
WHERE l.user_id = @user_id
GROUP BY l.id
ORDER BY l.updated_at DESC;

-- name: GetListByID :one
SELECT
    l.id,
    l.user_id,
    u.username,
    l.title,
    l.description,
    l.created_at,
    l.updated_at
FROM lists l
JOIN users u ON l.user_id = u.id
WHERE l.id = @list_id;

-- name: GetListGames :many
SELECT
    lg.game_id,
    lg.order_index,
    lg.created_at AS added_at,
    g.title,
    g.cover_id
FROM list_games lg
JOIN games g ON lg.game_id = g.id
WHERE lg.list_id = @list_id
ORDER BY lg.order_index ASC, lg.created_at ASC;

-- name: AddGameToList :exec
INSERT INTO list_games (list_id, game_id, order_index)
VALUES (
    @list_id,
    @game_id,
    COALESCE((SELECT MAX(order_index) + 1 FROM list_games WHERE list_id = @list_id), 0))
ON CONFLICT (list_id, game_id) DO NOTHING;

-- name: RemoveGameFromList :execrows
DELETE FROM list_games
WHERE list_id = @list_id AND game_id = @game_id;

-- name: UpdateListGameOrderBatch :batchexec
UPDATE list_games
SET order_index = @order_index
WHERE list_id = @list_id AND game_id = @game_id;

-- name: TouchListUpdatedAt :exec
UPDATE lists
SET updated_at = NOW()
WHERE id = @list_id;

-- name: GetUserListsWithGame :many
SELECT
    l.id, l.title, l.description, l.created_at, l.updated_at,
    (SELECT COUNT(*) FROM list_games lg WHERE lg.list_id = l.id) AS game_count,
    EXISTS (
        SELECT 1 FROM list_games lg
        WHERE lg.list_id = l.id AND lg.game_id = @game_id
    )::boolean AS contains_game
FROM lists l
WHERE l.user_id = @user_id
ORDER BY l.updated_at DESC;
