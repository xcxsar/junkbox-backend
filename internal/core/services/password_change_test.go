package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// fakePasswordChange imita a postgres.AccountTx.ChangePassword sobre los
// fakes de auth y guarda los intentos fallidos en memoria.
type fakePasswordChange struct {
	env      *testEnv
	cut      time.Time // corte global que devuelve ChangePassword
	attempts []time.Time
	notices  []domain.Email
}

func (f *fakePasswordChange) ChangePassword(ctx context.Context, userID uuid.UUID, newHash string, notify func(sqlc.User) (domain.Email, error)) (time.Time, error) {
	u := f.env.users.users[userID]
	u.HashedPassword = newHash
	f.env.users.users[userID] = u
	_ = f.env.tokens.RevokeAllRefreshTokensByUser(ctx, userID)
	f.env.rev.allRevokedBefore[userID] = f.cut
	f.attempts = nil
	email, err := notify(u)
	if err != nil {
		return time.Time{}, err
	}
	f.notices = append(f.notices, email)
	return f.cut, nil
}

func (f *fakePasswordChange) CountRecentPasswordAttempts(context.Context, uuid.UUID) (sqlc.CountRecentPasswordAttemptsRow, error) {
	row := sqlc.CountRecentPasswordAttemptsRow{Attempts: int32(len(f.attempts)), Oldest: time.Now()}
	if len(f.attempts) > 0 {
		row.Oldest = f.attempts[0]
	}
	return row, nil
}

func (f *fakePasswordChange) InsertPasswordAttempt(context.Context, uuid.UUID) error {
	f.attempts = append(f.attempts, time.Now())
	return nil
}

// newPasswordEnv prepara ChangePassword con un reloj fijo a 300 ms del
// corte y registra las esperas en lugar de dormir.
func newPasswordEnv() (*testEnv, *fakePasswordChange, *[]time.Duration) {
	env := newEnv()
	cut := time.Date(2026, 12, 4, 10, 0, 0, 200_000_000, time.UTC)
	fake := &fakePasswordChange{env: env, cut: cut}
	env.svc.SetPasswordChange(fake, fake)
	var slept []time.Duration
	env.svc.now = func() time.Time { return cut.Add(300 * time.Millisecond) }
	env.svc.sleep = func(d time.Duration) { slept = append(slept, d) }
	return env, fake, &slept
}

func TestChangePasswordOK(t *testing.T) {
	env, fake, slept := newPasswordEnv()
	old := mustLogin(t, env)

	pair, err := env.svc.ChangePassword(context.Background(), testClaims(), "Password123!", "NuevaClave9$")
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if env.users.users[seedUser.ID].HashedPassword != "hash:NuevaClave9$" {
		t.Error("la contraseña nueva debe guardarse hasheada")
	}
	if !env.tokens.byHash[hashToken(old.RefreshToken)].Revoked {
		t.Error("las sesiones anteriores deben quedar cerradas")
	}
	if pair.AccessToken == "" || pair.RefreshToken == "" || env.tokens.byHash[hashToken(pair.RefreshToken)].Revoked {
		t.Fatalf("debe emitirse un par nuevo vigente: %+v", pair)
	}
	if env.tokens.byHash[hashToken(pair.RefreshToken)].FamilyID == env.tokens.byHash[hashToken(old.RefreshToken)].FamilyID {
		t.Error("el par nuevo debe abrir una familia nueva")
	}
	if len(fake.notices) != 1 || fake.notices[0].To != seedUser.Email || !strings.Contains(fake.notices[0].Subject, "contraseña") {
		t.Errorf("debe avisarse al correo del usuario: %+v", fake.notices)
	}
	// Corte a las 10:00:00.2 y reloj a las 10:00:00.5: se espera hasta las
	// 10:00:01 para que el access token nuevo no nazca revocado.
	if len(*slept) != 1 || (*slept)[0] != 500*time.Millisecond {
		t.Errorf("esperas = %v, se esperaba [500ms]", *slept)
	}
}

