-- Consultas del catálogo musical (Fase 3). Ninguna selecciona la columna
-- embedding: sqlc no conoce el tipo vector, así que se expone como
-- has_embedding y se escribe como texto ('[a,b,...]'::vector).

-- La expresión f_unaccent(coalesce(track_name, '') || ' ' ||
-- coalesce(artist_name, '')) debe coincidir con la del índice
-- idx_song_metadata_search_unaccent_trgm. La consulta y el texto se comparan
-- sin tildes ("Zoe" encuentra a Zoé y es coincidencia exacta).
-- strict_word_similarity mide qué tan bien las palabras de la consulta aparecen
-- completas dentro del texto: "Yellow Coldplay" puntúa 1.0 contra "Yellow
-- Coldplay" y a "Espresso Sabrina Carpenter" le falta una palabra en "Nonsense
-- Sabrina Carpenter" (0.67). Los empates (casi siempre a 1.0) se resuelven
-- poniendo primero las coincidencias exactas (título, artista o título +
-- artista igual a la consulta), después la popularidad y al final
-- similarity(). Popularidad sola no basta: "Yellow" traería "Bodak Yellow"
-- antes que las canciones que se llaman "Yellow". exact también le dice al
-- servicio si la coincidencia es parcial ("Hoke" solo aparece dentro de
-- títulos) para consultar Spotify.

-- album_id, link_attempts y los campos artist_* (salvo la imagen) no se
-- exponen: el servicio los usa para decidir qué completar con Spotify.
-- name: SearchTracksTrigram :many
SELECT
    s.id, s.track_id, s.track_name, s.artist_name, s.year, s.genre,
    s.popularity, s.duration_ms, s.pending_embedding,
    (s.embedding IS NOT NULL)::bool AS has_embedding,
    al.title AS album_title,
    al.image_url AS album_image_url,
    ar.image_url AS artist_image_url,
    ar.spotify_id AS artist_spotify_id,
    (ar.enriched_at IS NOT NULL)::bool AS artist_enriched,
    coalesce(ar.enrich_attempts, 0)::int AS artist_enrich_attempts,
    s.album_id, s.link_attempts,
    s.ratings_count, s.avg_rating,
    (s.isrc IS NOT NULL AND s.preview_status <> 'not_found')::bool AS has_preview,
    strict_word_similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(coalesce(s.track_name, '') || ' ' || coalesce(s.artist_name, '')))::float8 AS score,
    (lower(f_unaccent(sqlc.arg(query)::text)) IN (
        lower(f_unaccent(coalesce(s.track_name, ''))),
        lower(f_unaccent(coalesce(s.artist_name, ''))),
        lower(f_unaccent(coalesce(s.track_name, '') || ' ' || coalesce(s.artist_name, '')))
    ))::bool AS exact
FROM song_metadata s
LEFT JOIN albums al ON al.id = s.album_id
LEFT JOIN artists ar ON ar.id = s.artist_id
WHERE f_unaccent(sqlc.arg(query)::text) <<% f_unaccent(coalesce(s.track_name, '') || ' ' || coalesce(s.artist_name, ''))
ORDER BY score DESC, exact DESC, s.popularity DESC NULLS LAST,
    similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(coalesce(s.track_name, '') || ' ' || coalesce(s.artist_name, ''))) DESC,
    s.id
LIMIT sqlc.arg(max_results);

-- Artistas y álbumes también se comparan sin tildes; f_unaccent(name) y
-- f_unaccent(title || ' ' || artist_name) deben coincidir con los índices
-- idx_artists_name_unaccent_trgm e idx_albums_search_unaccent_trgm.

-- name: SearchArtistsTrigram :many
SELECT
    id, spotify_id, name, genres, popularity, image_url, created_at,
    (enriched_at IS NOT NULL)::bool AS enriched, enrich_attempts,
    ratings_count, avg_rating,
    strict_word_similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(name))::float8 AS score
