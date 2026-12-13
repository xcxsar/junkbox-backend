-- +goose Up

-- PLAY-01: vista previa de 30 s desde Deezer, buscada por ISRC.
-- Los listados no consultan Deezer: devuelven el enlace estable
-- /music/tracks/{id}/preview si la canción tiene ISRC y preview_status no es
-- 'not_found'. Al reproducir, el backend resuelve el MP3 y guarda aquí el
-- enlace firmado de Deezer (caduca en ~15 min) para reutilizarlo hasta
-- preview_expires_at.
--   unknown:   nunca se consultó (o se consultó y falló por red/cuota).
--   found:     Deezer la tiene; deezer_id sirve para renovar el enlace.
--   not_found: Deezer no la tiene (definitivo, preview_url sale null).
ALTER TABLE song_metadata
    ADD COLUMN deezer_id BIGINT,
    ADD COLUMN preview_url TEXT,
    ADD COLUMN preview_expires_at TIMESTAMPTZ,
    ADD COLUMN preview_status TEXT NOT NULL DEFAULT 'unknown'
        CHECK (preview_status IN ('unknown', 'found', 'not_found')),
    ADD COLUMN preview_checked_at TIMESTAMPTZ;

-- +goose Down

ALTER TABLE song_metadata
    DROP COLUMN IF EXISTS preview_checked_at,
    DROP COLUMN IF EXISTS preview_status,
    DROP COLUMN IF EXISTS preview_expires_at,
    DROP COLUMN IF EXISTS preview_url,
    DROP COLUMN IF EXISTS deezer_id;
