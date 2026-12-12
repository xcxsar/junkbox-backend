-- +goose Up

-- AUTH-07: intentos de inicio de sesión, para limitar la fuerza bruta.
-- account_key es "user:<uuid>" si la cuenta existe, o "id:<identificador
-- normalizado>" si no (un identificador inexistente cuenta igual). ip es la
-- IPv4 exacta o el prefijo /64 de una IPv6.
--
-- Cada intento se inserta antes de comparar la contraseña, para que las
-- peticiones en paralelo se vean entre sí. El servicio borra la fila si la
-- contraseña es correcta o si el intento se rechaza por el límite; las que
-- quedan son fallos.
--
-- Un inicio de sesión correcto, la recuperación y el cambio de contraseña
-- marcan cleared_at en los fallos de la cuenta: dejan de contar para la
-- cuenta y para la pareja cuenta+IP, pero siguen contando para la IP (si se
-- borraran, entrar a una cuenta propia reiniciaría el límite de la IP). La
-- purga horaria del servidor quita los de más de 15 minutos.
CREATE TABLE login_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_key TEXT NOT NULL,
    ip TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    cleared_at TIMESTAMPTZ
);
CREATE INDEX idx_login_attempts_account_created ON login_attempts(account_key, created_at);
CREATE INDEX idx_login_attempts_ip_created ON login_attempts(ip, created_at);

-- +goose Down
DROP TABLE IF EXISTS login_attempts;