FROM artists
WHERE f_unaccent(sqlc.arg(query)::text) <<% f_unaccent(name)
ORDER BY score DESC, similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(name)) DESC, popularity DESC NULLS LAST, id
LIMIT sqlc.arg(max_results);

-- name: SearchAlbumsTrigram :many
SELECT
    id, spotify_id, title, artist_id, artist_name, release_year, album_type,
    image_url, total_tracks, created_at, ratings_count, avg_rating,
    strict_word_similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(title || ' ' || artist_name))::float8 AS score
FROM albums
WHERE f_unaccent(sqlc.arg(query)::text) <<% f_unaccent(title || ' ' || artist_name)
ORDER BY score DESC, similarity(f_unaccent(sqlc.arg(query)::text), f_unaccent(title || ' ' || artist_name)) DESC, id
LIMIT sqlc.arg(max_results);

-- GetTrack acepta el id local o el track_id de Spotify; el otro se pasa
-- vacío (0 / '') para que solo coincida uno de los dos índices.

-- name: GetTrack :one
SELECT
    s.id, s.track_id, s.track_name, s.artist_name, s.artist_id, s.album_id,
    s.isrc, s.year, s.genre, s.popularity, s.duration_ms,
    s.danceability, s.energy, s.key, s.loudness, s.mode, s.speechiness,
    s.acousticness, s.instrumentalness, s.liveness, s.valence, s.tempo,
    s.time_signature, s.pending_embedding,
    (s.embedding IS NOT NULL)::bool AS has_embedding,
    al.title AS album_title,
    al.image_url AS album_image_url,
    ar.image_url AS artist_image_url,
    s.ratings_count, s.avg_rating,
    (s.isrc IS NOT NULL AND s.preview_status <> 'not_found')::bool AS has_preview,
    ar.spotify_id AS artist_spotify_id,
    (ar.enriched_at IS NOT NULL)::bool AS artist_enriched,
    coalesce(ar.enrich_attempts, 0)::int AS artist_enrich_attempts,
    s.link_attempts
FROM song_metadata s
LEFT JOIN albums al ON al.id = s.album_id
LEFT JOIN artists ar ON ar.id = s.artist_id
WHERE s.id = sqlc.arg(id)::int OR s.track_id = sqlc.arg(spotify_id)::text
LIMIT 1;

-- name: GetArtist :one
SELECT id, spotify_id, name, genres, popularity, image_url, created_at,
    ratings_count, avg_rating,
    (enriched_at IS NOT NULL)::bool AS enriched, enrich_attempts,
    albums_synced_at, tracks_synced_at,
    spotify_resolve_attempts, spotify_resolve_next_at
FROM artists
WHERE id = sqlc.arg(id)::uuid OR spotify_id = sqlc.arg(spotify_id)::text
LIMIT 1;

-- name: GetAlbum :one
SELECT
    id, spotify_id, title, artist_id, artist_name, release_year, album_type,
    image_url, total_tracks, created_at, ratings_count, avg_rating,
    tracks_synced_at
FROM albums
WHERE id = sqlc.arg(id)::uuid OR spotify_id = sqlc.arg(spotify_id)::text
LIMIT 1;

-- name: ListTracksByAlbum :many
SELECT
    s.id, s.track_id, s.track_name, s.artist_name, s.year, s.genre,
    s.popularity, s.duration_ms, s.pending_embedding,
    (s.embedding IS NOT NULL)::bool AS has_embedding,
    ar.image_url AS artist_image_url,
    s.ratings_count, s.avg_rating,
    (s.isrc IS NOT NULL AND s.preview_status <> 'not_found')::bool AS has_preview
FROM song_metadata s
LEFT JOIN artists ar ON ar.id = s.artist_id
WHERE s.album_id = $1
ORDER BY s.disc_number NULLS LAST, s.track_number NULLS LAST, s.id;

-- --- Discografía de un artista (SEARCH-02) ---

