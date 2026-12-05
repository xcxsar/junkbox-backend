package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// randomHash genera un token_hash único de 64 caracteres hex.
func randomHash() string {
	return strings.ReplaceAll(uuid.NewString()+uuid.NewString(), "-", "")
}

// USER-01: el cooldown del username y los efectos de confirmar un cambio de
// correo están en SQL, así que se prueban contra PostgreSQL (se omite sin
// TEST_DATABASE_URL).

func newProfileTestUser(t *testing.T, db *sql.DB) sqlc.User {
	t.Helper()
	id := uuid.New()
	username := "u01" + strings.ReplaceAll(id.String()[:8], "-", "")
	exec(t, db, `INSERT INTO users (id, username, email, hashed_password, display_name, avatar_url) VALUES ($1, $2, $3, 'x', 'Prueba', 'https://x.mx/a.png')`,
		id, username, username+"@example.invalid")
	t.Cleanup(func() { exec(t, db, `DELETE FROM users WHERE id = $1`, id) })
	u, err := sqlc.New(db).GetUserByID(context.Background(), id)
	if err != nil {
		t.Fatalf("leer usuario: %v", err)
	}
	return u
}

func TestUpdateUserProfileContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	u := newProfileTestUser(t, db)
	other := newProfileTestUser(t, db)
	const day = 24 * 60 * 60

	// Solo display_name: el username y la foto no cambian.
	got, err := q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, DisplayName: sql.NullString{String: "Nuevo", Valid: true}, CooldownSeconds: 30 * day})
	if err != nil || got.DisplayName != "Nuevo" || got.Username != u.Username || got.UsernameChangedAt.Valid {
		t.Fatalf("solo display_name: %+v, %v", got, err)
	}

	// Primer cambio de username: siempre permitido y marca la fecha.
	first := u.Username + "a"
	got, err = q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, Username: sql.NullString{String: first, Valid: true}, CooldownSeconds: 30 * day})
	if err != nil || got.Username != first || !got.UsernameChangedAt.Valid {
		t.Fatalf("primer cambio: %+v, %v", got, err)
	}

	// Segundo cambio dentro del cooldown: sin filas y sin cambios.
	_, err = q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, Username: sql.NullString{String: u.Username + "b", Valid: true}, DisplayName: sql.NullString{String: "Otro", Valid: true}, CooldownSeconds: 30 * day})
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("cambio dentro del cooldown: esperaba sql.ErrNoRows, obtuve %v", err)
	}
	if now, _ := q.GetUserByID(ctx, u.ID); now.Username != first || now.DisplayName != "Nuevo" {
		t.Fatalf("un cambio rechazado no debe aplicar nada: %+v", now)
	}

	// El mismo username no es un cambio y no cuenta para el cooldown.
	if _, err := q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, Username: sql.NullString{String: first, Valid: true}, CooldownSeconds: 30 * day}); err != nil {
		t.Fatalf("mismo username: %v", err)
	}

	// Con cooldown 0 se permite; un username ocupado rompe el UNIQUE.
	_, err = q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, Username: sql.NullString{String: other.Username, Valid: true}})
	if !isUniqueViolation(err) {
		t.Fatalf("username ocupado: esperaba 23505, obtuve %v", err)
	}

	// avatar_url: se pone solo con set_avatar_url; NULL vuelve al robot del
	// username resultante (USER-03), también si cambia en el mismo UPDATE.
	const base = "https://api.dicebear.com/7.x/bottts/svg?seed="
	got, err = q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, SetAvatarUrl: true, AvatarUrl: sql.NullString{String: "https://x.mx/a.png", Valid: true}, DefaultAvatarBase: base})
	if err != nil || got.AvatarUrl != "https://x.mx/a.png" {
		t.Fatalf("poner avatar: %+v, %v", got, err)
	}
	got, err = q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, SetAvatarUrl: true, DefaultAvatarBase: base})
	if err != nil || got.AvatarUrl != base+first {
		t.Fatalf("quitar avatar debe volver al robot: %+v, %v", got, err)
	}
	second := u.Username + "c"
	got, err = q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, Username: sql.NullString{String: second, Valid: true}, SetAvatarUrl: true, DefaultAvatarBase: base})
	if err != nil || got.AvatarUrl != base+second {
		t.Fatalf("el robot debe usar el username nuevo: %+v, %v", got, err)
	}
	got, err = q.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{ID: u.ID, Username: sql.NullString{String: first, Valid: true}, DefaultAvatarBase: base})
	if err != nil || got.AvatarUrl != base+second {
		t.Fatalf("cambiar el username no debe tocar el avatar: %+v, %v", got, err)
	}

	// La BD rechaza un nombre vacío aunque se salte la validación.
	if _, err := db.ExecContext(ctx, `UPDATE users SET display_name = '  ' WHERE id = $1`, u.ID); err == nil {
		t.Fatal("el CHECK debe rechazar un display_name en blanco")
	}
	// USER-03: tampoco admite una cuenta sin avatar.
	if _, err := db.ExecContext(ctx, `UPDATE users SET avatar_url = NULL WHERE id = $1`, u.ID); err == nil {
		t.Fatal("avatar_url debe ser NOT NULL")
	}
}

func TestConfirmEmailChangeContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	tx := NewAccountTx(db)
	u := newProfileTestUser(t, db)
	newEmail := "nuevo." + u.Username + "@example.invalid"

	issue := func(purpose domain.EmailTokenPurpose, newEmail string) string {
		t.Helper()
		hash := randomHash()
		err := tx.IssueEmailToken(ctx, ports.IssuedEmailToken{
			UserID: u.ID, Purpose: purpose, TokenHash: hash, ExpiresAt: time.Now().Add(time.Hour), NewEmail: newEmail,
			Email: domain.Email{To: u.Email, Subject: "prueba", Text: "t", HTML: "h"},
		})
		if err != nil {
			t.Fatalf("emitir token %s: %v", purpose, err)
		}
		return hash
	}
	t.Cleanup(func() { exec(t, db, `DELETE FROM email_outbox WHERE to_address IN ($1, $2)`, u.Email, newEmail) })
	issue(domain.PurposePasswordReset, "")
	changeHash := issue(domain.PurposeEmailChange, newEmail)
	exec(t, db, `INSERT INTO refresh_tokens (user_id, token_hash, family_id, expires_at) VALUES ($1, $2, $3, NOW() + INTERVAL '1 day')`,
		u.ID, randomHash(), uuid.New())

	var notifiedOld, notifiedNew string
	err := tx.ConfirmEmailChange(ctx, changeHash, func(before sqlc.User, email string) (domain.Email, error) {
		notifiedOld, notifiedNew = before.Email, email
		return domain.Email{To: before.Email, Subject: "aviso", Text: "t", HTML: "h"}, nil
	})
	if err != nil {
		t.Fatalf("ConfirmEmailChange: %v", err)
	}
	if notifiedOld != u.Email || notifiedNew != newEmail {
		t.Errorf("notify recibió %q → %q", notifiedOld, notifiedNew)
	}
	got, _ := q.GetUserByID(ctx, u.ID)
	if got.Email != newEmail || !got.EmailVerifiedAt.Valid {
		t.Errorf("correo no aplicado o sin verificar: %+v", got)
	}
	var activeRefresh, pendingReset int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND NOT revoked`, u.ID).Scan(&activeRefresh)
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM user_email_tokens WHERE user_id = $1 AND purpose = 'password_reset' AND used_at IS NULL`, u.ID).Scan(&pendingReset)
	if activeRefresh != 0 || pendingReset != 0 {
		t.Errorf("deben revocarse las sesiones (%d activas) e invalidarse los enlaces de recuperación (%d pendientes)", activeRefresh, pendingReset)
	}
	if _, err := q.GetUserAccessRevocation(ctx, u.ID); err != nil {
		t.Errorf("debe registrarse el corte global de access tokens: %v", err)
	}
	if err := tx.ConfirmEmailChange(ctx, changeHash, nil); !errors.Is(err, domain.ErrInvalidEmailToken) {
		t.Errorf("el token es de un solo uso: %v", err)
	}

	// Correo ocupado entre la petición y la confirmación → ErrEmailTaken sin
	// cambiar nada.
	other := newProfileTestUser(t, db)
	takenHash := issue(domain.PurposeEmailChange, other.Email)
	err = tx.ConfirmEmailChange(ctx, takenHash, func(sqlc.User, string) (domain.Email, error) {
		return domain.Email{}, nil
	})
	if !errors.Is(err, domain.ErrEmailTaken) {
		t.Fatalf("correo ocupado: esperaba ErrEmailTaken, obtuve %v", err)
	}
	if now, _ := q.GetUserByID(ctx, u.ID); now.Email != newEmail {
		t.Errorf("un cambio rechazado no debe aplicar nada: %+v", now)
	}

	// El CHECK exige new_email justo con el propósito email_change.
	if _, err := db.ExecContext(ctx, `INSERT INTO user_email_tokens (user_id, purpose, token_hash, expires_at) VALUES ($1, 'email_change', $2, NOW())`, u.ID, randomHash()); err == nil {
		t.Error("el CHECK debe exigir new_email en email_change")
	}
}
