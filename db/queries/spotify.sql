-- PruneSpotifyOAuthStates deja al usuario como mucho keep states vigentes
-- (los más recientes) y borra sus vencidos. Se llama antes de insertar uno
-- nuevo con keep = límite - 1.
-- name: PruneSpotifyOAuthStates :exec
DELETE FROM spotify_oauth_states s
WHERE s.user_id = sqlc.arg(user_id)
  AND (s.expires_at <= NOW()
       OR s.state_hash NOT IN (
           SELECT k.state_hash FROM spotify_oauth_states k
           WHERE k.user_id = sqlc.arg(user_id) AND k.expires_at > NOW()
           ORDER BY k.created_at DESC
           LIMIT sqlc.arg(keep)::int
       ));

-- name: InsertSpotifyOAuthState :exec
INSERT INTO spotify_oauth_states (state_hash, user_id, code_verifier_enc, expires_at)
VALUES ($1, $2, $3, $4);

-- ConsumeSpotifyOAuthState borra el state y lo devuelve (un solo uso),
-- también si ya venció: el servicio distingue el vencido del desconocido.
-- name: ConsumeSpotifyOAuthState :one
DELETE FROM spotify_oauth_states
WHERE state_hash = $1
RETURNING user_id, code_verifier_enc, expires_at;

-- name: PurgeExpiredSpotifyOAuthStates :execrows
DELETE FROM spotify_oauth_states WHERE expires_at <= NOW();

-- UpsertSpotifyLink crea o reemplaza la vinculación del usuario. Si la
-- cuenta de Spotify ya está vinculada a otro usuario falla con
-- unique_violation (spotify_links_spotify_user_id_key).
-- name: UpsertSpotifyLink :exec
INSERT INTO spotify_links (user_id, spotify_user_id, display_name, product, scopes, access_token_enc, refresh_token_enc, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id) DO UPDATE SET
    spotify_user_id = EXCLUDED.spotify_user_id,
    display_name = EXCLUDED.display_name,
    product = EXCLUDED.product,
    scopes = EXCLUDED.scopes,
    access_token_enc = EXCLUDED.access_token_enc,
    refresh_token_enc = EXCLUDED.refresh_token_enc,
    expires_at = EXCLUDED.expires_at,
    linked_at = NOW();

-- name: GetSpotifyLink :one
SELECT * FROM spotify_links WHERE user_id = $1;

-- GetSpotifyLinkForUpdate bloquea la fila durante la renovación del token
-- para que dos peticiones no renueven a la vez.
-- name: GetSpotifyLinkForUpdate :one
SELECT * FROM spotify_links WHERE user_id = $1 FOR UPDATE;

-- name: UpdateSpotifyLinkTokens :exec
UPDATE spotify_links SET
    access_token_enc = $2,
    refresh_token_enc = $3,
    expires_at = $4,
    display_name = $5,
    product = $6,
    scopes = $7
WHERE user_id = $1;

-- name: DeleteSpotifyLink :exec
DELETE FROM spotify_links WHERE user_id = $1;

-- GetSpotifyLinkSummary es lo que se expone en el perfil (UserProfile.spotify).
-- product no se expone: con la app en Development Mode Spotify no lo
-- devuelve (SPOT-01); se sigue guardando por si llega a devolverlo.
-- name: GetSpotifyLinkSummary :one
SELECT display_name FROM spotify_links WHERE user_id = $1;
