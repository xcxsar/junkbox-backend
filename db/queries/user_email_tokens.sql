-- new_email solo se envía con el propósito email_change (CHECK en la tabla).
-- name: InsertEmailToken :exec
INSERT INTO user_email_tokens (user_id, purpose, token_hash, expires_at, new_email)
VALUES ($1, $2, $3, $4, sqlc.narg(new_email));

-- name: CountRecentEmailTokens :one
SELECT COUNT(*)
FROM user_email_tokens
WHERE user_id = $1 AND purpose = $2 AND created_at > NOW() - INTERVAL '1 hour';

-- name: InvalidateEmailTokens :exec
UPDATE user_email_tokens
SET used_at = NOW()
WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL;

-- ConsumeEmailToken marca el token como usado solo si sigue vigente; al ser
-- un único UPDATE, dos peticiones concurrentes no pueden consumirlo dos veces.
-- name: ConsumeEmailToken :one
UPDATE user_email_tokens
SET used_at = NOW()
WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > NOW()
RETURNING user_id;

-- ConsumeEmailChangeToken es ConsumeEmailToken para email_change: además
-- del usuario devuelve el correo nuevo que guarda el token.
-- name: ConsumeEmailChangeToken :one
UPDATE user_email_tokens
SET used_at = NOW()
WHERE token_hash = $1 AND purpose = 'email_change' AND used_at IS NULL AND expires_at > NOW()
RETURNING user_id, new_email;

-- name: PurgeExpiredEmailTokens :execrows
DELETE FROM user_email_tokens
WHERE expires_at < NOW();
