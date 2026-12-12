package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

const testIP = "198.51.100.7"

// fakeLoginAttempts imita la tabla login_attempts y sus queries.
type fakeLoginAttempts struct {
	rows []loginAttemptRow
}

type loginAttemptRow struct {
	id         uuid.UUID
	accountKey string
	ip         string
	createdAt  time.Time
	cleared    bool
}

func (f *fakeLoginAttempts) InsertLoginAttempt(_ context.Context, arg sqlc.InsertLoginAttemptParams) (uuid.UUID, error) {
	id := uuid.New()
	f.rows = append(f.rows, loginAttemptRow{id: id, accountKey: arg.AccountKey, ip: arg.Ip, createdAt: time.Now()})
	return id, nil
}

func (f *fakeLoginAttempts) CountRecentLoginAttempts(_ context.Context, arg sqlc.CountRecentLoginAttemptsParams) (sqlc.CountRecentLoginAttemptsRow, error) {
	now := time.Now()
	row := sqlc.CountRecentLoginAttemptsRow{PairOldest: now, AccountOldest: now, IpOldest: now}
	add := func(n *int32, oldest *time.Time, at time.Time) {
		if *n == 0 || at.Before(*oldest) {
			*oldest = at
		}
		*n++
	}
	for _, r := range f.rows {
		if r.id == arg.ExcludeID || !r.createdAt.After(now.Add(-loginAttemptWindow)) {
			continue
		}
		if r.accountKey == arg.AccountKey && !r.cleared {
			add(&row.AccountAttempts, &row.AccountOldest, r.createdAt)
			if r.ip == arg.Ip {
				add(&row.PairAttempts, &row.PairOldest, r.createdAt)
			}
		}
		if r.ip == arg.Ip {
			add(&row.IpAttempts, &row.IpOldest, r.createdAt)
		}
	}
	return row, nil
}

func (f *fakeLoginAttempts) DeleteLoginAttempt(_ context.Context, id uuid.UUID) error {
	for i, r := range f.rows {
		if r.id == id {
			f.rows = append(f.rows[:i], f.rows[i+1:]...)
			break
		}
	}
	return nil
}

func (f *fakeLoginAttempts) ClearLoginAttempts(_ context.Context, accountKey string) error {
	for i := range f.rows {
		if f.rows[i].accountKey == accountKey {
			f.rows[i].cleared = true
		}
	}
	return nil
}

// seed agrega n fallos con la antigüedad dada.
func (f *fakeLoginAttempts) seed(n int, accountKey, ip string, age time.Duration) {
	for range n {
		f.rows = append(f.rows, loginAttemptRow{id: uuid.New(), accountKey: accountKey, ip: ip, createdAt: time.Now().Add(-age)})
	}
}

func (f *fakeLoginAttempts) countIP(ip string) int {
	n := 0
	for _, r := range f.rows {
		if r.ip == ip {
			n++
		}
	}
	return n
}

func newLoginLimitEnv() (*testEnv, *fakeLoginAttempts) {
	env := newEnv()
	store := &fakeLoginAttempts{}
	env.svc.SetLoginAttempts(store)
	return env, store
}

func login(env *testEnv, identifier, password, ip string) error {
	_, _, err := env.svc.Login(context.Background(), identifier, password, ip)
	return err
}

// wantRateLimit comprueba el 429 con el mensaje de AUTH-07.
func wantRateLimit(t *testing.T, err error, wantMsg string) *domain.RateLimitError {
	t.Helper()
	var rl *domain.RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("esperaba *RateLimitError, obtuve %v", err)
	}
	if rl.Msg != wantMsg {
		t.Errorf("mensaje = %q, esperaba %q", rl.Msg, wantMsg)
	}
	return rl
}

// AUTH-07: 5 fallos por cuenta+IP bloquean a esa pareja. Durante el
// bloqueo ni la contraseña correcta pasa y los intentos no suman.
func TestLoginBloqueaTrasCincoFallos(t *testing.T) {
	env, store := newLoginLimitEnv()
	for i := range maxLoginFailuresPerAccountIP {
		if err := login(env, "cesar_beltran", "wrong", testIP); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("fallo %d: %v", i+1, err)
		}
	}
	first := store.rows[0].createdAt

	rl := wantRateLimit(t, login(env, "cesar_beltran", "Password123!", testIP), "demasiados intentos; inténtalo de nuevo en 15 minutos")
	if !rl.RetryAt.Equal(first.Add(loginAttemptWindow)) {
		t.Errorf("RetryAt = %v, esperaba el fallo más antiguo + 15 min (%v)", rl.RetryAt, first.Add(loginAttemptWindow))
	}
	_ = login(env, "cesar_beltran", "wrong", testIP)
	if len(store.rows) != maxLoginFailuresPerAccountIP {
		t.Errorf("los intentos bloqueados no deben contar: %d filas", len(store.rows))
	}

	// Desde otra IP la misma cuenta sigue disponible (límite por cuenta+IP).
	if err := login(env, "cesar_beltran", "Password123!", "203.0.113.9"); err != nil {
		t.Errorf("otra IP: %v", err)
	}
}

