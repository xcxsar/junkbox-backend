package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// fakeAccountDeletion imita a postgres.AccountTx.DeleteAccount: borra al
// usuario del fake y guarda el aviso.
type fakeAccountDeletion struct {
	env           *testEnv
	spotifyLinked bool
	err           error
	deleted       []uuid.UUID
	notices       []domain.Email
}

func (f *fakeAccountDeletion) DeleteAccount(_ context.Context, userID uuid.UUID, notify func(sqlc.User, bool) (domain.Email, error)) error {
	if f.err != nil {
		return f.err
	}
	u := f.env.users.users[userID]
	delete(f.env.users.users, userID)
	f.deleted = append(f.deleted, userID)
	email, err := notify(u, f.spotifyLinked)
	if err != nil {
		return err
	}
	f.notices = append(f.notices, email)
	return nil
}

func newDeletionEnv() (*testEnv, *fakeAccountDeletion, *fakePasswordChange) {
	env, attempts, _ := newPasswordEnv()
	del := &fakeAccountDeletion{env: env}
	env.svc.SetAccountDeletion(del)
	return env, del, attempts
}

func TestDeleteAccountOK(t *testing.T) {
	env, del, _ := newDeletionEnv()
	if err := env.svc.DeleteAccount(context.Background(), testClaims(), "Password123!"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if len(del.deleted) != 1 || del.deleted[0] != seedUser.ID {
		t.Fatalf("debía eliminarse la cuenta: %v", del.deleted)
	}
	if len(del.notices) != 1 {
		t.Fatalf("debía encolarse un aviso: %+v", del.notices)
	}
	n := del.notices[0]
	if n.To != seedUser.Email || !strings.Contains(n.Subject, "eliminada") || strings.Contains(n.Text, "spotify.com") {
		t.Errorf("aviso inesperado: %+v", n)
	}
}

func TestDeleteAccountAvisaDeSpotify(t *testing.T) {
	env, del, _ := newDeletionEnv()
	del.spotifyLinked = true
	if err := env.svc.DeleteAccount(context.Background(), testClaims(), "Password123!"); err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if n := del.notices[0]; !strings.Contains(n.Text, "spotify.com/account/apps") || !strings.Contains(n.HTML, "spotify.com/account/apps") {
		t.Errorf("con Spotify vinculado, el aviso debe decir cómo quitar el acceso: %s", n.Text)
	}
}

func TestDeleteAccountContrasenaIncorrecta(t *testing.T) {
	env, del, attempts := newDeletionEnv()
	err := env.svc.DeleteAccount(context.Background(), testClaims(), "Otra123!")
	if !errors.Is(err, domain.ErrWrongPassword) {
		t.Fatalf("err = %v, esperaba ErrWrongPassword", err)
	}
	if len(del.deleted) != 0 || len(attempts.attempts) != 1 {
		t.Errorf("no debe borrar y debe contar el intento: borrados %v, intentos %d", del.deleted, len(attempts.attempts))
	}
}

// El contador es el mismo que el de cambiar la contraseña.
func TestDeleteAccountLimiteCompartido(t *testing.T) {
	env, del, _ := newDeletionEnv()
	ctx := context.Background()
	for range maxPasswordAttemptsPerHour {
		if _, err := env.svc.ChangePassword(ctx, testClaims(), "Otra123!", "NuevaClave9$"); !errors.Is(err, domain.ErrWrongPassword) {
			t.Fatalf("ChangePassword: %v", err)
		}
	}
	var rl *domain.RateLimitError
	if err := env.svc.DeleteAccount(ctx, testClaims(), "Password123!"); !errors.As(err, &rl) {
		t.Fatalf("err = %v, esperaba RateLimitError aun con la contraseña correcta", err)
	}
	if len(del.deleted) != 0 {
		t.Error("no debe borrar con el límite superado")
	}
}

func TestDeleteAccountUsuarioYaEliminado(t *testing.T) {
	env, del, _ := newDeletionEnv()
	claims := testClaims()
	claims.UserID = uuid.New()
	if err := env.svc.DeleteAccount(context.Background(), claims, "Password123!"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("err = %v, esperaba ErrInvalidCredentials", err)
	}
	// Eliminada por otra petición entre la lectura y la transacción.
	del.err = domain.ErrNotFound
	if err := env.svc.DeleteAccount(context.Background(), testClaims(), "Password123!"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("err = %v, esperaba ErrInvalidCredentials", err)
	}
}
