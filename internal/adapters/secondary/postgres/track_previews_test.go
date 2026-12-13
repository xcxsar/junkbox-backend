package postgres

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// PLAY-01: has_preview en las consultas de canciones sigue al ISRC y a
// preview_status, y la caché del enlace se guarda y se borra al marcar "no
// encontrada". Corre en una transacción que se revierte (se omite sin
// TEST_DATABASE_URL).
func TestTrackPreviewsContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlc.New(tx)

	var id int32
	if err := tx.QueryRowContext(ctx, `SELECT id FROM song_metadata WHERE isrc IS NOT NULL ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Skipf("hace falta una canción con ISRC: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE song_metadata SET preview_status = 'unknown', deezer_id = NULL, preview_url = NULL, preview_expires_at = NULL WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	hasPreview := func(step string, want bool) {
		t.Helper()
		row, err := q.GetTrack(ctx, sqlc.GetTrackParams{ID: id})
		if err != nil {
			t.Fatal(err)
		}
		if row.HasPreview != want {
			t.Errorf("%s: has_preview = %v, esperaba %v", step, row.HasPreview, want)
		}
	}

	// Sin consultar: optimista.
	hasPreview("sin consultar", true)

	expires := time.Now().Add(15 * time.Minute).Truncate(time.Second)
	if err := q.SaveTrackPreview(ctx, sqlc.SaveTrackPreviewParams{
		ID:               id,
		DeezerID:         sql.NullInt64{Int64: 116348190, Valid: true},
		PreviewUrl:       sql.NullString{String: "https://cdnt-preview.dzcdn.net/x.mp3", Valid: true},
		PreviewExpiresAt: sql.NullTime{Time: expires, Valid: true},
	}); err != nil {
		t.Fatal(err)
	}
	p, err := q.GetTrackPreview(ctx, sqlc.GetTrackPreviewParams{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if p.PreviewStatus != "found" || p.DeezerID.Int64 != 116348190 || !p.PreviewExpiresAt.Time.Equal(expires) {
		t.Errorf("tras guardar: %+v", p)
	}
	hasPreview("encontrada", true)

	if err := q.MarkTrackPreviewNotFound(ctx, id); err != nil {
		t.Fatal(err)
	}
	p, err = q.GetTrackPreview(ctx, sqlc.GetTrackPreviewParams{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if p.PreviewStatus != "not_found" || p.DeezerID.Valid || p.PreviewUrl.Valid || p.PreviewExpiresAt.Valid {
		t.Errorf("tras marcar: %+v", p)
	}
	hasPreview("no encontrada", false)

	// Sin ISRC nunca tiene vista previa.
	if _, err := tx.ExecContext(ctx, `UPDATE song_metadata SET isrc = NULL, preview_status = 'unknown' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	hasPreview("sin ISRC", false)
}
