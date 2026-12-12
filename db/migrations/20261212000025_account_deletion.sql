-- +goose Up

-- USER-05: eliminar la cuenta. Casi todo lo del usuario cae en cascada con
-- su fila de users; los comentarios no, porque un raíz suyo con respuestas
-- de otras personas debe quedar como "comentario eliminado" (igual que al
-- borrar un comentario) para no perder la conversación. Ese raíz se queda
-- sin autor: user_id pasa a admitir NULL (ON DELETE SET NULL) solo en
-- raíces eliminados.
ALTER TABLE review_comments ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE review_comments DROP CONSTRAINT review_comments_user_id_fkey;
ALTER TABLE review_comments ADD CONSTRAINT review_comments_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE review_comments ADD CONSTRAINT review_comments_author CHECK (
    user_id IS NOT NULL OR (deleted_at IS NOT NULL AND parent_id IS NULL)
);

-- prepare_user_comments_deletion corre antes de borrar un usuario (por
-- cualquier vía: la API, una limpieza o a mano) y deja sus comentarios como
-- los dejaría CommentRemover: sus raíces con respuestas de otras personas
-- quedan como eliminados; sus respuestas se borran, y con ellas el raíz ya
-- eliminado que se quede vacío; el resto de sus raíces se borra. Así el SET
-- NULL del FK solo alcanza a raíces eliminados. Bloquea antes sus raíces:
-- una respuesta nueva toma FOR KEY SHARE sobre su raíz y espera, así que no
-- puede colgarse de uno que se va a borrar. Cada sentencia ve lo que
-- hicieron las anteriores.
-- +goose StatementBegin
CREATE FUNCTION prepare_user_comments_deletion()
RETURNS TRIGGER AS $$
DECLARE
    roots UUID[];
BEGIN
    PERFORM 1 FROM review_comments
    WHERE user_id = OLD.id AND parent_id IS NULL
    FOR UPDATE;

    UPDATE review_comments p
    SET content = NULL, deleted_at = NOW()
    WHERE p.user_id = OLD.id AND p.parent_id IS NULL AND p.deleted_at IS NULL
      AND EXISTS (
        SELECT 1 FROM review_comments c
        WHERE c.parent_id = p.id AND c.user_id <> OLD.id
      );

    WITH gone AS (
        DELETE FROM review_comments
        WHERE user_id = OLD.id AND parent_id IS NOT NULL
        RETURNING parent_id
    )
    SELECT array_agg(DISTINCT parent_id) INTO roots FROM gone;

    DELETE FROM review_comments p
    WHERE p.id = ANY(roots) AND p.deleted_at IS NOT NULL
      AND NOT EXISTS (SELECT 1 FROM review_comments c WHERE c.parent_id = p.id);

    DELETE FROM review_comments p
    WHERE p.user_id = OLD.id
      AND (p.deleted_at IS NULL OR NOT EXISTS (SELECT 1 FROM review_comments c WHERE c.parent_id = p.id));

    RETURN OLD;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER trigger_users_prepare_comments
BEFORE DELETE ON users
FOR EACH ROW
EXECUTE FUNCTION prepare_user_comments_deletion();

-- +goose Down

DROP TRIGGER IF EXISTS trigger_users_prepare_comments ON users;
DROP FUNCTION IF EXISTS prepare_user_comments_deletion();
-- Los raíces sin autor no caben en el esquema anterior: se borran con sus
-- respuestas (los triggers ajustan comments_count).
DELETE FROM review_comments WHERE user_id IS NULL;
ALTER TABLE review_comments DROP CONSTRAINT IF EXISTS review_comments_author;
ALTER TABLE review_comments DROP CONSTRAINT IF EXISTS review_comments_user_id_fkey;
ALTER TABLE review_comments ADD CONSTRAINT review_comments_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;
ALTER TABLE review_comments ALTER COLUMN user_id SET NOT NULL;
