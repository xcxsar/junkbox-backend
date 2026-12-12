-- Eliminación de la cuenta (USER-05). Corren en orden dentro de la
-- transacción de postgres.AccountTx.DeleteAccount. DeleteUser dispara
-- prepare_user_comments_deletion (sus comentarios) y la cascada borra el
-- resto; los triggers recalculan promedios y contadores.

-- LockUserForDeletion bloquea la fila del usuario: una escritura suya que
-- llegue a la vez (su FK toma FOR KEY SHARE sobre users) espera y, al
-- confirmarse el borrado, falla.
-- name: LockUserForDeletion :one
SELECT id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at, email_verified_at, username_changed_at
FROM users
WHERE id = $1
FOR UPDATE;

-- name: HasSpotifyLink :one
SELECT EXISTS (SELECT 1 FROM spotify_links WHERE user_id = $1);

-- DeletePendingEmailsForUser quita de la cola los correos sin enviar a su
-- correo o al nuevo de un cambio pendiente (sus enlaces dejarán de servir),
-- salvo que la dirección sea de otra cuenta.
-- name: DeletePendingEmailsForUser :exec
DELETE FROM email_outbox o
WHERE o.sent_at IS NULL AND o.failed_at IS NULL
  AND lower(o.to_address) IN (
    SELECT lower(u.email) FROM users u WHERE u.id = sqlc.arg(user_id)
    UNION
    SELECT lower(t.new_email) FROM user_email_tokens t
    WHERE t.user_id = sqlc.arg(user_id) AND t.new_email IS NOT NULL
  )
  AND NOT EXISTS (
    SELECT 1 FROM users other
    WHERE lower(other.email) = lower(o.to_address) AND other.id <> sqlc.arg(user_id)
  );

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = $1;
