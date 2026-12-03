-- BuildGram schema v1.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE users (
  id              BIGSERIAL PRIMARY KEY,
  username        TEXT NOT NULL,
  email           TEXT NOT NULL,
  password_hash   TEXT NOT NULL,
  display_name    TEXT NOT NULL,
  bio             TEXT NOT NULL DEFAULT '',
  avatar_media_id UUID,
  followers_count INT NOT NULL DEFAULT 0 CHECK (followers_count >= 0),
  following_count INT NOT NULL DEFAULT 0 CHECK (following_count >= 0),
  posts_count     INT NOT NULL DEFAULT 0 CHECK (posts_count >= 0),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_username_lower ON users (lower(username));
CREATE UNIQUE INDEX users_email_lower ON users (lower(email));
CREATE INDEX users_username_trgm ON users USING gin (lower(username) gin_trgm_ops);
CREATE INDEX users_display_trgm ON users USING gin (lower(display_name) gin_trgm_ops);

-- Refresh-token sessions: one row per issued refresh token. Rotation marks the old row used;
-- presenting a used token again revokes the whole family (theft detection).
CREATE TABLE sessions (
  id          UUID PRIMARY KEY,
  family_id   UUID NOT NULL,
  user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash  BYTEA NOT NULL UNIQUE,
  expires_at  TIMESTAMPTZ NOT NULL,
  used_at     TIMESTAMPTZ,
  revoked_at  TIMESTAMPTZ,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX sessions_family ON sessions (family_id);
CREATE INDEX sessions_user ON sessions (user_id);

CREATE TABLE follows (
  follower_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  followee_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (follower_id, followee_id),
  CHECK (follower_id <> followee_id)
);
-- "Who follows X" is the fan-out query; the PK already covers "whom does X follow".
CREATE INDEX follows_followee ON follows (followee_id, follower_id);

-- Uploaded images. The original is kept until the worker has produced the sized variants.
CREATE TABLE media (
  id          UUID PRIMARY KEY,
  owner_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  status      TEXT NOT NULL CHECK (status IN ('processing', 'ready', 'failed')),
  width       INT,
  height      INT,
  blurhash    TEXT,
  error       TEXT,
  attempts    INT NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  ready_at    TIMESTAMPTZ
);
CREATE INDEX media_owner ON media (owner_id, created_at DESC);

CREATE TABLE media_blobs (
  media_id     UUID NOT NULL REFERENCES media(id) ON DELETE CASCADE,
  variant      TEXT NOT NULL CHECK (variant IN ('original', 'sm', 'md', 'lg')),
  content_type TEXT NOT NULL,
  bytes        BYTEA NOT NULL,
  PRIMARY KEY (media_id, variant)
);

CREATE TABLE posts (
  id            BIGSERIAL PRIMARY KEY,
  author_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  media_id      UUID NOT NULL REFERENCES media(id),
  caption       TEXT NOT NULL DEFAULT '',
  like_count    INT NOT NULL DEFAULT 0 CHECK (like_count >= 0),
  comment_count INT NOT NULL DEFAULT 0 CHECK (comment_count >= 0),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  search        TSVECTOR GENERATED ALWAYS AS (to_tsvector('simple', caption)) STORED
);
-- Profile grid and the pull half of the hybrid feed: newest posts of one author.
CREATE INDEX posts_author_created ON posts (author_id, created_at DESC, id DESC);
CREATE INDEX posts_created ON posts (created_at DESC, id DESC);
CREATE INDEX posts_search ON posts USING gin (search);

CREATE TABLE likes (
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  post_id    BIGINT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (post_id, user_id)
);
CREATE INDEX likes_user ON likes (user_id, post_id);

CREATE TABLE comments (
  id         BIGSERIAL PRIMARY KEY,
  post_id    BIGINT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
  author_id  BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  body       TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 1000),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX comments_post ON comments (post_id, created_at, id);

CREATE TABLE notifications (
  id         BIGSERIAL PRIMARY KEY,
  user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  actor_id   BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind       TEXT NOT NULL CHECK (kind IN ('like', 'comment', 'follow')),
  post_id    BIGINT REFERENCES posts(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  read_at    TIMESTAMPTZ
);
CREATE INDEX notifications_user ON notifications (user_id, id DESC);
CREATE INDEX notifications_unread ON notifications (user_id) WHERE read_at IS NULL;

-- Transactional outbox: events are written in the same transaction as the change that causes them,
-- then relayed to Redis Streams. A crash between "commit" and "publish" can delay an event, never lose it.
CREATE TABLE outbox (
  id           BIGSERIAL PRIMARY KEY,
  topic        TEXT NOT NULL,
  payload      JSONB NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  published_at TIMESTAMPTZ
);
CREATE INDEX outbox_unpublished ON outbox (id) WHERE published_at IS NULL;

-- Idempotency keys: a retried POST with the same key returns the first response instead of acting twice.
CREATE TABLE idempotency_keys (
  user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  key         TEXT NOT NULL,
  request_sha BYTEA NOT NULL,
  status      INT NOT NULL,
  response    JSONB NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, key)
);

-- One image belongs to at most one post.
CREATE UNIQUE INDEX posts_media ON posts (media_id);
