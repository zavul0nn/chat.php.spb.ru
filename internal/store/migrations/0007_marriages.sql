CREATE TABLE IF NOT EXISTS marriages (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    proposer_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    partner_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    proposer_nick  TEXT NOT NULL,
    partner_nick   TEXT NOT NULL,
    message        TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'active', 'declined', 'cancelled', 'divorced')),
    created_at     INTEGER NOT NULL,
    answered_at    INTEGER NOT NULL DEFAULT 0,
    divorced_at    INTEGER NOT NULL DEFAULT 0,
    divorce_reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_marriages_proposer
    ON marriages(proposer_id, status);
CREATE INDEX IF NOT EXISTS idx_marriages_partner
    ON marriages(partner_id, status);
CREATE INDEX IF NOT EXISTS idx_marriages_status
    ON marriages(status, answered_at DESC, id DESC);
