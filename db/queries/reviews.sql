-- Reseñas (Fase 4). Una por usuario y objetivo; el índice único parcial
-- rechaza la segunda con 23505. rating_score es el voto actual del autor
-- sobre el mismo objetivo (NULL si no calificó).
-- En los filtros por objetivo solo uno de song_id / album_id / artist_id
-- llega con valor; las comparaciones con NULL se descartan.
-- Las consultas que devuelven reseñas (aquí y en feed.sql) tienen las mismas
-- columnas: el servicio convierte todas las filas a ListReviewsByTargetRow.
-- liked_by_me, saved_by_me y following_author son del usuario que pide
-- (viewer_id).

-- Los dos campos del fragmento (REV-03) van juntos o ninguno; los CHECK de
-- reviews lo garantizan.
-- name: CreateReview :one
INSERT INTO reviews (user_id, song_id, album_id, artist_id, title, content, snippet_start_ms, snippet_duration_ms)
VALUES (
    sqlc.arg(user_id), sqlc.narg(song_id)::int, sqlc.narg(album_id)::uuid,
    sqlc.narg(artist_id)::uuid, sqlc.narg(title), sqlc.arg(content),
    sqlc.narg(snippet_start_ms)::int, sqlc.narg(snippet_duration_ms)::int
)
RETURNING id;

-- name: GetReviewByID :one
SELECT
    r.id, r.user_id, r.song_id, r.album_id, r.artist_id, r.title, r.content,
    r.likes_count, r.created_at, r.updated_at,
    u.username AS author_username,
    u.display_name AS author_display_name,
    u.avatar_url AS author_avatar_url,
    rat.score AS rating_score,
    r.comments_count, r.popularity_score,
    r.snippet_start_ms, r.snippet_duration_ms,
    EXISTS (SELECT 1 FROM review_likes l WHERE l.review_id = r.id AND l.user_id = sqlc.arg(viewer_id))::bool AS liked_by_me,
    EXISTS (SELECT 1 FROM review_saves sv WHERE sv.review_id = r.id AND sv.user_id = sqlc.arg(viewer_id))::bool AS saved_by_me,
    EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = sqlc.arg(viewer_id) AND f.followee_id = r.user_id)::bool AS following_author
FROM reviews r
JOIN users u ON u.id = r.user_id
LEFT JOIN ratings rat ON rat.user_id = r.user_id
    AND (rat.song_id = r.song_id OR rat.album_id = r.album_id OR rat.artist_id = r.artist_id)
WHERE r.id = sqlc.arg(id);

-- name: ListReviewsByTarget :many
SELECT
    r.id, r.user_id, r.song_id, r.album_id, r.artist_id, r.title, r.content,
    r.likes_count, r.created_at, r.updated_at,
    u.username AS author_username,
    u.display_name AS author_display_name,
    u.avatar_url AS author_avatar_url,
    rat.score AS rating_score,
    r.comments_count, r.popularity_score,
    r.snippet_start_ms, r.snippet_duration_ms,
    EXISTS (SELECT 1 FROM review_likes l WHERE l.review_id = r.id AND l.user_id = sqlc.arg(viewer_id))::bool AS liked_by_me,
    EXISTS (SELECT 1 FROM review_saves sv WHERE sv.review_id = r.id AND sv.user_id = sqlc.arg(viewer_id))::bool AS saved_by_me,
    EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = sqlc.arg(viewer_id) AND f.followee_id = r.user_id)::bool AS following_author
FROM reviews r
JOIN users u ON u.id = r.user_id
LEFT JOIN ratings rat ON rat.user_id = r.user_id
    AND (rat.song_id = r.song_id OR rat.album_id = r.album_id OR rat.artist_id = r.artist_id)
WHERE r.song_id = sqlc.narg(song_id)::int
   OR r.album_id = sqlc.narg(album_id)::uuid
   OR r.artist_id = sqlc.narg(artist_id)::uuid
ORDER BY r.created_at DESC, r.id
LIMIT sqlc.arg(max_results) OFFSET sqlc.arg(skip);

-- name: CountReviewsByTarget :one
SELECT count(*)
FROM reviews
WHERE song_id = sqlc.narg(song_id)::int
   OR album_id = sqlc.narg(album_id)::uuid
   OR artist_id = sqlc.narg(artist_id)::uuid;

-- UpdateReview reemplaza título, contenido y fragmento (omitirlos los quita).
-- name: UpdateReview :execrows
UPDATE reviews
SET title = sqlc.narg(title), content = sqlc.arg(content),
    snippet_start_ms = sqlc.narg(snippet_start_ms)::int,
    snippet_duration_ms = sqlc.narg(snippet_duration_ms)::int
WHERE id = sqlc.arg(id);

-- GetReviewSong devuelve la canción reseñada y su duración, para validar el
-- fragmento al editar (REV-03). song_id es NULL en reseñas de álbumes o
-- artistas.
-- name: GetReviewSong :one
SELECT r.song_id, s.duration_ms
FROM reviews r
LEFT JOIN song_metadata s ON s.id = r.song_id
WHERE r.id = $1;

-- name: DeleteReview :execrows
DELETE FROM reviews WHERE id = $1;

-- GetUserReviewIDByTarget devuelve el id de la reseña del usuario sobre un
-- objetivo (REV-02). Usa los índices únicos parciales (objetivo, user_id).
-- name: GetUserReviewIDByTarget :one
SELECT id
FROM reviews
WHERE user_id = sqlc.arg(user_id)
  AND (song_id = sqlc.narg(song_id)::int
       OR album_id = sqlc.narg(album_id)::uuid
       OR artist_id = sqlc.narg(artist_id)::uuid);

-- name: GetReviewOwner :one
SELECT user_id FROM reviews WHERE id = $1;

-- GetSongDuration devuelve la duración de una canción, para validar el
-- fragmento al publicar una reseña (REV-03).
-- name: GetSongDuration :one
SELECT duration_ms FROM song_metadata WHERE id = $1;
