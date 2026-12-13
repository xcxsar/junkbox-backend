-- Vista previa de 30 s desde Deezer (PLAY-01). Ver la migración
-- 20261212000029_track_previews.sql.

-- GetTrackPreview acepta el id local o el track_id de Spotify, como
-- GetTrack; el otro se pasa vacío (0 / '').
-- name: GetTrackPreview :one
SELECT id, isrc, deezer_id, preview_url, preview_expires_at, preview_status
FROM song_metadata
WHERE id = sqlc.arg(id)::int OR track_id = sqlc.arg(spotify_id)::text
LIMIT 1;

-- name: SaveTrackPreview :exec
UPDATE song_metadata
SET deezer_id = sqlc.arg(deezer_id),
    preview_url = sqlc.arg(preview_url),
    preview_expires_at = sqlc.arg(preview_expires_at),
    preview_status = 'found',
    preview_checked_at = NOW()
WHERE id = sqlc.arg(id);

-- name: MarkTrackPreviewNotFound :exec
UPDATE song_metadata
SET deezer_id = NULL,
    preview_url = NULL,
    preview_expires_at = NULL,
    preview_status = 'not_found',
    preview_checked_at = NOW()
WHERE id = sqlc.arg(id);
