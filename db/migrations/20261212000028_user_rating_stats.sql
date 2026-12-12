-- +goose Up

-- PROF-03: estadísticas de calificaciones del perfil (GET /users/{id}).
-- Una fila por usuario y tipo de objetivo, mantenida por trigger igual que
-- los contadores del catálogo. score_halves es la suma de score*2 (entera,
-- sin errores de redondeo); el promedio lo calcula el servicio.
CREATE TABLE user_rating_stats (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_type TEXT NOT NULL CHECK (target_type IN ('song', 'album', 'artist')),
    ratings_count INT NOT NULL DEFAULT 0 CHECK (ratings_count >= 0),
    score_halves BIGINT NOT NULL DEFAULT 0 CHECK (score_halves >= 0),
    five_star_count INT NOT NULL DEFAULT 0 CHECK (five_star_count >= 0),
    PRIMARY KEY (user_id, target_type)
);

-- +goose StatementBegin
-- adjust_user_rating_stats suma (sign = 1) o resta (sign = -1) un voto.
-- Restar solo hace UPDATE: en la cascada de USER-05 la fila del usuario
-- puede estar borrándose, y un INSERT fallaría por la FK.
CREATE FUNCTION adjust_user_rating_stats(p_user UUID, p_type TEXT, p_score NUMERIC, p_sign INT)
RETURNS VOID AS $$
BEGIN
    IF p_sign > 0 THEN
        INSERT INTO user_rating_stats (user_id, target_type, ratings_count, score_halves, five_star_count)
        VALUES (p_user, p_type, 1, (p_score * 2)::bigint, (p_score = 5)::int)
        ON CONFLICT (user_id, target_type) DO UPDATE
        SET ratings_count = user_rating_stats.ratings_count + 1,
            score_halves = user_rating_stats.score_halves + EXCLUDED.score_halves,
            five_star_count = user_rating_stats.five_star_count + EXCLUDED.five_star_count;
    ELSE
        UPDATE user_rating_stats
        SET ratings_count = ratings_count - 1,
            score_halves = score_halves - (p_score * 2)::bigint,
            five_star_count = five_star_count - (p_score = 5)::int
        WHERE user_id = p_user AND target_type = p_type;
    END IF;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION apply_user_rating_delta()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        PERFORM adjust_user_rating_stats(OLD.user_id,
            CASE WHEN OLD.song_id IS NOT NULL THEN 'song' WHEN OLD.album_id IS NOT NULL THEN 'album' ELSE 'artist' END,
            OLD.score, -1);
    END IF;
    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        PERFORM adjust_user_rating_stats(NEW.user_id,
            CASE WHEN NEW.song_id IS NOT NULL THEN 'song' WHEN NEW.album_id IS NOT NULL THEN 'album' ELSE 'artist' END,
            NEW.score, 1);
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trigger_ratings_user_stats
AFTER INSERT OR DELETE OR UPDATE OF score, user_id, song_id, album_id, artist_id ON ratings
FOR EACH ROW
EXECUTE FUNCTION apply_user_rating_delta();

-- Relleno con los votos existentes.
INSERT INTO user_rating_stats (user_id, target_type, ratings_count, score_halves, five_star_count)
SELECT user_id,
       CASE WHEN song_id IS NOT NULL THEN 'song' WHEN album_id IS NOT NULL THEN 'album' ELSE 'artist' END,
       count(*),
       sum((score * 2)::bigint),
       count(*) FILTER (WHERE score = 5)
FROM ratings
GROUP BY 1, 2;

-- +goose Down
DROP TRIGGER IF EXISTS trigger_ratings_user_stats ON ratings;
DROP FUNCTION IF EXISTS apply_user_rating_delta();
DROP FUNCTION IF EXISTS adjust_user_rating_stats(UUID, TEXT, NUMERIC, INT);
DROP TABLE IF EXISTS user_rating_stats;
