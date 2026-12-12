-- +goose Up

-- PREF-02: la frecuencia de recomendaciones decide cada cuánto se renuevan
-- "Hecho para tus oídos" (GET /home) y las sugerencias de usuarios
-- (GET /users/suggestions). Ambas se recalculan al pedirlas, cuando la
-- selección guardada venció según la frecuencia y la zona con que se
-- calculó. La próxima renovación no se guarda: se deriva de computed_at.

-- home_selections: la última selección de "Hecho para tus oídos" de cada
-- usuario. track_ids va en orden (hasta 50); al leer se rehidratan las
-- canciones y se quitan las que el usuario ya calificó o reseñó. seed_id es
-- la canción semilla con similar_to_last (NULL con popular).
CREATE TABLE home_selections (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    strategy VARCHAR(20) NOT NULL,
    seed_id INT,
    track_ids INT[] NOT NULL,
    timezone TEXT NOT NULL,
    computed_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT home_selections_strategy CHECK (strategy IN ('similar_to_last', 'popular'))
);

-- user_suggestion_refreshes: cuándo y con qué zona se calcularon por última
-- vez las sugerencias del usuario. Hace falta aparte de user_suggestions
-- porque un cálculo puede no dar ninguna sugerencia.
CREATE TABLE user_suggestion_refreshes (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    timezone TEXT NOT NULL,
    computed_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS user_suggestion_refreshes;
DROP TABLE IF EXISTS home_selections;