-- ListTracksByArtist devuelve las mismas columnas que SearchTracksTrigram
-- (sin puntaje) para completar portadas e imágenes igual que la búsqueda.
-- Las canciones importadas de Spotify no traen popularity (Development
-- Mode): quedan después, por año y en orden del álbum.
-- name: ListTracksByArtist :many
SELECT
    s.id, s.track_id, s.track_name, s.artist_name, s.year, s.genre,
    s.popularity, s.duration_ms, s.pending_embedding,
    (s.embedding IS NOT NULL)::bool AS has_embedding,
    al.title AS album_title,
    al.image_url AS album_image_url,
    ar.image_url AS artist_image_url,
    ar.spotify_id AS artist_spotify_id,
    (ar.enriched_at IS NOT NULL)::bool AS artist_enriched,
    coalesce(ar.enrich_attempts, 0)::int AS artist_enrich_attempts,
    s.album_id, s.link_attempts,
    s.ratings_count, s.avg_rating,
    (s.isrc IS NOT NULL AND s.preview_status <> 'not_found')::bool AS has_preview
FROM song_metadata s
LEFT JOIN albums al ON al.id = s.album_id
LEFT JOIN artists ar ON ar.id = s.artist_id
WHERE s.artist_id = sqlc.arg(artist_id)::uuid
ORDER BY s.popularity DESC NULLS LAST, s.year DESC NULLS LAST, al.title NULLS LAST,
    s.disc_number NULLS LAST, s.track_number NULLS LAST, s.id
LIMIT sqlc.arg(max_results);

-- name: ListAlbumsByArtist :many
SELECT
    id, spotify_id, title, artist_id, artist_name, release_year, album_type,
    image_url, total_tracks, created_at, ratings_count, avg_rating
FROM albums
WHERE artist_id = sqlc.arg(artist_id)::uuid
ORDER BY release_year DESC NULLS LAST, (album_type = 'album') DESC, title, id
LIMIT sqlc.arg(max_results);

-- ListAlbumsToFillByArtist devuelve los álbumes del artista a los que les
-- faltan pistas y que aún no se completaron, primero los álbumes (más
-- pistas por llamada) y los más recientes.
-- name: ListAlbumsToFillByArtist :many
SELECT al.id, al.spotify_id
FROM albums al
WHERE al.artist_id = sqlc.arg(artist_id)::uuid
  AND al.spotify_id IS NOT NULL
  AND al.tracks_synced_at IS NULL
  AND al.total_tracks > (SELECT count(*) FROM song_metadata s WHERE s.album_id = al.id)
ORDER BY (al.album_type = 'album') DESC, al.release_year DESC NULLS LAST, al.id
LIMIT sqlc.arg(max_results);

-- name: MarkArtistAlbumsSynced :exec
UPDATE artists SET albums_synced_at = NOW() WHERE id = $1;

-- name: MarkArtistTracksSynced :exec
UPDATE artists SET tracks_synced_at = NOW() WHERE id = $1;

-- name: MarkAlbumTracksSynced :exec
UPDATE albums SET tracks_synced_at = NOW() WHERE id = $1;

-- --- Importación desde Spotify (CatalogImporter, dentro de una transacción) ---

-- name: GetArtistIDBySpotifyID :one
SELECT id FROM artists WHERE spotify_id = $1;

-- ClaimArtistByName asigna el spotify_id a un artista del CSV homónimo
-- (spotify_id NULL). No devuelve filas si no hay ninguno libre.
-- name: ClaimArtistByName :one
UPDATE artists
SET spotify_id = sqlc.arg(spotify_id),
    genres = CASE WHEN cardinality(sqlc.arg(genres)::text[]) > 0 THEN sqlc.arg(genres)::text[] ELSE genres END,
    popularity = coalesce(sqlc.narg(popularity), popularity),
    image_url = coalesce(sqlc.narg(image_url), image_url)
