package services

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// Límites del inicio de sesión (AUTH-07): fallos admitidos en una ventana
// deslizante de loginAttemptWindow. Cada fallo deja de contar al salir de
// la ventana. loginAttemptWindow debe coincidir con el INTERVAL de
// db/queries/login_attempts.sql.
const (
	loginAttemptWindow = 15 * time.Minute
	// Por pareja cuenta+IP: el límite principal contra quien adivina.
	maxLoginFailuresPerAccountIP = 5
	// Por cuenta, desde todas las IPs: corta los ataques distribuidos. Es
	// alto para que bloquear a otra persona a propósito requiera muchas IPs.
	maxLoginFailuresPerAccount = 50
	// Por IP, contra todas las cuentas.
	maxLoginFailuresPerIP = 20
)

// SetLoginAttempts activa el límite de intentos de Login (AUTH-07). Sin
// él, Login no limita (tests que no lo usan).
func (s *AuthService) SetLoginAttempts(store ports.LoginAttemptStore) {
	s.loginAttempts = store
}

// reserveLoginAttempt registra el intento antes de comparar la contraseña,
// para que las peticiones en paralelo se cuenten entre sí, y comprueba los
// tres límites sin contar el propio intento. Si alguno está agotado, retira
// el intento (los rechazados no cuentan) y devuelve *domain.RateLimitError.
// Si no, devuelve el id del intento: queda como fallo salvo que la
// contraseña sea correcta (clearLoginFailures).
func (s *AuthService) reserveLoginAttempt(ctx context.Context, accountKey, ip string) (uuid.UUID, error) {
	id, err := s.loginAttempts.InsertLoginAttempt(ctx, sqlc.InsertLoginAttemptParams{AccountKey: accountKey, Ip: ip})
	if err != nil {
		return uuid.Nil, fmt.Errorf("auth: registrar intento de login: %w", err)
	}
	recent, err := s.loginAttempts.CountRecentLoginAttempts(ctx, sqlc.CountRecentLoginAttemptsParams{AccountKey: accountKey, Ip: ip, ExcludeID: id})
	if err != nil {
		s.dropLoginAttempt(ctx, id)
		return uuid.Nil, fmt.Errorf("auth: contar intentos de login: %w", err)
	}

	// Hay que esperar a que se libere cada límite agotado: el más tardío.
	var retryAt time.Time
	for _, l := range []struct {
		attempts int32
		limit    int
		oldest   time.Time
	}{
		{recent.PairAttempts, maxLoginFailuresPerAccountIP, recent.PairOldest},
		{recent.AccountAttempts, maxLoginFailuresPerAccount, recent.AccountOldest},
		{recent.IpAttempts, maxLoginFailuresPerIP, recent.IpOldest},
	} {
		if int(l.attempts) >= l.limit {
			if at := l.oldest.Add(loginAttemptWindow); at.After(retryAt) {
				retryAt = at
			}
		}
	}
	if retryAt.IsZero() {
		return id, nil
	}
	s.dropLoginAttempt(ctx, id)
	return uuid.Nil, &domain.RateLimitError{
		Msg:     fmt.Sprintf("demasiados intentos; inténtalo de nuevo en %s", ceilMinutes(retryAt.Sub(s.now()))),
		RetryAt: retryAt,
	}
}

// clearLoginFailures retira el intento de un inicio de sesión correcto y
// marca los fallos previos de la cuenta, que siguen contando para la IP.
// Un error aquí no impide entrar: solo se registra.
func (s *AuthService) clearLoginFailures(ctx context.Context, attempt uuid.UUID, accountKey string) {
	s.dropLoginAttempt(ctx, attempt)
	if err := s.loginAttempts.ClearLoginAttempts(context.WithoutCancel(ctx), accountKey); err != nil {
		log.Printf("auth: reiniciar intentos de login de %s: %v", accountKey, err)
	}
}

// dropLoginAttempt borra un intento que no fue un fallo. Usa un contexto
// sin cancelación: si el cliente corta la conexión, la fila no debe quedar
// contando como fallo.
func (s *AuthService) dropLoginAttempt(ctx context.Context, id uuid.UUID) {
	if err := s.loginAttempts.DeleteLoginAttempt(context.WithoutCancel(ctx), id); err != nil {
		log.Printf("auth: retirar intento de login %s: %v", id, err)
	}
}

// loginIPKey agrupa la IP del cliente para el límite por IP: una IPv4 tal
// cual y una IPv6 por su prefijo /64, que un proveedor suele asignar entero
// a cada cliente. Una IP que no se puede interpretar se usa como texto.
func loginIPKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		prefix, err := addr.Prefix(64)
		if err == nil {
			return prefix.String()
		}
	}
	return addr.String()
}

// ceilMinutes expresa una espera en minutos redondeando hacia arriba, con
// un mínimo de 1: nunca promete menos tiempo del que falta.
func ceilMinutes(d time.Duration) string {
	return plural(max(int(math.Ceil(d.Minutes())), 1), "minuto", "minutos")
}
