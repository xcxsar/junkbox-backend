-- +goose Up

-- REV-01: reseñas guardadas. Un guardado por usuario y reseña; privado (solo
-- lo ve quien guarda). El índice por usuario sirve al listado
-- GET /users/me/saved-reviews (del más reciente al más antiguo).
CREATE TABLE review_saves (
    review_id UUID NOT NULL REFERENCES reviews(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (review_id, user_id)
);

CREATE INDEX idx_review_saves_user_created ON review_saves(user_id, created_at DESC, review_id DESC);

-- saves_count es interno: no se expone en la API (guardar es privado), solo
-- pesa en popularity_score. Un guardado vale 1,5 Me gusta y 0,75
-- comentarios; para seguir en enteros, todo va multiplicado por 2 (el orden
-- es el mismo que likes + 1,5·guardados + 2·comentarios). Cambiar una
-- columna generada obliga a recrearla (reescribe reviews, que es pequeña).
ALTER TABLE reviews ADD COLUMN saves_count INT NOT NULL DEFAULT 0;
ALTER TABLE reviews DROP COLUMN popularity_score;
ALTER TABLE reviews
    ADD COLUMN popularity_score INT GENERATED ALWAYS AS (2 * likes_count + 3 * saves_count + 4 * comments_count) STORED;

-- +goose StatementBegin
CREATE FUNCTION apply_review_save_delta()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        UPDATE reviews SET saves_count = saves_count + 1 WHERE id = NEW.review_id;
    ELSE
        UPDATE reviews SET saves_count = saves_count - 1 WHERE id = OLD.review_id;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trigger_review_saves_count
AFTER INSERT OR DELETE ON review_saves
FOR EACH ROW
EXECUTE FUNCTION apply_review_save_delta();

-- updated_at de una reseña es su fecha de edición. El trigger saltaba con
-- cualquier UPDATE, así que cada Me gusta o comentario (y ahora cada
-- guardado, que debe ser privado) la cambiaba. Ahora solo salta si se
-- edita la reseña.
DROP TRIGGER trigger_reviews_updated_at ON reviews;
CREATE TRIGGER trigger_reviews_updated_at
BEFORE UPDATE OF title, content, song_id, album_id, artist_id ON reviews
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TRIGGER IF EXISTS trigger_reviews_updated_at ON reviews;
CREATE TRIGGER trigger_reviews_updated_at
BEFORE UPDATE ON reviews
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
DROP TABLE IF EXISTS review_saves;
DROP FUNCTION IF EXISTS apply_review_save_delta();
ALTER TABLE reviews DROP COLUMN IF EXISTS popularity_score;
ALTER TABLE reviews DROP COLUMN IF EXISTS saves_count;
ALTER TABLE reviews
    ADD COLUMN popularity_score INT GENERATED ALWAYS AS (likes_count + 2 * comments_count) STORED;
