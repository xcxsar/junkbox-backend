package postgres

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// PREF-02: selección guardada de "Hecho para tus oídos" contra PostgreSQL
// (se omite sin TEST_DATABASE_URL).
func TestHomeSelectionContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	store := NewRecommendationStore(db)
	u := newProfileTestUser(t, db)

	var ids []int32
	rows, err := db.QueryContext(ctx, `SELECT id FROM song_metadata WHERE embedding IS NOT NULL ORDER BY id LIMIT 4`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int32
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil || len(ids) < 4 {
		t.Skipf("hacen falta 4 canciones con embedding: %v", err)
	}

	if _, err := store.GetHomeSelection(ctx, u.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("sin selección: %v", err)
	}
	at := time.Date(2026, 12, 10, 15, 0, 0, 0, time.UTC)
	saved := []int32{ids[3], ids[2], ids[1]}
	if err := store.UpsertHomeSelection(ctx, sqlc.UpsertHomeSelectionParams{
		UserID: u.ID, Strategy: "similar_to_last", SeedID: sql.NullInt32{Int32: ids[0], Valid: true},
		TrackIds: saved, Timezone: "America/Mazatlan", ComputedAt: at,
	}); err != nil {
		t.Fatalf("UpsertHomeSelection: %v", err)
	}
	sel, err := store.GetHomeSelection(ctx, u.ID)
	if err != nil || sel.Strategy != "similar_to_last" || sel.SeedID.Int32 != ids[0] || len(sel.TrackIds) != 3 || sel.TrackIds[0] != ids[3] ||
		sel.Timezone != "America/Mazatlan" || !sel.ComputedAt.Equal(at) {
		t.Fatalf("selección leída: %+v, %v", sel, err)
	}

	// Rehidratar respeta el orden guardado y quita lo ya calificado.
	exec(t, db, `INSERT INTO ratings (user_id, song_id, score) VALUES ($1, $2, 4.0)`, u.ID, ids[2])
	got, err := store.ListHomeTracksByIDs(ctx, sqlc.ListHomeTracksByIDsParams{Ids: saved, UserID: u.ID, MaxResults: 10})
	if err != nil || len(got) != 2 || got[0].ID != ids[3] || got[1].ID != ids[1] {
		t.Fatalf("rehidratar: %v, %v", got, err)
	}
	if got, _ := store.ListHomeTracksByIDs(ctx, sqlc.ListHomeTracksByIDsParams{Ids: saved, UserID: u.ID, MaxResults: 1}); len(got) != 1 || got[0].ID != ids[3] {
		t.Fatalf("max_results: %v", got)
	}

	// La semilla trae cuándo se calificó.
	seed, err := store.GetRecommendationSeed(ctx, u.ID)
	if err != nil || seed.ID != ids[2] || time.Since(seed.ActivityAt) > time.Minute {
		t.Fatalf("semilla: %+v, %v", seed, err)
	}
	if s, err := store.GetHomeSeed(ctx, ids[0]); err != nil || s.ID != ids[0] {
		t.Fatalf("GetHomeSeed: %+v, %v", s, err)
	}

	// Volver a guardar reemplaza; una estrategia desconocida no entra.
	if err := store.UpsertHomeSelection(ctx, sqlc.UpsertHomeSelectionParams{UserID: u.ID, Strategy: "popular", TrackIds: []int32{}, Timezone: "UTC", ComputedAt: at.Add(time.Hour)}); err != nil {
		t.Fatalf("reemplazar: %v", err)
	}
	if sel, _ := store.GetHomeSelection(ctx, u.ID); sel.Strategy != "popular" || sel.SeedID.Valid || len(sel.TrackIds) != 0 || sel.Timezone != "UTC" {
		t.Fatalf("tras reemplazar: %+v", sel)
	}
	if err := store.UpsertHomeSelection(ctx, sqlc.UpsertHomeSelectionParams{UserID: u.ID, Strategy: "otra", TrackIds: []int32{}, Timezone: "UTC", ComputedAt: at}); err == nil {
		t.Error("el CHECK debía rechazar una estrategia desconocida")
	}
}

