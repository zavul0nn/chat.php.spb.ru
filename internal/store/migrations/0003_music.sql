CREATE TABLE IF NOT EXISTS music_sections (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS music_tracks (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    section_id    INTEGER REFERENCES music_sections(id) ON DELETE SET NULL,
    title         TEXT NOT NULL,
    artist        TEXT NOT NULL DEFAULT '',
    filename      TEXT NOT NULL UNIQUE,
    original_name TEXT NOT NULL DEFAULT '',
    mime          TEXT NOT NULL DEFAULT '',
    size          INTEGER NOT NULL DEFAULT 0,
    uploaded_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    uploaded_nick TEXT NOT NULL DEFAULT '',
    created_at    INTEGER NOT NULL,
    active        INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_music_tracks_section ON music_tracks(section_id, active);
CREATE INDEX IF NOT EXISTS idx_music_tracks_active ON music_tracks(active, id);

CREATE TABLE IF NOT EXISTS music_requests (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    kind       TEXT NOT NULL CHECK (kind IN ('play', 'add')),
    track_id   INTEGER REFERENCES music_tracks(id) ON DELETE SET NULL,
    user_id    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    session_id TEXT NOT NULL DEFAULT '',
    nick       TEXT NOT NULL DEFAULT '',
    title      TEXT NOT NULL DEFAULT '',
    artist     TEXT NOT NULL DEFAULT '',
    url        TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'played', 'rejected', 'fulfilled')),
    handled_by TEXT NOT NULL DEFAULT '',
    handled_at INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_music_requests_queue
    ON music_requests(kind, status, id);
CREATE INDEX IF NOT EXISTS idx_music_requests_user
    ON music_requests(user_id, kind, status);
CREATE INDEX IF NOT EXISTS idx_music_requests_session
    ON music_requests(session_id, kind, status);
CREATE INDEX IF NOT EXISTS idx_music_requests_track
    ON music_requests(track_id, status);
