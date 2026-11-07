-- name: RevokeToken :exec
INSERT INTO revoked_tokens (token_id, expires_at) VALUES ($1, $2) ON CONFLICT (token_id) DO NOTHING;
-- name: PruneRevokedTokens :exec
DELETE FROM revoked_tokens WHERE expires_at < now();
-- name: IsRevoked :one
SELECT EXISTS (SELECT 1 FROM revoked_tokens WHERE token_id = $1);
-- name: LockedUntil :one
SELECT locked_until FROM login_failures WHERE email = $1;
-- name: RecordLoginFailure :exec
-- The max_failures-th failure locks the email and restarts the count.
INSERT INTO login_failures AS f (email, failures) VALUES (sqlc.arg(email), 1)
ON CONFLICT (email) DO UPDATE SET
    failures = CASE WHEN f.failures + 1 >= sqlc.arg(max_failures)::int THEN 0 ELSE f.failures + 1 END,
    locked_until = CASE WHEN f.failures + 1 >= sqlc.arg(max_failures)::int THEN sqlc.arg(lock_until)::timestamptz ELSE f.locked_until END;
-- name: ClearLoginFailures :exec
DELETE FROM login_failures WHERE email = $1;
