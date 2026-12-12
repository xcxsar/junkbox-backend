package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// AUTH-07: conteo, reinicio y purga de login_attempts contra PostgreSQL
// (se omite sin TEST_DATABASE_URL).
func TestLoginAttemptsContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	key := "id:test-" + uuid.NewString()
	other := "id:test-" + uuid.NewString()
	ip, otherIP := "test-"+uuid.NewString(), "test-"+uuid.NewString()
	t.Cleanup(func() {
		exec(t, db, `DELETE FROM login_attempts WHERE account_key IN ($1, $2) OR ip IN ($3, $4)`, key, other, ip, otherIP)
	})

	count := func(exclude uuid.UUID) sqlc.CountRecentLoginAttemptsRow {
		t.Helper()
		row, err := q.CountRecentLoginAttempts(ctx, sqlc.CountRecentLoginAttemptsParams{AccountKey: key, Ip: ip, ExcludeID: exclude})
		if err != nil {
			t.Fatalf("CountRecentLoginAttempts: %v", err)
		}
		return row
	}

	if row := count(uuid.Nil); row.PairAttempts != 0 || row.AccountAttempts != 0 || row.IpAttempts != 0 {
		t.Fatalf("sin intentos: %+v", row)
	}
	// Pareja 10 min atrás, misma cuenta desde otra IP, otra cuenta desde la
	// misma IP, y uno vencido (20 min) que no cuenta.
	exec(t, db, `INSERT INTO login_attempts (account_key, ip, created_at) VALUES
		($1, $3, NOW() - INTERVAL '10 minutes'),
		($1, $4, NOW() - INTERVAL '5 minutes'),
		($2, $3, NOW() - INTERVAL '12 minutes'),
		($1, $3, NOW() - INTERVAL '20 minutes')`, key, other, ip, otherIP)
	own, err := q.InsertLoginAttempt(ctx, sqlc.InsertLoginAttemptParams{AccountKey: key, Ip: ip})
	if err != nil {
		t.Fatalf("InsertLoginAttempt: %v", err)
	}

	row := count(own)
	if row.PairAttempts != 1 || row.AccountAttempts != 2 || row.IpAttempts != 2 {
		t.Errorf("conteos sin el propio = %+v, esperaba pareja 1, cuenta 2, IP 2", row)
	}
	if age := time.Since(row.PairOldest); age < 9*time.Minute || age > 11*time.Minute {
		t.Errorf("pair_oldest hace %v, esperaba ~10 min", age)
	}
	if age := time.Since(row.IpOldest); age < 11*time.Minute || age > 13*time.Minute {
		t.Errorf("ip_oldest hace %v, esperaba ~12 min", age)
	}
	if row := count(uuid.Nil); row.PairAttempts != 2 {
		t.Errorf("con el propio, pareja = %d, esperaba 2", row.PairAttempts)
	}

	if err := q.DeleteLoginAttempt(ctx, own); err != nil {
		t.Fatalf("DeleteLoginAttempt: %v", err)
	}
	if row := count(uuid.Nil); row.PairAttempts != 1 {
		t.Errorf("tras retirar el propio, pareja = %d", row.PairAttempts)
	}

	// Al reiniciar la cuenta, sus fallos dejan de contar para ella y para
	// la pareja, pero siguen contando para la IP.
	if err := q.ClearLoginAttempts(ctx, key); err != nil {
		t.Fatalf("ClearLoginAttempts: %v", err)
	}
	if row := count(uuid.Nil); row.PairAttempts != 0 || row.AccountAttempts != 0 || row.IpAttempts != 2 {
		t.Errorf("tras reiniciar = %+v, esperaba pareja 0, cuenta 0, IP 2", row)
	}

	// La purga quita solo los de más de 15 minutos.
	if _, err := q.PurgeOldLoginAttempts(ctx); err != nil {
		t.Fatalf("PurgeOldLoginAttempts: %v", err)
	}
	var left int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM login_attempts WHERE account_key IN ($1, $2)`, key, other).Scan(&left)
	if left != 3 {
		t.Errorf("tras la purga quedan %d, esperaba 3", left)
	}
}

// AUTH-07: recuperar o cambiar la contraseña reinicia los fallos de login de
// la cuenta.
func TestAccountTxReiniciaIntentosDeLogin(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	tx := NewAccountTx(db)
	u := newProfileTestUser(t, db)
	key := domain.LoginAccountKey(u.ID)
	t.Cleanup(func() {
		exec(t, db, `DELETE FROM login_attempts WHERE account_key = $1`, key)
		exec(t, db, `DELETE FROM email_outbox WHERE to_address = $1`, u.Email)
	})
	notify := func(user sqlc.User) (domain.Email, error) {
		return domain.Email{To: user.Email, Subject: "aviso", Text: "t", HTML: "h"}, nil
	}
	pending := func() int {
		row, err := q.CountRecentLoginAttempts(ctx, sqlc.CountRecentLoginAttemptsParams{AccountKey: key, Ip: "-", ExcludeID: uuid.Nil})
		if err != nil {
			t.Fatalf("CountRecentLoginAttempts: %v", err)
		}
		return int(row.AccountAttempts)
	}

	exec(t, db, `INSERT INTO login_attempts (account_key, ip) VALUES ($1, 'a'), ($1, 'b')`, key)
	if _, err := tx.ChangePassword(ctx, u.ID, "hash-1", notify); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	if n := pending(); n != 0 {
		t.Errorf("tras ChangePassword cuentan %d fallos", n)
	}

	exec(t, db, `INSERT INTO login_attempts (account_key, ip) VALUES ($1, 'a')`, key)
	token := randomHash()
	exec(t, db, `INSERT INTO user_email_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1, 'password_reset', $2, NOW() + INTERVAL '1 hour')`, u.ID, token)
	if err := tx.ResetPassword(ctx, token, "hash-2", notify); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	if n := pending(); n != 0 {
		t.Errorf("tras ResetPassword cuentan %d fallos", n)
	}
}
