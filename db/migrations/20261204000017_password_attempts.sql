-- +goose Up

-- USER-02: contraseñas actuales incorrectas al cambiar la contraseña con
-- sesión iniciada. Se cuentan las de la última hora para limitar la fuerza
-- bruta desde una sesión robada; se borran al cambiarla con éxito y la
-- purga horaria del servidor quita las de más de una hora.
CREATE TABLE password_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_password_attempts_user_created ON password_attempts(user_id, created_at);

-- +goose Down
DROP TABLE IF EXISTS password_attempts;
