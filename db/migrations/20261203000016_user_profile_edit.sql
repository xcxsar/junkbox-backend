-- +goose Up

-- USER-01: el nombre visible es obligatorio. Las cuentas sin nombre toman su
-- username; después ya no se admite NULL ni texto vacío.
UPDATE users SET display_name = username
WHERE display_name IS NULL OR btrim(display_name) = '';
ALTER TABLE users ALTER COLUMN display_name SET NOT NULL;
ALTER TABLE users ADD CONSTRAINT users_display_name_not_blank CHECK (btrim(display_name) <> '');

-- Último cambio de username, para el límite de USERNAME_CHANGE_COOLDOWN.
-- NULL: nunca lo cambió (el primer cambio siempre se permite).
ALTER TABLE users ADD COLUMN username_changed_at TIMESTAMPTZ;

-- Cambio de correo con confirmación: el token se envía al correo nuevo, que
-- se guarda en el propio token hasta que se confirma. ADD VALUE puede ir en
-- la transacción de goose porque el valor no se usa en ella.
ALTER TYPE email_token_purpose ADD VALUE IF NOT EXISTS 'email_change';
ALTER TABLE user_email_tokens ADD COLUMN new_email VARCHAR(255);
ALTER TABLE user_email_tokens ADD CONSTRAINT user_email_tokens_new_email_check
    CHECK ((purpose::text = 'email_change') = (new_email IS NOT NULL));

-- +goose Down

-- Postgres no permite quitar un valor de un enum: 'email_change' se queda en
-- email_token_purpose, sin tokens que lo usen. El backfill de display_name
-- tampoco se revierte.
DELETE FROM user_email_tokens WHERE purpose::text = 'email_change';
ALTER TABLE user_email_tokens DROP CONSTRAINT IF EXISTS user_email_tokens_new_email_check;
ALTER TABLE user_email_tokens DROP COLUMN IF EXISTS new_email;
ALTER TABLE users DROP COLUMN IF EXISTS username_changed_at;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_display_name_not_blank;
ALTER TABLE users ALTER COLUMN display_name DROP NOT NULL;
