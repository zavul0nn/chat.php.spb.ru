PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
	id                 INTEGER PRIMARY KEY AUTOINCREMENT,
	nick               TEXT NOT NULL,
	nick_lower         TEXT NOT NULL UNIQUE,
	nick_confusable    TEXT NOT NULL DEFAULT '',
	email              TEXT NOT NULL DEFAULT '',
	password_hash      TEXT NOT NULL,
	access             INTEGER NOT NULL DEFAULT 0,
	edit_level         INTEGER NOT NULL DEFAULT 0,
	suspend_level      INTEGER NOT NULL DEFAULT 0,
	admin_blocked      INTEGER NOT NULL DEFAULT 0,
	admin_blocked_by   TEXT NOT NULL DEFAULT '',
	admin_blocked_at   INTEGER NOT NULL DEFAULT 0,
	admin_note         TEXT NOT NULL DEFAULT '',
	admin_since        INTEGER NOT NULL DEFAULT 0,
	admin_by           TEXT NOT NULL DEFAULT '',
	good               INTEGER NOT NULL DEFAULT 0,
	created_at         INTEGER NOT NULL,
	last_login_at      INTEGER NOT NULL DEFAULT 0,
	last_seen_at       INTEGER NOT NULL DEFAULT 0,
	last_ip            TEXT NOT NULL DEFAULT '',
	last_host          TEXT NOT NULL DEFAULT '',
	is_banned          INTEGER NOT NULL DEFAULT 0,
	ban_reason         TEXT NOT NULL DEFAULT '',
	profile_json       TEXT NOT NULL DEFAULT '{}',
	settings_json      TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_users_last_seen ON users(last_seen_at);
CREATE INDEX IF NOT EXISTS idx_users_confusable ON users(nick_confusable);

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

CREATE TABLE IF NOT EXISTS rooms (
	name             TEXT PRIMARY KEY,
	title            TEXT NOT NULL,
	description      TEXT NOT NULL DEFAULT '',
	persistent       INTEGER NOT NULL DEFAULT 1,
	topic_html       TEXT NOT NULL DEFAULT '',
	topic_text       TEXT NOT NULL DEFAULT '',
	topic_author     TEXT NOT NULL DEFAULT '',
	topic_updated_at INTEGER NOT NULL DEFAULT 0,
	created_at       INTEGER NOT NULL,
	sort_order       INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO rooms (name, title, description, persistent, created_at, sort_order)
VALUES ('main', 'Общий чат', '', 1, strftime('%s','now'), 0);

CREATE TABLE IF NOT EXISTS messages (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	room       TEXT NOT NULL DEFAULT 'main',
	kind       TEXT NOT NULL,
	from_id    INTEGER,
	from_nick  TEXT NOT NULL DEFAULT '',
	to_id      INTEGER,
	to_nick    TEXT NOT NULL DEFAULT '',
	text       TEXT NOT NULL DEFAULT '',
	meta_json  TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_messages_room_id ON messages(room, id);
CREATE INDEX IF NOT EXISTS idx_messages_created ON messages(created_at);
CREATE INDEX IF NOT EXISTS idx_messages_from ON messages(from_id, id);
CREATE INDEX IF NOT EXISTS idx_messages_to ON messages(to_nick, id);

CREATE TABLE IF NOT EXISTS user_ignores (
	owner_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	target_nick TEXT NOT NULL COLLATE NOCASE,
	created_at  INTEGER NOT NULL,
	PRIMARY KEY (owner_id, target_nick)
);
CREATE INDEX IF NOT EXISTS idx_user_ignores_created ON user_ignores(created_at);

CREATE TABLE IF NOT EXISTS bans (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	nick       TEXT NOT NULL DEFAULT '*',
	access     TEXT NOT NULL DEFAULT '*',
	host       TEXT NOT NULL DEFAULT '*',
	ban_level  INTEGER NOT NULL DEFAULT 0,
	reason     TEXT NOT NULL DEFAULT '',
	created_by TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL DEFAULT 0,
	UNIQUE (nick, access, host)
);
CREATE INDEX IF NOT EXISTS idx_bans_expires ON bans(expires_at);

CREATE TABLE IF NOT EXISTS join_log (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	created_at INTEGER NOT NULL,
	nick       TEXT NOT NULL,
	user_id    INTEGER,
	registered INTEGER NOT NULL DEFAULT 0,
	access     INTEGER NOT NULL DEFAULT 0,
	ip         TEXT NOT NULL DEFAULT '',
	host       TEXT NOT NULL DEFAULT '',
	room       TEXT NOT NULL DEFAULT 'main',
	result     TEXT NOT NULL DEFAULT 'ok',
	reason     TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_join_log_created ON join_log(created_at);
CREATE INDEX IF NOT EXISTS idx_join_log_result ON join_log(result, id);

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
	bytes            INTEGER NOT NULL DEFAULT 0,
	online_seconds   INTEGER NOT NULL DEFAULT 0,
	peak_online      INTEGER NOT NULL DEFAULT 0,
	bans             INTEGER NOT NULL DEFAULT 0,
	registrations    INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS stats_monthly (
	month            TEXT PRIMARY KEY,
	joins            INTEGER NOT NULL DEFAULT 0,
	registered_joins INTEGER NOT NULL DEFAULT 0,
	messages         INTEGER NOT NULL DEFAULT 0,
	private_messages INTEGER NOT NULL DEFAULT 0,
	bytes            INTEGER NOT NULL DEFAULT 0,
	online_seconds   INTEGER NOT NULL DEFAULT 0,
	peak_online      INTEGER NOT NULL DEFAULT 0,
	bans             INTEGER NOT NULL DEFAULT 0,
	registrations    INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS user_stats_daily (
	user_id          INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	day              TEXT NOT NULL,
	joins            INTEGER NOT NULL DEFAULT 0,
	messages         INTEGER NOT NULL DEFAULT 0,
	private_messages INTEGER NOT NULL DEFAULT 0,
	bytes            INTEGER NOT NULL DEFAULT 0,
	online_seconds   INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, day)
);

CREATE TABLE IF NOT EXISTS user_stats_monthly (
	user_id          INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	month            TEXT NOT NULL,
	joins            INTEGER NOT NULL DEFAULT 0,
	messages         INTEGER NOT NULL DEFAULT 0,
	private_messages INTEGER NOT NULL DEFAULT 0,
	bytes            INTEGER NOT NULL DEFAULT 0,
	online_seconds   INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, month)
);

CREATE TABLE IF NOT EXISTS admin_log (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	created_at INTEGER NOT NULL,
	admin_id   INTEGER,
	admin_nick TEXT NOT NULL,
	action     TEXT NOT NULL,
	target     TEXT NOT NULL DEFAULT '',
	details    TEXT NOT NULL DEFAULT '',
	ip         TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_admin_log_created ON admin_log(created_at);
