package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// USER-02: la transacción de ChangePassword y el conteo de intentos se
// prueban contra PostgreSQL (se omite sin TEST_DATABASE_URL).
func TestChangePasswordContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	tx := NewAccountTx(db)
	u := newProfileTestUser(t, db)
	t.Cleanup(func() { exec(t, db, `DELETE FROM email_outbox WHERE to_address = $1`, u.Email) })

	// Intentos: vacío → 0 y oldest = NOW(); dos intentos → 2 y el más antiguo.
	row, err := q.CountRecentPasswordAttempts(ctx, u.ID)
	if err != nil || row.Attempts != 0 {
		t.Fatalf("sin intentos: %+v, %v", row, err)
	}
	exec(t, db, `INSERT INTO password_attempts (user_id, created_at) VALUES ($1, NOW() - INTERVAL '30 minutes'), ($1, NOW() - INTERVAL '2 hours')`, u.ID)
	if err := q.InsertPasswordAttempt(ctx, u.ID); err != nil {
		t.Fatalf("InsertPasswordAttempt: %v", err)
	}
	row, err = q.CountRecentPasswordAttempts(ctx, u.ID)
	if err != nil || row.Attempts != 2 || time.Since(row.Oldest) < 29*time.Minute || time.Since(row.Oldest) > 31*time.Minute {
		t.Fatalf("solo cuentan los de la última hora y oldest es el más antiguo de ellos: %+v, %v", row, err)
	}

	// Una sesión abierta y un enlace de recuperación pendiente.
	exec(t, db, `INSERT INTO refresh_tokens (user_id, token_hash, family_id, expires_at) VALUES ($1, $2, $3, NOW() + INTERVAL '1 day')`, u.ID, randomHash(), uuid.New())
	if err := tx.IssueEmailToken(ctx, ports.IssuedEmailToken{
		UserID: u.ID, Purpose: domain.PurposePasswordReset, TokenHash: randomHash(), ExpiresAt: time.Now().Add(time.Hour),
		Email: domain.Email{To: u.Email, Subject: "reset", Text: "t", HTML: "h"},
	}); err != nil {
		t.Fatalf("emitir enlace de recuperación: %v", err)
	}

	before := time.Now()
	cut, err := tx.ChangePassword(ctx, u.ID, "nuevo-hash", func(user sqlc.User) (domain.Email, error) {
		return domain.Email{To: user.Email, Subject: "cambio", Text: "t", HTML: "h"}, nil
	})
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if cut.Before(before.Add(-time.Second)) || cut.After(time.Now().Add(time.Second)) {
		t.Errorf("el corte devuelto (%v) debe ser el de esta transacción", cut)
	}
	got, _ := q.GetUserByID(ctx, u.ID)
	stored, _ := q.GetUserAccessRevocation(ctx, u.ID)
	var activeRefresh, pendingReset, attempts, notices int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND NOT revoked`, u.ID).Scan(&activeRefresh)
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM user_email_tokens WHERE user_id = $1 AND purpose = 'password_reset' AND used_at IS NULL`, u.ID).Scan(&pendingReset)
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM password_attempts WHERE user_id = $1`, u.ID).Scan(&attempts)
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM email_outbox WHERE to_address = $1 AND subject = 'cambio'`, u.Email).Scan(&notices)
	switch {
	case got.HashedPassword != "nuevo-hash":
		t.Error("no se guardó el hash nuevo")
	case !stored.Equal(cut):
		t.Errorf("corte guardado %v ≠ devuelto %v", stored, cut)
	case activeRefresh != 0:
		t.Errorf("quedan %d sesiones abiertas", activeRefresh)
	case pendingReset != 0:
		t.Errorf("quedan %d enlaces de recuperación pendientes", pendingReset)
	case attempts != 0:
		t.Errorf("quedan %d intentos fallidos", attempts)
	case notices != 1:
		t.Errorf("avisos encolados = %d", notices)
	}

	// La purga quita solo los intentos de más de una hora.
	exec(t, db, `INSERT INTO password_attempts (user_id, created_at) VALUES ($1, NOW() - INTERVAL '2 hours'), ($1, NOW())`, u.ID)
	if _, err := q.PurgeOldPasswordAttempts(ctx); err != nil {
		t.Fatalf("PurgeOldPasswordAttempts: %v", err)
	}
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM password_attempts WHERE user_id = $1`, u.ID).Scan(&attempts)
	if attempts != 1 {
		t.Errorf("tras la purga quedan %d intentos, se esperaba 1", attempts)
	}
}
