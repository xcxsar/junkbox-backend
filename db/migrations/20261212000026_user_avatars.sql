-- +goose Up

-- USER-06: fotos de perfil subidas desde el dispositivo. Se guardan en la BD
-- (Render borra el disco en cada deploy) ya procesadas: recortadas, de hasta
-- 512×512 y en JPEG, o PNG si tienen transparencia. Solo se guarda la que
-- está en uso: una por usuario. Cada subida tiene un id nuevo, así que su URL
-- (GET /api/v1/avatars/{id}.jpg|png) es inmutable y se cachea un año.
CREATE TABLE user_avatars (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    content_type TEXT NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png')),
    data BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS user_avatars;
