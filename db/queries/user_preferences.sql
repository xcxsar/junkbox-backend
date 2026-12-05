-- name: GetUserPreferences :one
SELECT user_id, recommendation_frequency, updated_at
FROM user_preferences
WHERE user_id = $1;

-- UpsertUserPreferences (PATCH parcial): crea la fila con los defaults de la
-- tabla si no existe y aplica solo las preferencias enviadas (NULL = no
-- cambiar).
-- name: UpsertUserPreferences :one
INSERT INTO user_preferences (user_id, recommendation_frequency)
VALUES (sqlc.arg(user_id), COALESCE(sqlc.narg(recommendation_frequency)::text, 'weekly'))
ON CONFLICT (user_id) DO UPDATE SET
    recommendation_frequency = COALESCE(sqlc.narg(recommendation_frequency)::text, user_preferences.recommendation_frequency)
RETURNING user_id, recommendation_frequency, updated_at;
