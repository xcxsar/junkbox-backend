package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// SetAccountDeletion habilita DeleteAccount con la transacción dada. Usa el
// registro de intentos de SetPasswordChange.
func (s *AuthService) SetAccountDeletion(tx ports.AccountDeletionTx) {
	s.accountDeletion = tx
}

// DeleteAccount elimina de forma definitiva la cuenta del usuario
// autenticado (USER-05) tras confirmar su contraseña: todo lo suyo se borra,
// sus sesiones mueren (el middleware rechaza los tokens de un usuario que ya
// no existe) y se le avisa por correo. Errores: usuario ya eliminado →
// domain.ErrInvalidCredentials; demasiados intentos → *domain.RateLimitError;
// contraseña incorrecta → domain.ErrWrongPassword (cuenta como intento, con
// el mismo contador que ChangePassword).
func (s *AuthService) DeleteAccount(ctx context.Context, claims *domain.AccessClaims, password string) error {
	if s.accountDeletion == nil || s.passwordAttempts == nil {
		return errors.New("auth: eliminación de cuenta no configurada")
	}
	user, err := s.users.GetUserByID(ctx, claims.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrInvalidCredentials
	}
	if err != nil {
		return fmt.Errorf("auth: buscar usuario: %w", err)
	}
	if err := s.checkCurrentPassword(ctx, user, password); err != nil {
		return err
	}
	err = s.accountDeletion.DeleteAccount(ctx, user.ID, func(u sqlc.User, spotifyLinked bool) (domain.Email, error) {
		return accountDeletedEmail.renderTo(u, u.Email, emailData{SpotifyLinked: spotifyLinked})
	})
	if errors.Is(err, domain.ErrNotFound) {
		// Otra petición la eliminó mientras tanto.
		return domain.ErrInvalidCredentials
	}
	return err
}