func TestChangePasswordSinEsperaSiYaPasoElSegundo(t *testing.T) {
	env, fake, slept := newPasswordEnv()
	env.svc.now = func() time.Time { return fake.cut.Add(time.Second) }
	if _, err := env.svc.ChangePassword(context.Background(), testClaims(), "Password123!", "NuevaClave9$"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if len(*slept) != 0 {
		t.Errorf("no debe esperar: %v", *slept)
	}
}

func TestChangePasswordEsperaAcotada(t *testing.T) {
	env, fake, slept := newPasswordEnv()
	env.svc.now = func() time.Time { return fake.cut.Add(-time.Minute) } // BD adelantada
	if _, err := env.svc.ChangePassword(context.Background(), testClaims(), "Password123!", "NuevaClave9$"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if len(*slept) != 1 || (*slept)[0] != maxCutWait {
		t.Errorf("esperas = %v, se esperaba [%s]", *slept, maxCutWait)
	}
}

func TestChangePasswordActualIncorrecta(t *testing.T) {
	env, fake, _ := newPasswordEnv()
	_, err := env.svc.ChangePassword(context.Background(), testClaims(), "Otra123!", "NuevaClave9$")
	if !errors.Is(err, domain.ErrWrongPassword) {
		t.Fatalf("esperaba ErrWrongPassword, obtuve %v", err)
	}
	if len(fake.attempts) != 1 || len(fake.notices) != 0 {
		t.Errorf("debe registrarse el intento sin cambiar nada: %d intentos, %d avisos", len(fake.attempts), len(fake.notices))
	}
}

func TestChangePasswordLimiteDeIntentos(t *testing.T) {
	env, fake, _ := newPasswordEnv()
	ctx := context.Background()
	for range maxPasswordAttemptsPerHour {
		if _, err := env.svc.ChangePassword(ctx, testClaims(), "Otra123!", "NuevaClave9$"); !errors.Is(err, domain.ErrWrongPassword) {
			t.Fatalf("intento fallido: %v", err)
		}
	}
	// Ya bloqueado: ni siquiera la contraseña correcta pasa, y no cuenta
	// como otro intento.
	_, err := env.svc.ChangePassword(ctx, testClaims(), "Password123!", "NuevaClave9$")
	var rl *domain.RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("esperaba RateLimitError, obtuve %v", err)
	}
	if want := fake.attempts[0].Add(time.Hour); !rl.RetryAt.Equal(want) {
		t.Errorf("RetryAt = %v, se esperaba %v", rl.RetryAt, want)
	}
	if len(fake.attempts) != maxPasswordAttemptsPerHour {
		t.Errorf("un intento bloqueado no debe contarse: %d", len(fake.attempts))
	}
}

func TestChangePasswordAciertoBorraLosIntentos(t *testing.T) {
	env, fake, _ := newPasswordEnv()
	ctx := context.Background()
	_, _ = env.svc.ChangePassword(ctx, testClaims(), "Otra123!", "NuevaClave9$")
	if _, err := env.svc.ChangePassword(ctx, testClaims(), "Password123!", "NuevaClave9$"); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if len(fake.attempts) != 0 {
		t.Errorf("los intentos deben borrarse al cambiarla: %d", len(fake.attempts))
	}
}

func TestChangePasswordNuevaInvalida(t *testing.T) {
	for name, next := range map[string]string{"corta": "Ab1!", "sin especiales": "Password123", "igual a la actual": "Password123!"} {
		t.Run(name, func(t *testing.T) {
			env, fake, _ := newPasswordEnv()
			_, err := env.svc.ChangePassword(context.Background(), testClaims(), "Password123!", next)
			var verr *domain.ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("esperaba ValidationError, obtuve %v", err)
			}
			if len(fake.notices) != 0 || len(fake.attempts) != 0 {
				t.Error("no debe cambiar nada ni contar como intento")
			}
		})
	}
}

func TestChangePasswordUsuarioBorrado(t *testing.T) {
	env, _, _ := newPasswordEnv()
	claims := testClaims()
	claims.UserID = uuid.New()
	if _, err := env.svc.ChangePassword(context.Background(), claims, "Password123!", "NuevaClave9$"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("esperaba ErrInvalidCredentials, obtuve %v", err)
	}
}
