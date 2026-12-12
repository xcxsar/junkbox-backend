package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// USER-06: fotos subidas contra PostgreSQL (se omite sin TEST_DATABASE_URL).
func TestAvatarsContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	tx := NewAvatarTx(db)
	u := newProfileTestUser(t, db)

	save := func(contentType string) (uuid.UUID, string) {
		t.Helper()
		id := uuid.New()
		url := "http://localhost:8080/api/v1/avatars/" + id.String() + ".jpg"
		user, err := tx.ReplaceAvatar(ctx, sqlc.ReplaceUserAvatarParams{ID: id, UserID: u.ID, ContentType: contentType, Data: []byte{1, 2, 3}}, url)
		if err != nil || user.AvatarUrl != url {
			t.Fatalf("ReplaceAvatar: %+v, %v", user, err)
		}
		return id, url
	}
	count := func() int {
		var n int
		_ = db.QueryRowContext(ctx, `SELECT count(*) FROM user_avatars WHERE user_id = $1`, u.ID).Scan(&n)
		return n
	}

	first, _ := save("image/jpeg")
	if row, err := q.GetAvatar(ctx, first); err != nil || row.ContentType != "image/jpeg" || len(row.Data) != 3 {
		t.Fatalf("GetAvatar: %+v, %v", row, err)
	}
	// Una nueva reemplaza a la anterior.
	second, url := save("image/png")
	if _, err := q.GetAvatar(ctx, first); !errors.Is(err, sql.ErrNoRows) || count() != 1 {
		t.Fatalf("la anterior debía borrarse: %v (quedan %d)", err, count())
	}
	// Tipo no permitido.
	if _, err := tx.ReplaceAvatar(ctx, sqlc.ReplaceUserAvatarParams{ID: uuid.New(), UserID: u.ID, ContentType: "image/gif", Data: []byte{1}}, "x"); err == nil {
		t.Error("el CHECK debía rechazar image/gif")
	}
	// Usuario inexistente: ErrNotFound, sin violar la FK.
	if _, err := tx.ReplaceAvatar(ctx, sqlc.ReplaceUserAvatarParams{ID: uuid.New(), UserID: uuid.New(), ContentType: "image/jpeg", Data: []byte{1}}, "x"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("usuario inexistente: %v", err)
	}

	update := func(arg sqlc.UpdateUserProfileParams) error {
		arg.ID, arg.DefaultAvatarBase, arg.CooldownSeconds = u.ID, "https://api.dicebear.com/7.x/bottts/svg?seed=", (30 * 24 * time.Hour).Seconds()
		_, err := q.UpdateUserProfile(ctx, arg)
		return err
	}
	// PATCH sin tocar el avatar, o reenviando la misma URL: la foto se queda.
	if err := update(sqlc.UpdateUserProfileParams{DisplayName: sql.NullString{String: "Otro", Valid: true}}); err != nil || count() != 1 {
		t.Fatalf("sin avatar_url: %v (quedan %d)", err, count())
	}
	if err := update(sqlc.UpdateUserProfileParams{SetAvatarUrl: true, AvatarUrl: sql.NullString{String: url, Valid: true}}); err != nil || count() != 1 {
		t.Fatalf("misma URL: %v (quedan %d)", err, count())
	}
	// Un cambio de username dentro del cooldown no aplica nada: tampoco
	// borra la foto.
	exec(t, db, `UPDATE users SET username_changed_at = NOW() WHERE id = $1`, u.ID)
	if err := update(sqlc.UpdateUserProfileParams{SetAvatarUrl: true, Username: sql.NullString{String: u.Username + "x", Valid: true}}); !errors.Is(err, sql.ErrNoRows) || count() != 1 {
		t.Fatalf("cooldown: %v (quedan %d)", err, count())
	}
	// Volver al robot borra la foto.
	if err := update(sqlc.UpdateUserProfileParams{SetAvatarUrl: true}); err != nil || count() != 0 {
		t.Fatalf("avatar_url null: %v (quedan %d)", err, count())
	}
	if _, err := q.GetAvatar(ctx, second); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("la foto debía borrarse: %v", err)
	}
	// Un enlace externo también.
	save("image/jpeg")
	if err := update(sqlc.UpdateUserProfileParams{SetAvatarUrl: true, AvatarUrl: sql.NullString{String: "https://x.mx/yo.png", Valid: true}}); err != nil || count() != 0 {
		t.Fatalf("enlace externo: %v (quedan %d)", err, count())
	}
	// Al eliminar la cuenta cae en cascada.
	save("image/jpeg")
	exec(t, db, `DELETE FROM users WHERE id = $1`, u.ID)
	if count() != 0 {
		t.Error("la foto debía caer con la cuenta")
	}
}
