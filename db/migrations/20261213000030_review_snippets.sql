-- +goose Up

-- REV-03: fragmento de la reseña ("Elige tus 30 segundos"). El autor elige
-- el inicio y la duración (de 5 a 30 s) dentro de la canción reseñada. Los
-- dos van juntos o ninguno, y solo en reseñas de canciones. Que el
-- fragmento termine antes del final de la canción (song_metadata.duration_ms)
-- lo valida el servicio: depende de otra tabla.
ALTER TABLE reviews
    ADD COLUMN snippet_start_ms INT,
    ADD COLUMN snippet_duration_ms INT,
    ADD CONSTRAINT reviews_snippet_together
        CHECK ((snippet_start_ms IS NULL) = (snippet_duration_ms IS NULL)),
    ADD CONSTRAINT reviews_snippet_song_only
        CHECK (snippet_start_ms IS NULL OR song_id IS NOT NULL),
    ADD CONSTRAINT reviews_snippet_start
        CHECK (snippet_start_ms >= 0),
    ADD CONSTRAINT reviews_snippet_duration
        CHECK (snippet_duration_ms BETWEEN 5000 AND 30000);

-- +goose Down

ALTER TABLE reviews
    DROP CONSTRAINT IF EXISTS reviews_snippet_duration,
    DROP CONSTRAINT IF EXISTS reviews_snippet_start,
    DROP CONSTRAINT IF EXISTS reviews_snippet_song_only,
    DROP CONSTRAINT IF EXISTS reviews_snippet_together,
    DROP COLUMN IF EXISTS snippet_duration_ms,
    DROP COLUMN IF EXISTS snippet_start_ms;
