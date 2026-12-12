package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// AccountTx implementa ports.AccountTx: cada operación de cuenta corre en
// una transacción y encola sus correos en email_outbox dentro de ella.
type AccountTx struct {
	db *sql.DB
}

// NewAccountTx crea el adaptador sobre el pool dado.
func NewAccountTx(db *sql.DB) *AccountTx {
	return &AccountTx{db: db}
}

var (
	_ ports.AccountTx        = (*AccountTx)(nil)
	_ ports.PasswordChangeTx = (*AccountTx)(nil)
)

// IssueEmailToken invalida los tokens pendientes del mismo propósito, guarda
// el nuevo y encola su correo.
func (a *AccountTx) IssueEmailToken(ctx context.Context, tok ports.IssuedEmailToken) error {
	purpose := sqlc.EmailTokenPurpose(tok.Purpose)
	return runInTx(ctx, a.db, func(q *sqlc.Queries) error {
		if err := q.InvalidateEmailTokens(ctx, sqlc.InvalidateEmailTokensParams{UserID: tok.UserID, Purpose: purpose}); err != nil {
			return fmt.Errorf("postgres: invalidar tokens de correo: %w", err)
		}
		if err := q.InsertEmailToken(ctx, sqlc.InsertEmailTokenParams{
			UserID:    tok.UserID,
			Purpose:   purpose,
			TokenHash: tok.TokenHash,
			ExpiresAt: tok.ExpiresAt,
			NewEmail:  sql.NullString{String: tok.NewEmail, Valid: tok.NewEmail != ""},
		}); err != nil {
			return fmt.Errorf("postgres: guardar token de correo: %w", err)
		}
		return enqueue(ctx, q, tok.Email)
	})
}

// ResetPassword consume el token, cambia la contraseña, marca el email como
// verificado (recibir el correo lo demuestra), cierra todas las sesiones,
// reinicia los fallos de login de la cuenta (AUTH-07: es la salida para quien
// quedó bloqueado) y encola el aviso.
func (a *AccountTx) ResetPassword(ctx context.Context, tokenHash, newHash string, notify func(sqlc.User) (domain.Email, error)) error {
	return runInTx(ctx, a.db, func(q *sqlc.Queries) error {
		userID, err := consume(ctx, q, tokenHash, domain.PurposePasswordReset)
		if err != nil {
			return err
		}
		if err := q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{ID: userID, HashedPassword: newHash}); err != nil {
			return fmt.Errorf("postgres: actualizar contraseña: %w", err)
		}
		if err := q.MarkEmailVerified(ctx, userID); err != nil {
			return fmt.Errorf("postgres: marcar email verificado: %w", err)
		}
		if err := q.RevokeAllRefreshTokensByUser(ctx, userID); err != nil {
			return fmt.Errorf("postgres: revocar refresh tokens: %w", err)
		}
		if err := q.RevokeAllUserAccessTokens(ctx, userID); err != nil {
			return fmt.Errorf("postgres: corte global de access tokens: %w", err)
		}
		if err := q.ClearLoginAttempts(ctx, domain.LoginAccountKey(userID)); err != nil {
			return fmt.Errorf("postgres: reiniciar intentos de login: %w", err)
		}
		user, err := q.GetUserByID(ctx, userID)
		if err != nil {
			return fmt.Errorf("postgres: leer usuario: %w", err)
		}
		email, err := notify(user)
		if err != nil {
			return err
		}
		return enqueue(ctx, q, email)
	})
}

// ChangePassword implementa ports.PasswordChangeTx (USER-02): cambia la
// contraseña con sesión iniciada, cierra todas las sesiones, invalida los
// enlaces de recuperación pendientes, borra los intentos fallidos (también
// reinicia los de login, AUTH-07) y encola el aviso. Devuelve el
// revoked_before del corte global (el NOW() de la transacción).
func (a *AccountTx) ChangePassword(ctx context.Context, userID uuid.UUID, newHash string, notify func(sqlc.User) (domain.Email, error)) (time.Time, error) {
	var cut time.Time
	err := runInTx(ctx, a.db, func(q *sqlc.Queries) error {
		if err := q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{ID: userID, HashedPassword: newHash}); err != nil {
			return fmt.Errorf("postgres: actualizar contraseña: %w", err)
		}
		if err := q.RevokeAllRefreshTokensByUser(ctx, userID); err != nil {
			return fmt.Errorf("postgres: revocar refresh tokens: %w", err)
		}
		if err := q.RevokeAllUserAccessTokens(ctx, userID); err != nil {
			return fmt.Errorf("postgres: corte global de access tokens: %w", err)
		}
		var err error
		if cut, err = q.GetUserAccessRevocation(ctx, userID); err != nil {
			return fmt.Errorf("postgres: leer corte global: %w", err)
		}
		if err := q.InvalidateEmailTokens(ctx, sqlc.InvalidateEmailTokensParams{UserID: userID, Purpose: sqlc.EmailTokenPurposePasswordReset}); err != nil {
			return fmt.Errorf("postgres: invalidar enlaces de recuperación: %w", err)
		}
		if err := q.DeletePasswordAttempts(ctx, userID); err != nil {
			return fmt.Errorf("postgres: borrar intentos fallidos: %w", err)
		}
		if err := q.ClearLoginAttempts(ctx, domain.LoginAccountKey(userID)); err != nil {
			return fmt.Errorf("postgres: reiniciar intentos de login: %w", err)
		}
		user, err := q.GetUserByID(ctx, userID)
		if err != nil {
			return fmt.Errorf("postgres: leer usuario: %w", err)
		}
		email, err := notify(user)
		if err != nil {
			return err
		}
		return enqueue(ctx, q, email)
	})
	return cut, err
}

