-- name: ReserveLoginAttempt :one
-- New identities are refused while 10,000 are active, which bounds writes and
-- bcrypt work when a client keeps changing the email address.
INSERT INTO login_attempts (identity_hash, attempts, expires_at)
SELECT sqlc.arg(identity_hash)::text, 1, statement_timestamp() + interval '15 minutes'
WHERE EXISTS (
  SELECT 1 FROM login_attempts AS known
  WHERE known.identity_hash = sqlc.arg(identity_hash)::text AND known.expires_at > statement_timestamp()
) OR (
  SELECT count(*) FROM (
    SELECT 1 FROM login_attempts AS active WHERE active.expires_at > statement_timestamp() LIMIT 10000
  ) AS bounded
) < 10000
ON CONFLICT (identity_hash) DO UPDATE SET
  attempts = CASE WHEN login_attempts.expires_at <= statement_timestamp() THEN 1 ELSE login_attempts.attempts + 1 END,
  expires_at = CASE WHEN login_attempts.expires_at <= statement_timestamp() THEN excluded.expires_at ELSE login_attempts.expires_at END
WHERE login_attempts.expires_at <= statement_timestamp() OR login_attempts.attempts < 5
RETURNING expires_at;

-- name: ResetLoginAttempts :exec
DELETE FROM login_attempts WHERE identity_hash = $1 AND expires_at = $2;

-- name: DeleteExpiredLoginAttempts :exec
DELETE FROM login_attempts WHERE expires_at <= statement_timestamp();
