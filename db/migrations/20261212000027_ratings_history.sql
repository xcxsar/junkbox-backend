-- +goose Up

-- PROF-02: historial de calificaciones de un usuario, del último voto al
-- más antiguo (GET /users/{id}/ratings, keyset sobre (updated_at, id)).
CREATE INDEX idx_ratings_user_updated ON ratings(user_id, updated_at DESC, id DESC);

-- updated_at de una calificación es cuándo cambió el puntaje. El trigger
-- saltaba con cualquier UPDATE, así que repetir el mismo voto (el upsert
-- hace DO UPDATE igual) la subía al principio del historial y contaba como
-- actividad nueva en PREF-02. Ahora solo salta si cambia score.
DROP TRIGGER trigger_ratings_updated_at ON ratings;
CREATE TRIGGER trigger_ratings_updated_at
BEFORE UPDATE ON ratings
FOR EACH ROW
WHEN (OLD.score IS DISTINCT FROM NEW.score)
EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TRIGGER IF EXISTS trigger_ratings_updated_at ON ratings;
CREATE TRIGGER trigger_ratings_updated_at
BEFORE UPDATE ON ratings
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
DROP INDEX IF EXISTS idx_ratings_user_updated;
