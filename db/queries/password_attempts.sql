-- name: InsertPasswordAttempt :exec
INSERT INTO password_attempts (user_id) VALUES ($1);

-- CountRecentPasswordAttempts devuelve los intentos fallidos de la última
-- hora y el más antiguo de ellos (NOW() si no hay), que marca cuándo vuelve
-- a haber un intento disponible.
-- name: CountRecentPasswordAttempts :one
SELECT
    COUNT(*)::int AS attempts,
    COALESCE(MIN(created_at), NOW())::timestamptz AS oldest
FROM password_attempts
WHERE user_id = $1 AND created_at > NOW() - INTERVAL '1 hour';

-- name: DeletePasswordAttempts :exec
DELETE FROM password_attempts WHERE user_id = $1;

-- name: PurgeOldPasswordAttempts :execrows
DELETE FROM password_attempts WHERE created_at < NOW() - INTERVAL '1 hour';
