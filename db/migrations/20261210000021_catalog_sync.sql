-- +goose Up

-- CAT-01 (1): resolución del spotify_id de los artistas del CSV a partir de
-- una de sus canciones (GET /v1/tracks/{track_id}). Intentos y próximo
-- intento, como enrich_attempts para la foto.
ALTER TABLE artists
    ADD COLUMN spotify_resolve_attempts INT NOT NULL DEFAULT 0,
    ADD COLUMN spotify_resolve_next_at TIMESTAMPTZ;

-- CAT-01 (2): sincronizaciones completas de la discografía. Un worker las
-- procesa de una en una; la tabla sobrevive a reinicios y guarda el
-- historial con el que se calculan el estado (ArtistDetail.discography), la
-- frescura (7 días) y el límite diario por usuario.
CREATE TABLE catalog_sync_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    artist_id UUID NOT NULL REFERENCES artists(id) ON DELETE CASCADE,
    -- NULL en las automáticas (al abrir el detalle) y si se borra el usuario.
    requested_by UUID REFERENCES users(id) ON DELETE SET NULL,
    source TEXT NOT NULL CONSTRAINT catalog_sync_jobs_source_check CHECK (source IN ('manual', 'auto')),
    status TEXT NOT NULL DEFAULT 'queued'
        CONSTRAINT catalog_sync_jobs_status_check CHECK (status IN ('queued', 'running', 'done', 'failed')),
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

-- Como mucho una sincronización activa por artista.
CREATE UNIQUE INDEX uq_catalog_sync_jobs_active ON catalog_sync_jobs(artist_id)
    WHERE status IN ('queued', 'running');
CREATE INDEX idx_catalog_sync_jobs_queue ON catalog_sync_jobs(created_at) WHERE status = 'queued';
CREATE INDEX idx_catalog_sync_jobs_artist ON catalog_sync_jobs(artist_id, finished_at DESC);
CREATE INDEX idx_catalog_sync_jobs_user ON catalog_sync_jobs(requested_by, created_at)
    WHERE source = 'manual';

-- +goose Down
DROP TABLE IF EXISTS catalog_sync_jobs;
ALTER TABLE artists
    DROP COLUMN IF EXISTS spotify_resolve_next_at,
    DROP COLUMN IF EXISTS spotify_resolve_attempts;
