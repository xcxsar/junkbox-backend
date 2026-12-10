package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// SPOT-01: states de un solo uso, límite por usuario, una cuenta de Spotify
// por usuario, bloqueo de la fila y borrado en cascada contra PostgreSQL (se
// omite sin TEST_DATABASE_URL).
func TestSpotifyLinksContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	a, b := newProfileTestUser(t, db), newProfileTestUser(t, db)
	future := time.Now().Add(10 * time.Minute)

	// states: el prune deja los keep más recientes vigentes y borra vencidos.
	exec(t, db, `INSERT INTO spotify_oauth_states (state_hash, user_id, code_verifier_enc, expires_at, created_at) VALUES
		(repeat('a', 64), $1, 'v', NOW() - interval '1 minute', NOW() - interval '20 minute'),
		(repeat('b', 64), $1, 'v', $2, NOW() - interval '3 minute'),
		(repeat('c', 64), $1, 'v', $2, NOW() - interval '2 minute'),
		(repeat('d', 64), $1, 'v', $2, NOW() - interval '1 minute'),
		(repeat('e', 64), $3, 'v', $2, NOW() - interval '9 minute')`, a.ID, future, b.ID)
	if err := q.PruneSpotifyOAuthStates(ctx, sqlc.PruneSpotifyOAuthStatesParams{UserID: a.ID, Keep: 2}); err != nil {
		t.Fatal(err)
	}
	var left []string
	rows, err := db.QueryContext(ctx, `SELECT left(state_hash, 1) FROM spotify_oauth_states WHERE user_id IN ($1, $2) ORDER BY 1`, a.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		left = append(left, s)
	}
	_ = rows.Close()
	if len(left) != 3 || left[0] != "c" || left[1] != "d" || left[2] != "e" {
		t.Fatalf("tras el prune quedan %v; esperaba c, d (los 2 más recientes de a) y e (de b)", left)
	}

	got, err := q.ConsumeSpotifyOAuthState(ctx, repeat('c'))
	if err != nil || got.UserID != a.ID || got.CodeVerifierEnc != "v" {
		t.Fatalf("consumir: %+v, %v", got, err)
	}
	if _, err := q.ConsumeSpotifyOAuthState(ctx, repeat('c')); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("un state se consume una sola vez: %v", err)
	}

	// Vinculación: upsert, una cuenta de Spotify por usuario.
	link := func(userID [16]byte, spotifyID string) sqlc.UpsertSpotifyLinkParams {
		return sqlc.UpsertSpotifyLinkParams{UserID: userID, SpotifyUserID: spotifyID, DisplayName: sql.NullString{String: "N", Valid: true},
			Scopes: "streaming", AccessTokenEnc: "v1:a", RefreshTokenEnc: "v1:r", ExpiresAt: future}
	}
	if err := q.UpsertSpotifyLink(ctx, link(a.ID, "spot-a-"+a.Username)); err != nil {
		t.Fatal(err)
	}
	if err := q.UpsertSpotifyLink(ctx, link(a.ID, "spot-a2-"+a.Username)); err != nil {
		t.Fatalf("volver a vincular otra cuenta debe reemplazar: %v", err)
	}
	if err := q.UpsertSpotifyLink(ctx, link(b.ID, "spot-a2-"+a.Username)); !isUniqueViolation(err) {
		t.Fatalf("la cuenta de a no puede vincularse a b: %v", err)
	}
	summary, err := q.GetSpotifyLinkSummary(ctx, a.ID)
	if err != nil || summary.String != "N" {
		t.Fatalf("resumen: %+v, %v", summary, err)
	}

	// WithLockedLink: confirma con nil, revierte con error, ErrNoRows sin fila.
	tx := NewSpotifyLinkTx(db)
	err = tx.WithLockedLink(ctx, a.ID, func(l sqlc.SpotifyLink, w ports.SpotifyLinkWriter) error {
		return w.UpdateSpotifyLinkTokens(ctx, sqlc.UpdateSpotifyLinkTokensParams{UserID: l.UserID, AccessTokenEnc: "v1:a2", RefreshTokenEnc: "v1:r2", ExpiresAt: future, Product: sql.NullString{String: "premium", Valid: true}, Scopes: "streaming"})
	})
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	err = tx.WithLockedLink(ctx, a.ID, func(l sqlc.SpotifyLink, w ports.SpotifyLinkWriter) error {
		_ = w.DeleteSpotifyLink(ctx, l.UserID)
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("el error de fn se devuelve: %v", err)
	}
	if l, err := q.GetSpotifyLink(ctx, a.ID); err != nil || l.AccessTokenEnc != "v1:a2" || l.Product.String != "premium" {
		t.Fatalf("debe conservar la actualización y revertir el borrado: %+v, %v", l, err)
	}
	if err := tx.WithLockedLink(ctx, b.ID, nil); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("sin vinculación: %v", err)
	}

	// Borrado en cascada con el usuario.
	exec(t, db, `DELETE FROM users WHERE id = $1`, a.ID)
	if _, err := q.GetSpotifyLink(ctx, a.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("la vinculación debe borrarse con el usuario: %v", err)
	}
	var states int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM spotify_oauth_states WHERE user_id = $1`, a.ID).Scan(&states)
	if states != 0 {
		t.Errorf("los states deben borrarse con el usuario: %d", states)
	}
}

func repeat(c byte) string {
	b := make([]byte, 64)
	for i := range b {
		b[i] = c
	}
	return string(b)
}
