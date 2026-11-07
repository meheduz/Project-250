-- Private calendar subscription links. Only a SHA-256 hash of the token is
-- stored, so a database leak does not expose working links.
CREATE TABLE calendar_feeds (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ
);
