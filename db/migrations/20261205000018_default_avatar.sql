-- +goose Up

-- USER-03: toda cuenta tiene avatar. Las que no tenían toman el robot de
-- DiceBear con su username como semilla (la misma URL que defaultAvatarURL
-- en internal/core/services/auth_service.go); después ya no se admite NULL.
UPDATE users SET avatar_url = 'https://api.dicebear.com/7.x/bottts/svg?seed=' || username
WHERE avatar_url IS NULL OR btrim(avatar_url) = '';
ALTER TABLE users ALTER COLUMN avatar_url SET NOT NULL;

-- +goose Down

-- El relleno no se revierte: no se distingue de un robot elegido a mano.
ALTER TABLE users ALTER COLUMN avatar_url DROP NOT NULL;
