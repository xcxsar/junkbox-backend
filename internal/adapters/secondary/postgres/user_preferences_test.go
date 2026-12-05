package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// PREF-01: el upsert parcial, el CHECK y el borrado en cascada se prueban
// contra PostgreSQL (se omite sin TEST_DATABASE_URL).
func TestUserPreferencesContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	u := newProfileTestUser(t, db)

	if _, err := q.GetUserPreferences(ctx, u.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("sin preferencias guardadas debe devolver sql.ErrNoRows: %v", err)
	}
	row, err := q.UpsertUserPreferences(ctx, sqlc.UpsertUserPreferencesParams{UserID: u.ID, RecommendationFrequency: sql.NullString{String: "daily", Valid: true}})
	if err != nil || row.RecommendationFrequency != "daily" {
		t.Fatalf("crear: %+v, %v", row, err)
	}
	// NULL = no cambiar.
	row, err = q.UpsertUserPreferences(ctx, sqlc.UpsertUserPreferencesParams{UserID: u.ID})
	if err != nil || row.RecommendationFrequency != "daily" {
		t.Fatalf("upsert sin cambios: %+v, %v", row, err)
	}
	row, err = q.UpsertUserPreferences(ctx, sqlc.UpsertUserPreferencesParams{UserID: u.ID, RecommendationFrequency: sql.NullString{String: "never", Valid: true}})
	if err != nil || row.RecommendationFrequency != "never" {
		t.Fatalf("actualizar: %+v, %v", row, err)
	}
	if _, err := q.UpsertUserPreferences(ctx, sqlc.UpsertUserPreferencesParams{UserID: u.ID, RecommendationFrequency: sql.NullString{String: "monthly", Valid: true}}); err == nil {
		t.Fatal("el CHECK debe rechazar una frecuencia desconocida")
	}

	exec(t, db, `DELETE FROM users WHERE id = $1`, u.ID)
	if _, err := q.GetUserPreferences(ctx, u.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("las preferencias deben borrarse con el usuario: %v", err)
	}
}
