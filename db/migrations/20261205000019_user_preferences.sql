-- +goose Up

-- PREF-01: preferencias del usuario, una fila por usuario. Sin fila valen
-- los defaults (los mismos que los DEFAULT de las columnas y que
-- domain.DefaultUserPreferences), así que no hace falta relleno.
-- recommendation_frequency se guarda pero todavía no la consulta nada.
CREATE TABLE user_preferences (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    recommendation_frequency TEXT NOT NULL DEFAULT 'weekly'
        CONSTRAINT user_preferences_recommendation_frequency_check
        CHECK (recommendation_frequency IN ('weekly', 'every_3_days', 'daily', 'never')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trigger_user_preferences_updated_at
BEFORE UPDATE ON user_preferences
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS user_preferences;
