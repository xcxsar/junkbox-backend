-- name: CreateUser :one
INSERT INTO users (
    username, email, hashed_password, display_name, avatar_url
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING id, username, email, display_name, avatar_url, created_at, updated_at, email_verified_at;

-- name: GetUserByEmail :one
SELECT id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at, email_verified_at, username_changed_at
FROM users
WHERE email = $1;

-- name: GetUserByUsername :one
SELECT id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at, email_verified_at, username_changed_at
FROM users
WHERE username = $1;

-- name: GetUserByID :one
SELECT id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at, email_verified_at, username_changed_at
FROM users
WHERE id = $1;

-- name: ExistsUserByEmailOrUsername :one
SELECT EXISTS (
    SELECT 1 FROM users
    WHERE email = $1 OR username = $2
);

-- name: UpdateUserPassword :exec
UPDATE users
SET hashed_password = $2
WHERE id = $1;

-- name: MarkEmailVerified :exec
UPDATE users
SET email_verified_at = COALESCE(email_verified_at, NOW())
WHERE id = $1;

-- UpdateUserProfile (USER-01) aplica solo los campos enviados: display_name
-- y username NULL = no cambiar; avatar_url se cambia solo con set_avatar_url,
-- y si además va NULL vuelve al robot por defecto (USER-03):
-- default_avatar_base || el username resultante. Un username distinto del actual exige que haya pasado
-- el cooldown desde el último cambio y renueva username_changed_at; si no ha
-- pasado, no actualiza nada y no devuelve filas.
-- USER-06: si cambia avatar_url y ya no apunta a la foto subida, la foto
-- se borra (solo se guarda la que está en uso). Va después del UPDATE para
-- no borrarla si el UPDATE no se aplica.
-- name: UpdateUserProfile :one
WITH updated AS (
UPDATE users SET
    display_name = COALESCE(sqlc.narg(display_name), display_name),
    avatar_url = CASE
        WHEN sqlc.arg(set_avatar_url)::bool
            THEN COALESCE(sqlc.narg(avatar_url)::text, sqlc.arg(default_avatar_base)::text || COALESCE(sqlc.narg(username)::text, username))
        ELSE avatar_url
    END,
    username = COALESCE(sqlc.narg(username)::text, username),
    username_changed_at = CASE
        WHEN sqlc.narg(username)::text IS NOT NULL AND sqlc.narg(username)::text <> username THEN NOW()
        ELSE username_changed_at
    END
WHERE users.id = sqlc.arg(id)
  AND (sqlc.narg(username)::text IS NULL
       OR sqlc.narg(username)::text = username
       OR username_changed_at IS NULL
       OR username_changed_at <= NOW() - make_interval(secs => sqlc.arg(cooldown_seconds)::float8))
RETURNING id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at, email_verified_at, username_changed_at
), dropped AS (
    DELETE FROM user_avatars a
    USING updated u
    WHERE a.user_id = u.id AND sqlc.arg(set_avatar_url)::bool
      AND position(a.id::text IN u.avatar_url) = 0
)
SELECT updated.id, updated.username, updated.email, updated.hashed_password, updated.display_name,
    updated.avatar_url, updated.created_at, updated.updated_at, updated.email_verified_at, updated.username_changed_at
FROM updated;

-- name: UpdateUserEmail :exec
UPDATE users
SET email = $2
WHERE id = $1;
