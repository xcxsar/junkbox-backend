package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// AvatarTx implementa ports.AvatarTx (USER-06).
type AvatarTx struct {
	db *sql.DB
}

// NewAvatarTx crea el adaptador sobre el pool dado.
func NewAvatarTx(db *sql.DB) *AvatarTx {
	return &AvatarTx{db: db}
}

var _ ports.AvatarTx = (*AvatarTx)(nil)

// ReplaceAvatar guarda la foto en lugar de la anterior del usuario y apunta
// users.avatar_url a ella. Primero actualiza users: si el usuario ya no
// existe no hay fila (→ domain.ErrNotFound) y el INSERT no llega a fallar
// por la FK.
func (a *AvatarTx) ReplaceAvatar(ctx context.Context, arg sqlc.ReplaceUserAvatarParams, avatarURL string) (sqlc.User, error) {
	var user sqlc.User
	err := runInTx(ctx, a.db, func(q *sqlc.Queries) error {
		var err error
		user, err = q.SetUploadedAvatarURL(ctx, sqlc.SetUploadedAvatarURLParams{ID: arg.UserID, AvatarUrl: avatarURL})
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: actualizar avatar_url: %w", err)
		}
		if err := q.ReplaceUserAvatar(ctx, arg); err != nil {
			return fmt.Errorf("postgres: guardar foto: %w", err)
		}
		return nil
	})
	return user, err
}
