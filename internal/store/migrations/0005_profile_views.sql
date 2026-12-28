CREATE TABLE IF NOT EXISTS profile_views (
    target_user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    viewer_key      TEXT NOT NULL,
    viewer_user_id  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    viewer_nick     TEXT NOT NULL DEFAULT '',
    views           INTEGER NOT NULL DEFAULT 1,
    first_viewed_at INTEGER NOT NULL,
    last_viewed_at  INTEGER NOT NULL,
    PRIMARY KEY (target_user_id, viewer_key)
);
CREATE INDEX IF NOT EXISTS idx_profile_views_target
    ON profile_views(target_user_id, last_viewed_at DESC);