WHERE id = (
    SELECT a.id FROM artists a
    WHERE a.name = sqlc.arg(name) AND a.spotify_id IS NULL
    ORDER BY a.created_at
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
RETURNING id, image_url, (enriched_at IS NOT NULL)::bool AS enriched, enrich_attempts;

-- Los artistas simplificados de una búsqueda de canciones no traen géneros,
-- popularidad ni imagen: en conflicto no se pisan los valores conocidos.
-- name: UpsertArtistBySpotifyID :one
INSERT INTO artists (spotify_id, name, genres, popularity, image_url)
VALUES (sqlc.arg(spotify_id), sqlc.arg(name), sqlc.arg(genres)::text[], sqlc.narg(popularity), sqlc.narg(image_url))
ON CONFLICT (spotify_id) DO UPDATE SET
    name = EXCLUDED.name,
    genres = CASE WHEN cardinality(EXCLUDED.genres) > 0 THEN EXCLUDED.genres ELSE artists.genres END,
    popularity = coalesce(EXCLUDED.popularity, artists.popularity),
    image_url = coalesce(EXCLUDED.image_url, artists.image_url)
RETURNING id, image_url, (enriched_at IS NOT NULL)::bool AS enriched, enrich_attempts;

-- name: UpsertAlbum :one
INSERT INTO albums (
    spotify_id, title, artist_id, artist_name, release_year, album_type, image_url, total_tracks
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
ON CONFLICT (spotify_id) DO UPDATE SET
    title = EXCLUDED.title,
    artist_id = coalesce(EXCLUDED.artist_id, albums.artist_id),
    artist_name = EXCLUDED.artist_name,
    release_year = coalesce(EXCLUDED.release_year, albums.release_year),
    album_type = EXCLUDED.album_type,
    image_url = coalesce(EXCLUDED.image_url, albums.image_url),
    total_tracks = EXCLUDED.total_tracks
RETURNING id, image_url;

-- Una canción del CSV que ya tiene embedding conserva sus datos históricos;
-- solo se completan los enlaces y el ISRC. pending_embedding queda TRUE solo
-- si aún no hay vector.
-- Con defer_embedding (sincronización completa, CAT-01) una canción nueva
-- entra con pending_embedding = FALSE y sin vector ("diferida"): el worker
-- de embeddings no la toma hasta que alguien la ve o la califica
-- (UndeferSongEmbedding). Una existente conserva su estado.
-- name: UpsertSongFromSpotify :one
INSERT INTO song_metadata (
    track_id, track_name, artist_name, popularity, year, duration_ms,
    isrc, artist_id, album_id, disc_number, track_number, pending_embedding
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOT sqlc.arg(defer_embedding)::bool
)
ON CONFLICT (track_id) DO UPDATE SET
    track_name = coalesce(song_metadata.track_name, EXCLUDED.track_name),
    artist_name = coalesce(song_metadata.artist_name, EXCLUDED.artist_name),
    popularity = coalesce(EXCLUDED.popularity, song_metadata.popularity),
    year = coalesce(song_metadata.year, EXCLUDED.year),
    duration_ms = coalesce(song_metadata.duration_ms, EXCLUDED.duration_ms),
    isrc = coalesce(EXCLUDED.isrc, song_metadata.isrc),
    artist_id = coalesce(EXCLUDED.artist_id, song_metadata.artist_id),
    album_id = coalesce(EXCLUDED.album_id, song_metadata.album_id),
    disc_number = coalesce(EXCLUDED.disc_number, song_metadata.disc_number),
    track_number = coalesce(EXCLUDED.track_number, song_metadata.track_number),
    pending_embedding = CASE WHEN sqlc.arg(defer_embedding)::bool THEN song_metadata.pending_embedding
                             ELSE song_metadata.embedding IS NULL END
RETURNING
    id, track_id, track_name, artist_name, year, genre, popularity, duration_ms,
    isrc, embedding_attempts, pending_embedding,
    (embedding IS NOT NULL)::bool AS has_embedding,
    ratings_count, avg_rating,
    (isrc IS NOT NULL AND preview_status <> 'not_found')::bool AS has_preview;

-- --- Enriquecimiento con Spotify (imágenes de artistas y enlace de canciones del CSV) ---

-- UpdateArtistEnrichment guarda lo que devolvió GET /v1/artists/{id} y marca
-- al artista como consultado aunque Spotify no tenga imagen.
-- name: UpdateArtistEnrichment :one
UPDATE artists
SET genres = CASE WHEN cardinality(sqlc.arg(genres)::text[]) > 0 THEN sqlc.arg(genres)::text[] ELSE genres END,
    popularity = coalesce(sqlc.narg(popularity), popularity),
    image_url = coalesce(sqlc.narg(image_url), image_url),
    enriched_at = NOW(),
    next_enrich_attempt_at = NULL
WHERE spotify_id = sqlc.arg(spotify_id)
RETURNING image_url;

-- Backoff exponencial: retry_base_seconds · 2^intentos.
-- name: MarkArtistEnrichmentFailed :exec
UPDATE artists
SET enrich_attempts = enrich_attempts + 1,
    next_enrich_attempt_at = NOW() + make_interval(secs => sqlc.arg(retry_base_seconds)::float8 * power(2, least(enrich_attempts, 10)))
WHERE spotify_id = sqlc.arg(spotify_id) AND enriched_at IS NULL;

-- give_up (la canción ya no existe en Spotify) agota los intentos.
-- name: MarkSongLinkFailed :exec
UPDATE song_metadata
SET link_attempts = CASE WHEN sqlc.arg(give_up)::bool THEN greatest(link_attempts, sqlc.arg(max_attempts)::int) ELSE link_attempts + 1 END,
    next_link_attempt_at = NOW() + make_interval(secs => sqlc.arg(retry_base_seconds)::float8 * power(2, least(link_attempts, 10)))
WHERE track_id = sqlc.arg(track_id) AND album_id IS NULL;

-- Los filtros los usa solo el worker de respaldo: de los IDs que recibió,
-- devuelven los que aún hay que consultar (sin imagen o sin álbum, con
-- intentos disponibles y con el reintento ya vencido).
-- name: FilterArtistsForEnrichment :many
SELECT spotify_id
FROM artists
WHERE spotify_id = ANY(sqlc.arg(spotify_ids)::text[])
  AND image_url IS NULL
  AND enriched_at IS NULL
  AND enrich_attempts < sqlc.arg(max_attempts)::int
  AND (next_enrich_attempt_at IS NULL OR next_enrich_attempt_at <= NOW());

-- name: FilterSongsForLinking :many
SELECT track_id
FROM song_metadata
WHERE track_id = ANY(sqlc.arg(track_ids)::text[])
  AND album_id IS NULL
  AND link_attempts < sqlc.arg(max_attempts)::int
  AND (next_link_attempt_at IS NULL OR next_link_attempt_at <= NOW());

-- --- Worker de embeddings ---

-- name: ListPendingEmbeddingTracks :many
SELECT track_id, isrc, embedding_attempts
FROM song_metadata
WHERE pending_embedding = TRUE
  AND embedding_attempts < sqlc.arg(max_attempts)::int
  AND (next_embedding_attempt_at IS NULL OR next_embedding_attempt_at <= NOW())
ORDER BY next_embedding_attempt_at NULLS FIRST, id
LIMIT sqlc.arg(max_results);

-- name: UpdateSongAudioFeaturesAndEmbedding :execrows
UPDATE song_metadata
SET
    danceability = sqlc.narg(danceability),
    energy = sqlc.narg(energy),
    key = sqlc.narg(key),
    loudness = sqlc.narg(loudness),
    mode = sqlc.narg(mode),
    speechiness = sqlc.narg(speechiness),
    acousticness = sqlc.narg(acousticness),
    instrumentalness = sqlc.narg(instrumentalness),
    liveness = sqlc.narg(liveness),
    valence = sqlc.narg(valence),
    tempo = sqlc.narg(tempo),
    time_signature = sqlc.narg(time_signature),
    embedding = sqlc.arg(embedding)::text::vector,
    pending_embedding = FALSE,
    next_embedding_attempt_at = NULL
WHERE track_id = sqlc.arg(track_id) AND pending_embedding = TRUE;

-- Solo cuenta si embedding_attempts sigue siendo el que vio el worker: un
-- mismo track que llegó dos veces (cola y rescan) no consume dos intentos.
-- name: MarkEmbeddingAttemptFailed :exec
UPDATE song_metadata
SET embedding_attempts = embedding_attempts + 1,
    next_embedding_attempt_at = NOW() + make_interval(secs => sqlc.arg(retry_in_seconds)::float8)
WHERE track_id = sqlc.arg(track_id)
  AND pending_embedding = TRUE
  AND embedding_attempts = sqlc.arg(attempts)::int;

-- Medianas del catálogo para imputar los audio features que FreqBlog
-- devuelve nulos (speechiness, liveness y a veces instrumentalness).
-- name: GetCatalogFeatureMedians :one
SELECT
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY danceability), 0)::float8 AS danceability,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY energy), 0)::float8 AS energy,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY loudness), 0)::float8 AS loudness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY speechiness), 0)::float8 AS speechiness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY acousticness), 0)::float8 AS acousticness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY instrumentalness), 0)::float8 AS instrumentalness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY liveness), 0)::float8 AS liveness,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY valence), 0)::float8 AS valence,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY tempo), 0)::float8 AS tempo,
    coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY mode), 0)::float8 AS mode
