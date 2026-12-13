-- Feeds de reseñas de Inicio (HOME-04). Devuelven las mismas columnas que
-- ListReviewsByTarget (reviews.sql). Paginan con keyset: se pide un
-- elemento de más para saber si hay otra página, y el cursor es la última
-- fila entregada. Todos los campos del cursor van juntos: si cursor_id es
-- NULL se devuelve la primera página.

-- ListPopularFeed ("Para ti"): reseñas de otros usuarios agrupadas por el día
-- local de la zona tz (del más reciente al más antiguo) y, dentro de cada
-- día, por popularity_score (2·Me gusta + 3·guardados + 4·comentarios). El orden es
-- (día, puntaje, fecha, id) descendente en todas las columnas, así que la
-- comparación de filas con el cursor es un solo "<". cursor_day viaja como
-- texto (AAAA-MM-DD) para que el driver no lo convierta de zona.
-- name: ListPopularFeed :many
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
WHERE r.user_id <> sqlc.arg(viewer_id)
  AND (
    sqlc.narg(cursor_id)::uuid IS NULL
    OR ((r.created_at AT TIME ZONE sqlc.arg(tz)::text)::date, r.popularity_score, r.created_at, r.id)
       < (sqlc.narg(cursor_day)::text::date, sqlc.narg(cursor_score)::int, sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid)
  )
ORDER BY (r.created_at AT TIME ZONE sqlc.arg(tz)::text)::date DESC, r.popularity_score DESC, r.created_at DESC, r.id DESC
LIMIT sqlc.arg(max_results)::int;

-- ListFollowingFeed ("Siguiendo"): reseñas de los usuarios que sigue
-- viewer_id, de la más nueva a la más antigua.
-- name: ListFollowingFeed :many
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
    TRUE::bool AS following_author
FROM reviews r
JOIN follows fo ON fo.followee_id = r.user_id AND fo.follower_id = sqlc.arg(viewer_id)
JOIN users u ON u.id = r.user_id
LEFT JOIN ratings rat ON rat.user_id = r.user_id
    AND (rat.song_id = r.song_id OR rat.album_id = r.album_id OR rat.artist_id = r.artist_id)
WHERE sqlc.narg(cursor_id)::uuid IS NULL
   OR (r.created_at, r.id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid)
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg(max_results)::int;

-- ListSavedReviews: reseñas guardadas por viewer_id (REV-01), del guardado
-- más reciente al más antiguo. Mismas columnas que ListReviewsByTarget más
-- saved_at (al final); el cursor es (saved_at, id de la reseña).
-- name: ListSavedReviews :many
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
    TRUE::bool AS saved_by_me,
    EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = sqlc.arg(viewer_id) AND f.followee_id = r.user_id)::bool AS following_author,
    s.created_at AS saved_at
FROM review_saves s
JOIN reviews r ON r.id = s.review_id
JOIN users u ON u.id = r.user_id
LEFT JOIN ratings rat ON rat.user_id = r.user_id
    AND (rat.song_id = r.song_id OR rat.album_id = r.album_id OR rat.artist_id = r.artist_id)
WHERE s.user_id = sqlc.arg(viewer_id)
  AND (
    sqlc.narg(cursor_id)::uuid IS NULL
    OR (s.created_at, s.review_id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid)
  )
ORDER BY s.created_at DESC, s.review_id DESC
LIMIT sqlc.arg(max_results)::int;

-- ListUserReviews: reseñas de user_id (PROF-01), de la publicada más
-- recientemente a la más antigua (idx_reviews_user_created). target_type
-- (song | album | artist) es opcional: NULL = todas.
-- name: ListUserReviews :many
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
WHERE r.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(target_type)::text IS NULL
       OR (sqlc.narg(target_type)::text = 'song' AND r.song_id IS NOT NULL)
       OR (sqlc.narg(target_type)::text = 'album' AND r.album_id IS NOT NULL)
       OR (sqlc.narg(target_type)::text = 'artist' AND r.artist_id IS NOT NULL))
  AND (
    sqlc.narg(cursor_id)::uuid IS NULL
    OR (r.created_at, r.id) < (sqlc.narg(cursor_created_at)::timestamptz, sqlc.narg(cursor_id)::uuid)
  )
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg(max_results)::int;

-- CountUserReviews: total de ListUserReviews con el mismo filtro.
-- name: CountUserReviews :one
SELECT count(*) FROM reviews r
WHERE r.user_id = sqlc.arg(user_id)
  AND (sqlc.narg(target_type)::text IS NULL
       OR (sqlc.narg(target_type)::text = 'song' AND r.song_id IS NOT NULL)
       OR (sqlc.narg(target_type)::text = 'album' AND r.album_id IS NOT NULL)
       OR (sqlc.narg(target_type)::text = 'artist' AND r.artist_id IS NOT NULL));

-- ResolveUserID: id del usuario por UUID o username (el otro va vacío:
-- uuid.Nil / '').
-- name: ResolveUserID :one
SELECT id FROM users
WHERE id = sqlc.arg(id)::uuid OR username = sqlc.arg(username)::text
LIMIT 1;