// Ventana deslizante: los fallos de hace más de 15 minutos no cuentan.
func TestLoginVentanaDeslizante(t *testing.T) {
	env, store := newLoginLimitEnv()
	key := domain.LoginAccountKey(seedUser.ID)
	store.seed(maxLoginFailuresPerAccountIP, key, testIP, loginAttemptWindow+time.Second)
	if err := login(env, "cesar_beltran", "Password123!", testIP); err != nil {
		t.Fatalf("fallos vencidos no deben bloquear: %v", err)
	}

	// Con 5 fallos vigentes, se espera a que venza el más antiguo.
	env, store = newLoginLimitEnv()
	store.seed(1, key, testIP, 10*time.Minute)
	store.seed(maxLoginFailuresPerAccountIP-1, key, testIP, time.Minute)
	wantRateLimit(t, login(env, "cesar_beltran", "Password123!", testIP), "demasiados intentos; inténtalo de nuevo en 5 minutos")
}

// El email y el username de la misma cuenta comparten contador.
func TestLoginEmailYUsernameCompartenContador(t *testing.T) {
	env, _ := newLoginLimitEnv()
	for i := range maxLoginFailuresPerAccountIP {
		id := "cesar_beltran"
		if i%2 == 1 {
			id = " CESAR@junkbox.local "
		}
		_ = login(env, id, "wrong", testIP)
	}
	wantRateLimit(t, login(env, "cesar@junkbox.local", "Password123!", testIP), "demasiados intentos; inténtalo de nuevo en 15 minutos")
}

// Un identificador inexistente cuenta igual y recibe la misma respuesta.
func TestLoginInexistenteCuentaIgual(t *testing.T) {
	env, _ := newLoginLimitEnv()
	for range maxLoginFailuresPerAccountIP {
		if err := login(env, "nadie", "x", testIP); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("esperaba ErrInvalidCredentials, obtuve %v", err)
		}
	}
	wantRateLimit(t, login(env, "NADIE", "x", testIP), "demasiados intentos; inténtalo de nuevo en 15 minutos")

	// Un identificador con forma de UUID no cuenta contra esa cuenta.
	env, _ = newLoginLimitEnv()
	for range maxLoginFailuresPerAccountIP {
		_ = login(env, seedUser.ID.String(), "x", testIP)
	}
	if err := login(env, "cesar_beltran", "Password123!", testIP); err != nil {
		t.Errorf("la cuenta no debe heredar los fallos de su UUID como identificador: %v", err)
	}
}

// Tope global por cuenta: 50 fallos desde IPs distintas la bloquean
// también desde una IP nueva.
func TestLoginTopePorCuenta(t *testing.T) {
	env, store := newLoginLimitEnv()
	key := domain.LoginAccountKey(seedUser.ID)
	for i := range maxLoginFailuresPerAccount {
		store.seed(1, key, fmt.Sprintf("192.0.2.%d", i), time.Minute)
	}
	wantRateLimit(t, login(env, "cesar_beltran", "Password123!", "203.0.113.9"), "demasiados intentos; inténtalo de nuevo en 14 minutos")
}

// Límite por IP: 20 fallos contra cuentas distintas bloquean la IP, también
// para una cuenta sin fallos.
func TestLoginLimitePorIP(t *testing.T) {
	env, _ := newLoginLimitEnv()
	for i := range maxLoginFailuresPerIP {
		if err := login(env, fmt.Sprintf("usuario%d", i), "x", testIP); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("fallo %d: %v", i+1, err)
		}
	}
	wantRateLimit(t, login(env, "cesar_beltran", "Password123!", testIP), "demasiados intentos; inténtalo de nuevo en 15 minutos")
	if err := login(env, "cesar_beltran", "Password123!", "203.0.113.9"); err != nil {
		t.Errorf("otra IP: %v", err)
	}
}

// Un inicio de sesión correcto reinicia la cuenta, pero sus fallos siguen
// contando para la IP, y el propio intento correcto no cuenta.
func TestLoginCorrectoReiniciaLaCuenta(t *testing.T) {
	env, store := newLoginLimitEnv()
	for range maxLoginFailuresPerAccountIP - 1 {
		_ = login(env, "cesar_beltran", "wrong", testIP)
	}
	if err := login(env, "cesar_beltran", "Password123!", testIP); err != nil {
		t.Fatalf("login correcto: %v", err)
	}
	if got := store.countIP(testIP); got != maxLoginFailuresPerAccountIP-1 {
		t.Errorf("filas de la IP = %d: el login correcto no debe contar y los fallos marcados deben seguir", got)
	}
	for i := range maxLoginFailuresPerAccountIP {
		if err := login(env, "cesar_beltran", "wrong", testIP); !errors.Is(err, domain.ErrInvalidCredentials) {
			t.Fatalf("tras reiniciar, fallo %d: %v", i+1, err)
		}
	}
	wantRateLimit(t, login(env, "cesar_beltran", "wrong", testIP), "demasiados intentos; inténtalo de nuevo en 15 minutos")
}

func TestLoginIPKey(t *testing.T) {
	for in, want := range map[string]string{
		"198.51.100.7":               "198.51.100.7",
		"::ffff:198.51.100.7":        "198.51.100.7",
		"2001:db8:1:2:aaaa::1":       "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff:ffff::99": "2001:db8:1:2::/64",
		"fe80::1%eth0":               "fe80::/64",
		"no-es-ip":                   "no-es-ip",
	} {
		if got := loginIPKey(in); got != want {
			t.Errorf("loginIPKey(%q) = %q, esperaba %q", in, got, want)
		}
	}
}

func TestCeilMinutes(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                  "1 minuto",
		30 * time.Second:   "1 minuto",
		time.Minute:        "1 minuto",
		61 * time.Second:   "2 minutos",
		14*time.Minute + 1: "15 minutos",
		-5 * time.Second:   "1 minuto",
	} {
		if got := ceilMinutes(d); got != want {
			t.Errorf("ceilMinutes(%v) = %q, esperaba %q", d, got, want)
		}
	}
}
