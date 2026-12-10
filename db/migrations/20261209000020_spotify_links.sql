-- +goose Up

-- SPOT-01: cuenta de Spotify vinculada a cada usuario (Authorization Code
-- con PKCE). Los tokens se guardan cifrados con AES-256-GCM
-- (SPOTIFY_TOKEN_KEYS) y ligados al user_id: "<id de clave>:<base64url>".
-- Una cuenta de Spotify solo puede estar vinculada a un usuario.
CREATE TABLE spotify_links (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    spotify_user_id TEXT NOT NULL CONSTRAINT spotify_links_spotify_user_id_key UNIQUE,
    -- display_name y product pueden faltar en /v1/me (Spotify los devuelve
    -- null o los omite según la cuenta y el modo de la app).
    display_name TEXT,
    product TEXT,
    scopes TEXT NOT NULL,
    access_token_enc TEXT NOT NULL,
    refresh_token_enc TEXT NOT NULL,
    -- Vencimiento del access token.
    expires_at TIMESTAMPTZ NOT NULL,
    linked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trigger_spotify_links_updated_at
BEFORE UPDATE ON spotify_links
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

-- state de OAuth pendientes entre GET /spotify/link y el callback. Se
-- guarda el SHA-256 del state (como en user_email_tokens) y el code_verifier
-- de PKCE cifrado. Cada state se consume una sola vez.
CREATE TABLE spotify_oauth_states (
    state_hash CHAR(64) PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_verifier_enc TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_spotify_oauth_states_user ON spotify_oauth_states(user_id, created_at);
CREATE INDEX idx_spotify_oauth_states_expires_at ON spotify_oauth_states(expires_at);

-- +goose Down
DROP TABLE IF EXISTS spotify_oauth_states;
DROP TABLE IF EXISTS spotify_links;
