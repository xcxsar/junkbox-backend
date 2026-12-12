-- AUTH-07. La ventana de 15 minutos debe coincidir con loginAttemptWindow
-- (internal/core/services/login_limit.go).

-- name: InsertLoginAttempt :one
INSERT INTO login_attempts (account_key, ip) VALUES ($1, $2) RETURNING id;

-- CountRecentLoginAttempts cuenta los intentos de los últimos 15 minutos,
-- sin contar el propio (exclude_id), por pareja cuenta+IP, por cuenta y por
-- IP, con el más antiguo de cada grupo (NOW() si no hay), que marca cuándo
-- vuelve a haber un intento disponible. Los marcados (cleared_at) solo
-- cuentan para la IP.
-- name: CountRecentLoginAttempts :one
SELECT
    COUNT(*) FILTER (WHERE account_key = sqlc.arg(account_key)::text AND ip = sqlc.arg(ip)::text AND cleared_at IS NULL)::int AS pair_attempts,
    COALESCE(MIN(created_at) FILTER (WHERE account_key = sqlc.arg(account_key)::text AND ip = sqlc.arg(ip)::text AND cleared_at IS NULL), NOW())::timestamptz AS pair_oldest,
    COUNT(*) FILTER (WHERE account_key = sqlc.arg(account_key)::text AND cleared_at IS NULL)::int AS account_attempts,
    COALESCE(MIN(created_at) FILTER (WHERE account_key = sqlc.arg(account_key)::text AND cleared_at IS NULL), NOW())::timestamptz AS account_oldest,
    COUNT(*) FILTER (WHERE ip = sqlc.arg(ip)::text)::int AS ip_attempts,
    COALESCE(MIN(created_at) FILTER (WHERE ip = sqlc.arg(ip)::text), NOW())::timestamptz AS ip_oldest
FROM login_attempts
WHERE created_at > NOW() - INTERVAL '15 minutes'
  AND (account_key = sqlc.arg(account_key)::text OR ip = sqlc.arg(ip)::text)
  AND id <> sqlc.arg(exclude_id)::uuid;

-- name: DeleteLoginAttempt :exec
DELETE FROM login_attempts WHERE id = $1;

-- ClearLoginAttempts marca los fallos de la cuenta: dejan de contar para
-- ella, pero siguen contando para la IP.
-- name: ClearLoginAttempts :exec
UPDATE login_attempts SET cleared_at = NOW()
WHERE account_key = $1 AND cleared_at IS NULL;

-- name: PurgeOldLoginAttempts :execrows
DELETE FROM login_attempts WHERE created_at < NOW() - INTERVAL '15 minutes';