// VerifyEmail consume el token de verificación y marca el email.
func (a *AccountTx) VerifyEmail(ctx context.Context, tokenHash string) error {
	return runInTx(ctx, a.db, func(q *sqlc.Queries) error {
		userID, err := consume(ctx, q, tokenHash, domain.PurposeEmailVerification)
		if err != nil {
			return err
		}
		if err := q.MarkEmailVerified(ctx, userID); err != nil {
			return fmt.Errorf("postgres: marcar email verificado: %w", err)
		}
		return nil
	})
}

// ConfirmEmailChange consume el token de cambio de correo, aplica el correo
// nuevo, lo marca como verificado (recibir el enlace lo demuestra), invalida
// los enlaces de recuperación y verificación pendientes (iban al correo
// anterior), cierra todas las sesiones y encola el aviso al correo anterior.
func (a *AccountTx) ConfirmEmailChange(ctx context.Context, tokenHash string, notify func(before sqlc.User, newEmail string) (domain.Email, error)) error {
	return runInTx(ctx, a.db, func(q *sqlc.Queries) error {
		row, err := q.ConsumeEmailChangeToken(ctx, tokenHash)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrInvalidEmailToken
		}
		if err != nil {
			return fmt.Errorf("postgres: consumir token de cambio de correo: %w", err)
		}
		before, err := q.GetUserByID(ctx, row.UserID)
		if err != nil {
			return fmt.Errorf("postgres: leer usuario: %w", err)
		}
		// Otra cuenta pudo registrar el correo después de pedir el cambio.
		if err := q.UpdateUserEmail(ctx, sqlc.UpdateUserEmailParams{ID: row.UserID, Email: row.NewEmail.String}); err != nil {
			if isUniqueViolation(err) {
				return domain.ErrEmailTaken
			}
			return fmt.Errorf("postgres: actualizar email: %w", err)
		}
		if err := q.MarkEmailVerified(ctx, row.UserID); err != nil {
			return fmt.Errorf("postgres: marcar email verificado: %w", err)
		}
		for _, purpose := range []sqlc.EmailTokenPurpose{sqlc.EmailTokenPurposePasswordReset, sqlc.EmailTokenPurposeEmailVerification} {
			if err := q.InvalidateEmailTokens(ctx, sqlc.InvalidateEmailTokensParams{UserID: row.UserID, Purpose: purpose}); err != nil {
				return fmt.Errorf("postgres: invalidar tokens de correo: %w", err)
			}
		}
		if err := q.RevokeAllRefreshTokensByUser(ctx, row.UserID); err != nil {
			return fmt.Errorf("postgres: revocar refresh tokens: %w", err)
		}
		if err := q.RevokeAllUserAccessTokens(ctx, row.UserID); err != nil {
			return fmt.Errorf("postgres: corte global de access tokens: %w", err)
		}
		email, err := notify(before, row.NewEmail.String)
		if err != nil {
			return err
		}
		return enqueue(ctx, q, email)
	})
}

// consume marca el token como usado y devuelve su usuario, o
// domain.ErrInvalidEmailToken si no existe, ya se usó o expiró.
func consume(ctx context.Context, q *sqlc.Queries, tokenHash string, purpose domain.EmailTokenPurpose) (uuid.UUID, error) {
	id, err := q.ConsumeEmailToken(ctx, sqlc.ConsumeEmailTokenParams{
		TokenHash: tokenHash,
		Purpose:   sqlc.EmailTokenPurpose(purpose),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return id, domain.ErrInvalidEmailToken
	}
	if err != nil {
		return id, fmt.Errorf("postgres: consumir token de correo: %w", err)
	}
	return id, nil
}

func enqueue(ctx context.Context, q *sqlc.Queries, email domain.Email) error {
	if err := q.EnqueueEmail(ctx, sqlc.EnqueueEmailParams{
		ToAddress: email.To,
		Subject:   email.Subject,
		TextBody:  email.Text,
		HtmlBody:  email.HTML,
	}); err != nil {
		return fmt.Errorf("postgres: encolar correo: %w", err)
	}
	return nil
}

var _ ports.AccountDeletionTx = (*AccountTx)(nil)

// DeleteAccount implementa ports.AccountDeletionTx (USER-05). Los
// comentarios los prepara el trigger prepare_user_comments_deletion al
// borrar al usuario; el resto cae en cascada.
func (a *AccountTx) DeleteAccount(ctx context.Context, userID uuid.UUID, notify func(sqlc.User, bool) (domain.Email, error)) error {
	return runInTx(ctx, a.db, func(q *sqlc.Queries) error {
		row, err := q.LockUserForDeletion(ctx, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("postgres: bloquear usuario: %w", err)
		}
		user := sqlc.User(row)
		spotifyLinked, err := q.HasSpotifyLink(ctx, userID)
		if err != nil {
			return fmt.Errorf("postgres: consultar vínculo con Spotify: %w", err)
		}

		if err := q.DeletePendingEmailsForUser(ctx, userID); err != nil {
			return fmt.Errorf("postgres: borrar correos pendientes: %w", err)
		}
		if _, err := q.DeleteUser(ctx, userID); err != nil {
			return fmt.Errorf("postgres: borrar usuario: %w", err)
		}
		email, err := notify(user, spotifyLinked)
		if err != nil {
			return err
		}
		return enqueue(ctx, q, email)
	})
}
