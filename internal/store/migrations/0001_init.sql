PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	nick          TEXT NOT NULL,
	nick_lower    TEXT NOT NULL UNIQUE,
	email         TEXT NOT NULL DEFAULT '',
	password_hash TEXT NOT NULL,
	access        INTEGER NOT NULL DEFAULT 0,
	created_at    INTEGER NOT NULL,
	last_login_at INTEGER NOT NULL DEFAULT 0,
	last_seen_at  INTEGER NOT NULL DEFAULT 0,
	is_banned     INTEGER NOT NULL DEFAULT 0,
	ban_reason    TEXT NOT NULL DEFAULT '',
	profile_json  TEXT NOT NULL DEFAULT '{}',
	settings_json TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_users_last_seen ON users(last_seen_at);

CREATE TABLE IF NOT EXISTS sessions (
	id           TEXT PRIMARY KEY,
	user_id      INTEGER REFERENCES users(id) ON DELETE SET NULL,
	nick         TEXT NOT NULL DEFAULT '',
	auth         INTEGER NOT NULL DEFAULT 0,
	created_at   INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL,
	expires_at   INTEGER NOT NULL,
	ip           TEXT NOT NULL DEFAULT '',
	user_agent   TEXT NOT NULL DEFAULT '',
	data_json    TEXT NOT NULL DEFAULT '{}',
	csrf         TEXT NOT NULL DEFAULT '',
	remember     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS messages (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	kind       TEXT NOT NULL,
	from_id    INTEGER,
	from_nick  TEXT NOT NULL DEFAULT '',
	to_id      INTEGER,
	to_nick    TEXT NOT NULL DEFAULT '',
	body       TEXT NOT NULL DEFAULT '',
	text       TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	meta_json  TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_messages_created ON messages(created_at);
CREATE INDEX IF NOT EXISTS idx_messages_private ON messages(to_nick, created_at);

CREATE TABLE IF NOT EXISTS bans (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	kind       TEXT NOT NULL,
	value      TEXT NOT NULL,
	reason     TEXT NOT NULL DEFAULT '',
	created_by TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_bans_kind_value ON bans(kind, value);

CREATE TABLE IF NOT EXISTS ignores (
	owner       TEXT NOT NULL,
	target_nick TEXT NOT NULL,
	created_at  INTEGER NOT NULL,
	PRIMARY KEY (owner, target_nick)
);

CREATE TABLE IF NOT EXISTS stats_counters (
	key   TEXT PRIMARY KEY,
	value INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS stats_daily (
	day              TEXT PRIMARY KEY,
	joins            INTEGER NOT NULL DEFAULT 0,
	registered_joins INTEGER NOT NULL DEFAULT 0,
	messages         INTEGER NOT NULL DEFAULT 0,
	private_messages INTEGER NOT NULL DEFAULT 0,
	peak_online      INTEGER NOT NULL DEFAULT 0,
	bytes_in         INTEGER NOT NULL DEFAULT 0,
	bytes_out        INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS admin_log (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	created_at INTEGER NOT NULL,
	admin_id   INTEGER,
	admin_nick TEXT NOT NULL,
	action     TEXT NOT NULL,
	target     TEXT NOT NULL DEFAULT '',
	details    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_admin_log_created ON admin_log(created_at);
