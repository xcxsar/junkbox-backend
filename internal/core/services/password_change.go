package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// maxPasswordAttemptsPerHour es cuántas contraseñas actuales incorrectas se
// admiten por usuario y hora al cambiar la contraseña (USER-02).
const maxPasswordAttemptsPerHour = 5

// maxCutWait acota la espera hasta el segundo siguiente al corte global:
// con relojes sincronizados es menos de 1 s; más indica un desfase entre la
// BD y el servidor.
const maxCutWait = 2 * time.Second

// SetPasswordChange habilita ChangePassword con la transacción y el
// registro de intentos dados.
func (s *AuthService) SetPasswordChange(tx ports.PasswordChangeTx, attempts ports.PasswordAttemptStore) {
	s.passwordChange, s.passwordAttempts = tx, attempts
}

// ChangePassword cambia la contraseña del usuario autenticado (USER-02),
// cierra todas sus sesiones y le entrega un par de tokens nuevo para que
// siga dentro en este dispositivo. Errores: más de
// maxPasswordAttemptsPerHour contraseñas actuales incorrectas en una hora →
// *domain.RateLimitError (antes de comparar, para no gastar bcrypt);
// contraseña actual incorrecta → domain.ErrWrongPassword (y cuenta como
// intento); nueva inválida o igual a la actual → *domain.ValidationError.
func (s *AuthService) ChangePassword(ctx context.Context, claims *domain.AccessClaims, current, next string) (*domain.TokenPair, error) {
	if s.passwordChange == nil || s.passwordAttempts == nil {
		return nil, errors.New("auth: cambio de contraseña no configurado")
	}
	user, err := s.users.GetUserByID(ctx, claims.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		// Usuario borrado con un access token aún vigente (como en Me).
		return nil, domain.ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("auth: buscar usuario: %w", err)
	}

	if err := s.checkCurrentPassword(ctx, user, current); err != nil {
		return nil, err
	}
	if err := validatePassword(next); err != nil {
		return nil, err
	}
	if s.hasher.Compare(user.HashedPassword, []byte(next)) == nil {
		return nil, domain.NewValidationError("la contraseña nueva debe ser distinta de la actual")
	}
	hash, err := s.hasher.Hash([]byte(next))
	if err != nil {
		return nil, fmt.Errorf("auth: hashear contraseña: %w", err)
	}

	cut, err := s.passwordChange.ChangePassword(ctx, user.ID, hash, func(u sqlc.User) (domain.Email, error) {
		return passwordChangedEmail.render(u, "", 0)
	})
	if err != nil {
		return nil, err
	}
	s.waitPastCut(cut)
	pair, err := s.issuePair(ctx, user, uuid.New() /* family nueva */)
	if err != nil {
		return nil, err
	}
	return &pair.TokenPair, nil
}

// checkCurrentPassword confirma la contraseña actual con sesión iniciada
// (USER-02 y USER-05 comparten el contador). Con maxPasswordAttemptsPerHour
// fallos en la última hora → *domain.RateLimitError, antes de comparar para
// no gastar bcrypt; si no coincide → domain.ErrWrongPassword, y cuenta como
// intento.
func (s *AuthService) checkCurrentPassword(ctx context.Context, user sqlc.User, current string) error {
	recent, err := s.passwordAttempts.CountRecentPasswordAttempts(ctx, user.ID)
	if err != nil {
		return fmt.Errorf("auth: contar intentos: %w", err)
	}
	if recent.Attempts >= maxPasswordAttemptsPerHour {
		// Vuelve a haber un intento cuando el más antiguo sale de la hora.
		retryAt := recent.Oldest.Add(time.Hour)
		return &domain.RateLimitError{
			Msg:     fmt.Sprintf("demasiados intentos con una contraseña incorrecta; inténtalo de nuevo en %s", humanDuration(max(retryAt.Sub(s.now()), time.Minute))),
			RetryAt: retryAt,
		}
	}
	if err := s.hasher.Compare(user.HashedPassword, []byte(current)); err != nil {
		if err := s.passwordAttempts.InsertPasswordAttempt(ctx, user.ID); err != nil {
			return fmt.Errorf("auth: registrar intento: %w", err)
		}
		return domain.ErrWrongPassword
	}
	return nil
}

// waitPastCut espera hasta el segundo siguiente al corte global. El
// RevocationChecker revoca todo access token cuyo iat (en segundos) no sea
// posterior al corte, así que uno emitido en el mismo segundo nacería
// revocado.
func (s *AuthService) waitPastCut(cut time.Time) {
	wait := cut.Truncate(time.Second).Add(time.Second).Sub(s.now())
	if wait <= 0 {
		return
	}
	if wait > maxCutWait {
		log.Printf("auth: el corte global está %s en el futuro (¿desfase de reloj con la BD?); se espera %s", wait, maxCutWait)
		wait = maxCutWait
	}
	s.sleep(wait)
}
