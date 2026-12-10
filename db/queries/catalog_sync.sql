-- InsertCatalogSyncJob encola una sincronización. Sin filas si el artista
-- ya tiene una activa (en cola o en curso).
-- name: InsertCatalogSyncJob :one
INSERT INTO catalog_sync_jobs (artist_id, requested_by, source)
VALUES ($1, $2, $3)
ON CONFLICT (artist_id) WHERE status IN ('queued', 'running') DO NOTHING
RETURNING id;

-- GetArtistSyncState resume las sincronizaciones del artista: la activa
-- (si hay; '' si no), cuándo terminó la última exitosa (época Unix si
-- nunca), y cómo y cuándo terminó la última ('' y época Unix si ninguna).
-- name: GetArtistSyncState :one
SELECT
    coalesce((SELECT j.status FROM catalog_sync_jobs j
              WHERE j.artist_id = sqlc.arg(artist_id)::uuid AND j.status IN ('queued', 'running')
              LIMIT 1), '')::text AS active_status,
    coalesce((SELECT max(j.finished_at) FROM catalog_sync_jobs j
              WHERE j.artist_id = sqlc.arg(artist_id)::uuid AND j.status = 'done'), 'epoch')::timestamptz AS last_done_at,
    coalesce((SELECT j.status FROM catalog_sync_jobs j
              WHERE j.artist_id = sqlc.arg(artist_id)::uuid AND j.status IN ('done', 'failed')
              ORDER BY j.finished_at DESC LIMIT 1), '')::text AS last_status,
    coalesce((SELECT max(j.finished_at) FROM catalog_sync_jobs j
              WHERE j.artist_id = sqlc.arg(artist_id)::uuid AND j.status IN ('done', 'failed')), 'epoch')::timestamptz AS last_finished_at;

-- name: CountActiveCatalogSyncJobs :one
SELECT count(*) FROM catalog_sync_jobs WHERE status IN ('queued', 'running');

-- CountUserCatalogSyncJobsSince cuenta las sincronizaciones manuales del
-- usuario desde since y devuelve la más antigua (para Retry-After).
-- name: CountUserCatalogSyncJobsSince :one
SELECT count(*) AS total, coalesce(min(created_at), 'epoch')::timestamptz AS oldest
FROM catalog_sync_jobs
WHERE requested_by = sqlc.arg(user_id)::uuid AND source = 'manual' AND created_at > sqlc.arg(since)::timestamptz;

-- ClaimNextCatalogSyncJob toma la siguiente sincronización en cola (las
-- manuales primero) y la pasa a running.
-- name: ClaimNextCatalogSyncJob :one
UPDATE catalog_sync_jobs
SET status = 'running', started_at = NOW()
WHERE id = (
    SELECT q.id FROM catalog_sync_jobs q
    WHERE q.status = 'queued'
    ORDER BY (q.source = 'manual') DESC, q.created_at
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING id, artist_id;

-- name: FinishCatalogSyncJob :exec
UPDATE catalog_sync_jobs
SET status = sqlc.arg(status), last_error = sqlc.narg(last_error), finished_at = NOW()
WHERE id = sqlc.arg(id);

-- RequeueRunningCatalogSyncJobs devuelve a la cola las que quedaron en
-- curso cuando se detuvo el servidor.
-- name: RequeueRunningCatalogSyncJobs :execrows
UPDATE catalog_sync_jobs SET status = 'queued', started_at = NULL WHERE status = 'running';

-- PurgeOldCatalogSyncJobs borra el historial de más de 30 días (la
-- frescura usa 7 días y el límite por usuario, 24 horas).
-- name: PurgeOldCatalogSyncJobs :execrows
DELETE FROM catalog_sync_jobs WHERE finished_at < NOW() - interval '30 days';
