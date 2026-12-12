-- Calificaciones (Fase 4). Un voto por usuario y objetivo: votar de nuevo
-- reemplaza el puntaje. Hay un upsert por objetivo porque cada ON CONFLICT
-- necesita su propio índice único parcial. El trigger trigger_ratings_stats
-- mantiene ratings_count / avg_rating del objetivo.
-- inserted distingue alta (201) de actualización (200): xmax = 0 solo en la
-- versión de fila recién insertada.

-- name: UpsertSongRating :one
INSERT INTO ratings (user_id, song_id, score)
VALUES (sqlc.arg(user_id), sqlc.arg(song_id)::int, sqlc.arg(score))
ON CONFLICT (song_id, user_id) WHERE song_id IS NOT NULL
DO UPDATE SET score = EXCLUDED.score
RETURNING id, user_id, song_id, album_id, artist_id, score, created_at, updated_at,
    (xmax::text = '0')::bool AS inserted;

-- name: UpsertAlbumRating :one
INSERT INTO ratings (user_id, album_id, score)
VALUES (sqlc.arg(user_id), sqlc.arg(album_id)::uuid, sqlc.arg(score))
ON CONFLICT (album_id, user_id) WHERE album_id IS NOT NULL
DO UPDATE SET score = EXCLUDED.score
RETURNING id, user_id, song_id, album_id, artist_id, score, created_at, updated_at,
    (xmax::text = '0')::bool AS inserted;

-- name: UpsertArtistRating :one
INSERT INTO ratings (user_id, artist_id, score)
VALUES (sqlc.arg(user_id), sqlc.arg(artist_id)::uuid, sqlc.arg(score))
ON CONFLICT (artist_id, user_id) WHERE artist_id IS NOT NULL
DO UPDATE SET score = EXCLUDED.score
RETURNING id, user_id, song_id, album_id, artist_id, score, created_at, updated_at,
    (xmax::text = '0')::bool AS inserted;

-- GetUserRating busca el voto del usuario sobre un objetivo. Solo uno de
-- song_id / album_id / artist_id llega con valor; las comparaciones con NULL
-- se descartan y queda la del índice único correspondiente.
-- name: GetUserRating :one
SELECT id, user_id, song_id, album_id, artist_id, score, created_at, updated_at
FROM ratings
WHERE user_id = sqlc.arg(user_id)
  AND (song_id = sqlc.narg(song_id)::int
       OR album_id = sqlc.narg(album_id)::uuid
       OR artist_id = sqlc.narg(artist_id)::uuid);

-- name: GetRatingByID :one
SELECT id, user_id, song_id, album_id, artist_id, score, created_at, updated_at
FROM ratings
WHERE id = $1;

-- name: DeleteRating :execrows
DELETE FROM ratings WHERE id = $1;

-- RATE-01: reparto de votos por media estrella de un objetivo, para el
-- detalle. Usa los índices parciales (objetivo, user_id). El servicio
-- calcula count y average con estas mismas filas para que siempre cuadren
-- con el reparto (una sola lectura).
-- name: GetSongRatingDistribution :many
SELECT score, count(*)::int AS votes
FROM ratings
WHERE song_id = $1
GROUP BY score;

-- name: GetAlbumRatingDistribution :many
SELECT score, count(*)::int AS votes
FROM ratings
WHERE album_id = $1
GROUP BY score;

-- name: GetArtistRatingDistribution :many
SELECT score, count(*)::int AS votes
FROM ratings
WHERE artist_id = $1
GROUP BY score;

-- ListUserRatings: calificaciones de user_id (PROF-02), del último cambio
-- de puntaje al más antiguo (idx_ratings_user_updated). target_type (song |
-- album | artist) es opcional: NULL = todas. review_id es la reseña del
-- mismo usuario sobre el mismo objetivo, si la hay (índices únicos de
-- reviews).
-- name: ListUserRatings :many
SELECT
    rt.id, rt.song_id, rt.album_id, rt.artist_id, rt.score, rt.created_at, rt.updated_at,
    rv.id AS review_id
FROM ratings rt
LEFT JOIN reviews rv ON rv.user_id = rt.user_id
    AND (rv.song_id = rt.song_id OR rv.album_id = rt.album_id OR rv.artist_id = rt.artist_id)
WHERE rt.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(target_type)::text IS NULL
       OR (sqlc.narg(target_type)::text = 'song' AND rt.song_id IS NOT NULL)
       OR (sqlc.narg(target_type)::text = 'album' AND rt.album_id IS NOT NULL)
       OR (sqlc.narg(target_type)::text = 'artist' AND rt.artist_id IS NOT NULL))
  AND (
    sqlc.narg(cursor_id)::uuid IS NULL
    OR (rt.updated_at, rt.id) < (sqlc.narg(cursor_updated_at)::timestamptz, sqlc.narg(cursor_id)::uuid)
  )
ORDER BY rt.updated_at DESC, rt.id DESC
LIMIT sqlc.arg(max_results)::int;

-- CountUserRatings: total de ListUserRatings con el mismo filtro.
-- name: CountUserRatings :one
SELECT count(*) FROM ratings rt
WHERE rt.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(target_type)::text IS NULL
       OR (sqlc.narg(target_type)::text = 'song' AND rt.song_id IS NOT NULL)
       OR (sqlc.narg(target_type)::text = 'album' AND rt.album_id IS NOT NULL)
       OR (sqlc.narg(target_type)::text = 'artist' AND rt.artist_id IS NOT NULL));
