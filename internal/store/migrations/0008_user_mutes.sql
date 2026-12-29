CREATE TABLE IF NOT EXISTS user_mutes (
    target_key  TEXT PRIMARY KEY,
    user_id     INTEGER REFERENCES users(id) ON DELETE CASCADE,
    nick        TEXT NOT NULL DEFAULT '',
    muted_until INTEGER NOT NULL,
    muted_by    TEXT NOT NULL DEFAULT '',
    reason      TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_user_mutes_until ON user_mutes(muted_until);
