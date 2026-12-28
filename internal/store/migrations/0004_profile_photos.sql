CREATE TABLE IF NOT EXISTS profile_photos (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id       INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    sex           INTEGER NOT NULL DEFAULT 0,
    filename      TEXT NOT NULL UNIQUE,
    original_name TEXT NOT NULL DEFAULT '',
    mime          TEXT NOT NULL DEFAULT '',
    size          INTEGER NOT NULL DEFAULT 0,
    width         INTEGER NOT NULL DEFAULT 0,
    height        INTEGER NOT NULL DEFAULT 0,
    views         INTEGER NOT NULL DEFAULT 0,
    vote_users    INTEGER NOT NULL DEFAULT 0,
    vote_score    INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_profile_photos_user ON profile_photos(user_id, id);
CREATE INDEX IF NOT EXISTS idx_profile_photos_sex ON profile_photos(sex, id);

CREATE TABLE IF NOT EXISTS profile_photo_comments (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    photo_id   INTEGER NOT NULL REFERENCES profile_photos(id) ON DELETE CASCADE,
    user_id    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    nick       TEXT NOT NULL DEFAULT '',
    body       TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_profile_photo_comments_photo
    ON profile_photo_comments(photo_id, id);

CREATE TABLE IF NOT EXISTS profile_photo_votes (
    photo_id      INTEGER NOT NULL REFERENCES profile_photos(id) ON DELETE CASCADE,
    voter_user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mark          INTEGER NOT NULL,
    created_at    INTEGER NOT NULL,
    PRIMARY KEY (photo_id, voter_user_id)
);