FROM song_metadata;

-- --- CAT-01: resolución de artistas del CSV y embeddings diferidos ---

-- ListArtistSongsForResolve devuelve las canciones del artista con
-- track_id, de la más popular a la menos, para pedir a Spotify su artista.
-- name: ListArtistSongsForResolve :many
SELECT track_id
FROM song_metadata
WHERE artist_id = sqlc.arg(artist_id)::uuid AND track_id IS NOT NULL
ORDER BY popularity DESC NULLS LAST, id
LIMIT sqlc.arg(max_results);

-- SetArtistSpotifyID asigna el spotify_id resuelto a un artista que aún no
-- lo tiene. Falla con unique_violation si otro artista ya lo tiene.
-- name: SetArtistSpotifyID :execrows
UPDATE artists
SET spotify_id = sqlc.arg(spotify_id), spotify_resolve_attempts = 0, spotify_resolve_next_at = NULL
WHERE id = sqlc.arg(id) AND spotify_id IS NULL;

-- MarkArtistResolveFailed programa el siguiente intento de resolución.
-- name: MarkArtistResolveFailed :exec
UPDATE artists
SET spotify_resolve_attempts = spotify_resolve_attempts + 1,
    spotify_resolve_next_at = NOW() + make_interval(secs => sqlc.arg(retry_in_seconds)::float8)
WHERE id = sqlc.arg(id);

-- UndeferSongEmbedding pasa una canción diferida (sin vector y sin
-- pendiente) a pendiente y la devuelve para encolarla. Sin filas si no
-- estaba diferida.
-- name: UndeferSongEmbedding :one
UPDATE song_metadata
SET pending_embedding = TRUE
WHERE id = $1 AND embedding IS NULL AND pending_embedding = FALSE
RETURNING track_id, isrc, embedding_attempts;

-- GetArtistCatalogCounts cuenta los lanzamientos (álbumes y sencillos) y
-- las canciones del artista en el catálogo de Junkbox, para el detalle
-- (ART-01). Son los mismos conjuntos que listan /artists/{id}/albums y
-- /tracks, sin su tope de 50. Usan idx_albums_artist_id e
-- idx_song_metadata_artist_id.
-- name: GetArtistCatalogCounts :one
SELECT
    (SELECT count(*) FROM albums al WHERE al.artist_id = sqlc.arg(artist_id)::uuid) AS releases_count,
    (SELECT count(*) FROM song_metadata s WHERE s.artist_id = sqlc.arg(artist_id)::uuid) AS tracks_count;