// PREF-02: cálculo de sugerencias por usuario y perfiles globales.
func TestUserSuggestionsContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	refresher := NewSuggestionRefresher(db)
	a, b, c := newProfileTestUser(t, db), newProfileTestUser(t, db), newProfileTestUser(t, db)

	var song int32
	if err := db.QueryRowContext(ctx, `SELECT id FROM song_metadata WHERE embedding IS NOT NULL AND artist_id IS NOT NULL ORDER BY id LIMIT 1`).Scan(&song); err != nil {
		t.Skipf("hace falta una canción con embedding y artista: %v", err)
	}
	// A y B califican bien la misma canción (artista en común).
	exec(t, db, `INSERT INTO ratings (user_id, song_id, score) VALUES ($1, $3, 4.5), ($2, $3, 5.0)`, a.ID, b.ID, song)
	// Una sugerencia previa de C, que el cálculo de A no debe tocar.
	exec(t, db, `INSERT INTO user_suggestions (user_id, suggested_id, rank, kind) VALUES ($1, $2, 1, 'similar_taste')`, c.ID, a.ID)

	params := func(userID uuid.UUID, at time.Time) ports.UserSuggestionRefresh {
		return ports.UserSuggestionRefresh{UserID: userID, Timezone: "America/Mazatlan", ComputedAt: at, MinScore: 3.5, MaxPerUser: 100}
	}
	if _, err := q.GetSuggestionRefresh(ctx, sqlc.GetSuggestionRefreshParams{UserID: a.ID, MinScore: 3.5}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("sin cálculo: %v", err)
	}

	// Calculado "hace una hora": la calificación de A es posterior.
	past := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	n, err := refresher.RefreshUserSuggestions(ctx, params(a.ID, past))
	if err != nil || n < 1 {
		t.Fatalf("RefreshUserSuggestions: %d, %v", n, err)
	}
	var kind string
	if err := db.QueryRowContext(ctx, `SELECT kind FROM user_suggestions WHERE user_id = $1 AND suggested_id = $2`, a.ID, b.ID).Scan(&kind); err != nil || kind != "common_artists" {
		t.Fatalf("A debía tener a B por artista en común: %q, %v", kind, err)
	}
	var profiles, cRows int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM user_taste_profiles WHERE user_id = $1`, a.ID).Scan(&profiles)
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM user_suggestions WHERE user_id = $1`, c.ID).Scan(&cRows)
	if profiles != 1 || cRows != 1 {
		t.Errorf("perfil de A = %d (esperaba 1); sugerencias de C = %d (esperaba 1, intactas)", profiles, cRows)
	}
	run, err := q.GetSuggestionRefresh(ctx, sqlc.GetSuggestionRefreshParams{UserID: a.ID, MinScore: 3.5})
	if err != nil || run.Timezone != "America/Mazatlan" || !run.ComputedAt.Equal(past) || int64(run.Stored) != n || !run.NewLikes {
		t.Fatalf("último cálculo: %+v, %v (new_likes debía ser true)", run, err)
	}

	// Calculado después de la calificación: sin gustos nuevos.
	if _, err := refresher.RefreshUserSuggestions(ctx, params(a.ID, time.Now().Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	if run, _ := q.GetSuggestionRefresh(ctx, sqlc.GetSuggestionRefreshParams{UserID: a.ID, MinScore: 3.5}); run.NewLikes {
		t.Error("new_likes debía ser false")
	}

	// Cálculos simultáneos del mismo usuario y del worker global no fallan.
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := refresher.RefreshUserSuggestions(ctx, params(a.ID, time.Now()))
			errs <- err
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err := refresher.RefreshTasteProfiles(ctx, 3.5)
		errs <- err
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("cálculo simultáneo: %v", err)
		}
	}

	// Sin gustos, el cálculo borra su perfil y sus sugerencias.
	exec(t, db, `DELETE FROM ratings WHERE user_id = $1`, a.ID)
	if n, err := refresher.RefreshUserSuggestions(ctx, params(a.ID, time.Now())); err != nil || n != 0 {
		t.Fatalf("sin gustos: %d, %v", n, err)
	}
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM user_taste_profiles WHERE user_id = $1`, a.ID).Scan(&profiles)
	if profiles != 0 {
		t.Error("el perfil de A debía borrarse")
	}
}
