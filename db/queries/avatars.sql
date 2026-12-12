-- Fotos de perfil subidas (USER-06). ReplaceUserAvatar y SetUploadedAvatarURL
-- corren en la transacción de postgres.AvatarTx.

-- ReplaceUserAvatar guarda la foto nueva en lugar de la anterior.
-- name: ReplaceUserAvatar :exec
INSERT INTO user_avatars (id, user_id, content_type, data)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE SET
    id = EXCLUDED.id,
    content_type = EXCLUDED.content_type,
    data = EXCLUDED.data,
    created_at = NOW();

-- name: SetUploadedAvatarURL :one
UPDATE users SET avatar_url = $2
WHERE id = $1
RETURNING id, username, email, hashed_password, display_name, avatar_url, created_at, updated_at, email_verified_at, username_changed_at;

-- name: GetAvatar :one
SELECT content_type, data FROM user_avatars WHERE id = $1;
