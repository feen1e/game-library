-- enums

CREATE TYPE role AS ENUM (
    'user',
    'admin'
);

CREATE TYPE log_status AS ENUM (
    'backlog',
    'playing',
    'played',
    'completed',
    'retired',
    'shelved',
    'dropped',
    'wishlist'
);

CREATE TYPE auth_provider AS ENUM (
    'google',
    'steam',
    'local'
);

-- tables

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(32) NOT NULL CHECK (username ~ '^[A-Za-z0-9_-]+$'), -- unique enforced by index
    email VARCHAR(255) UNIQUE CHECK (email = LOWER(email)),
    password_hash VARCHAR(255),
    avatar_url TEXT,
    bio TEXT DEFAULT '',
    role ROLE NOT NULL DEFAULT 'user',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider AUTH_PROVIDER NOT NULL,
    provider_user_id VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT unique_provider_account UNIQUE (provider, provider_user_id)
);

CREATE TABLE games (
    id BIGINT PRIMARY KEY, -- IGDB ID
    title VARCHAR(255) NOT NULL,
    cover_id VARCHAR(64), -- IGDB cover ID
    steam_app_id BIGINT UNIQUE, -- Steam App ID
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    game_id BIGINT NOT NULL REFERENCES games(id) ON DELETE RESTRICT,
    status LOG_STATUS NOT NULL DEFAULT 'backlog',
    rating SMALLINT CHECK (rating IS NULL OR (rating >= 1 AND rating <= 10)),
    review TEXT,
    playtime NUMERIC(6,1) DEFAULT 0 CHECK (playtime >= 0),
    contains_spoiler BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT unique_user_game_log UNIQUE (user_id, game_id)
);

CREATE TABLE review_kudos (
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    review_user_id UUID,
    review_game_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (user_id, review_user_id, review_game_id),
    FOREIGN KEY (review_user_id, review_game_id) REFERENCES user_logs(user_id, game_id) ON DELETE CASCADE
);

CREATE TABLE lists (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(120) NOT NULL,
    description TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE list_games (
    list_id UUID NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
    game_id BIGINT NOT NULL REFERENCES games(id) ON DELETE RESTRICT,
    order_index INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (list_id, game_id)
);

CREATE TABLE user_favorites (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    game_id BIGINT NOT NULL REFERENCES games(id) ON DELETE RESTRICT,
    position SMALLINT NOT NULL CHECK (position BETWEEN 1 AND 5),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (user_id, game_id),
    UNIQUE (user_id, position)
);

CREATE TABLE followers (
    follower_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    following_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (follower_id, following_id),
    CONSTRAINT check_cannot_follow_self CHECK (follower_id <> following_id)
);

-- indexes

CREATE UNIQUE INDEX unique_username_lower ON users (LOWER(username));
CREATE INDEX index_logs_game ON user_logs(game_id);
CREATE INDEX index_accounts_user ON accounts(user_id);
CREATE INDEX index_lists_user ON lists(user_id);
CREATE INDEX index_game_titles ON games(title);
CREATE INDEX index_review_kudos_review ON review_kudos (review_user_id, review_game_id);
CREATE INDEX index_followers_following ON followers (following_id);

---- create above / drop below ----

DROP TABLE IF EXISTS followers;
DROP TABLE IF EXISTS user_favorites;
DROP TABLE IF EXISTS list_games;
DROP TABLE IF EXISTS lists;
DROP TABLE IF EXISTS review_kudos;
DROP TABLE IF EXISTS user_logs;
DROP TABLE IF EXISTS games;
DROP TABLE IF EXISTS accounts;
DROP TABLE IF EXISTS users;
DROP TYPE IF EXISTS auth_provider;
DROP TYPE IF EXISTS log_status;
DROP TYPE IF EXISTS role;
