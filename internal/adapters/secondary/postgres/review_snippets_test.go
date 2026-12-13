package postgres

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// REV-03: los CHECK del fragmento rechazan lo inválido aunque el servicio
// no lo valide, y las 6 consultas que devuelven reseñas traen el fragmento.
// Las reseñas, el seguimiento y el guardado se crean en una transacción que
// se revierte (se omite sin TEST_DATABASE_URL).
func TestReviewSnippetsContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	author, viewer := newProfileTestUser(t, db), newProfileTestUser(t, db)

	var songID int32
	var songDuration sql.NullInt32
	if err := db.QueryRowContext(ctx, `SELECT id, duration_ms FROM song_metadata WHERE duration_ms > 60000 ORDER BY id LIMIT 1`).Scan(&songID, &songDuration); err != nil {
		t.Skipf("hace falta una canción de más de 1 minuto: %v", err)
	}
	var albumID uuid.UUID
	if err := db.QueryRowContext(ctx, `SELECT id FROM albums ORDER BY id LIMIT 1`).Scan(&albumID); err != nil {
		t.Skipf("hace falta un álbum: %v", err)
	}

	// Los CHECK, directo contra la tabla (cada intento falla solo).
	invalid := map[string]struct {
		song            any
		album           any
		start, duration any
	}{
		"solo inicio":     {songID, nil, 0, nil},
		"solo duración":   {songID, nil, nil, 10000},
		"muy corto":       {songID, nil, 0, 4999},
		"muy largo":       {songID, nil, 0, 30001},
		"inicio negativo": {songID, nil, -1, 10000},
		"reseña de álbum": {nil, albumID, 0, 10000},
	}
	for name, c := range invalid {
		_, err := db.ExecContext(ctx, `INSERT INTO reviews (user_id, song_id, album_id, content, snippet_start_ms, snippet_duration_ms) VALUES ($1, $2, $3, 'Reseña REV-03', $4, $5)`,
			author.ID, c.song, c.album, c.start, c.duration)
		if err == nil {
			t.Errorf("%s: el CHECK debía rechazarla", name)
			exec(t, db, `DELETE FROM reviews WHERE user_id = $1`, author.ID)
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlc.New(tx)

	id, err := q.CreateReview(ctx, sqlc.CreateReviewParams{
		UserID: author.ID, SongID: sql.NullInt32{Int32: songID, Valid: true}, Content: "Reseña con fragmento REV-03",
		SnippetStartMs: sql.NullInt32{Int32: 1000, Valid: true}, SnippetDurationMs: sql.NullInt32{Int32: 30000, Valid: true},
	})
	if err != nil {
		t.Fatalf("CreateReview: %v", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO follows (follower_id, followee_id) VALUES ($1, $2)`, viewer.ID, author.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO review_saves (review_id, user_id) VALUES ($1, $2)`, id, viewer.ID); err != nil {
		t.Fatal(err)
	}

	// GetReviewSong y GetSongDuration, para validar en el servicio.
	song, err := q.GetReviewSong(ctx, id)
	if err != nil || song.SongID.Int32 != songID || song.DurationMs != songDuration {
		t.Errorf("GetReviewSong = %+v, %v", song, err)
	}
	if d, err := q.GetSongDuration(ctx, songID); err != nil || d != songDuration {
		t.Errorf("GetSongDuration = %v, %v", d, err)
	}

	check := func(query string, start, duration sql.NullInt32) {
		t.Helper()
		if start.Int32 != 1000 || duration.Int32 != 30000 || !start.Valid || !duration.Valid {
			t.Errorf("%s: fragmento = %v, %v", query, start, duration)
		}
	}
	byID, err := q.GetReviewByID(ctx, sqlc.GetReviewByIDParams{ID: id, ViewerID: viewer.ID})
	if err != nil {
		t.Fatal(err)
	}
	check("GetReviewByID", byID.SnippetStartMs, byID.SnippetDurationMs)

	byTarget, err := q.ListReviewsByTarget(ctx, sqlc.ListReviewsByTargetParams{ViewerID: viewer.ID, SongID: sql.NullInt32{Int32: songID, Valid: true}, MaxResults: 50})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range byTarget {
		if r.ID == id {
			found = true
			check("ListReviewsByTarget", r.SnippetStartMs, r.SnippetDurationMs)
		}
	}
	if !found {
		t.Error("ListReviewsByTarget no trajo la reseña")
	}

	following, err := q.ListFollowingFeed(ctx, sqlc.ListFollowingFeedParams{ViewerID: viewer.ID, MaxResults: 10})
	if err != nil || len(following) != 1 {
		t.Fatalf("ListFollowingFeed = %d, %v", len(following), err)
	}
	check("ListFollowingFeed", following[0].SnippetStartMs, following[0].SnippetDurationMs)

	saved, err := q.ListSavedReviews(ctx, sqlc.ListSavedReviewsParams{ViewerID: viewer.ID, MaxResults: 10})
	if err != nil || len(saved) != 1 {
		t.Fatalf("ListSavedReviews = %d, %v", len(saved), err)
	}
	check("ListSavedReviews", saved[0].SnippetStartMs, saved[0].SnippetDurationMs)

	mine, err := q.ListUserReviews(ctx, sqlc.ListUserReviewsParams{ViewerID: viewer.ID, UserID: author.ID, MaxResults: 10})
	if err != nil || len(mine) != 1 {
		t.Fatalf("ListUserReviews = %d, %v", len(mine), err)
	}
	check("ListUserReviews", mine[0].SnippetStartMs, mine[0].SnippetDurationMs)

	popular, err := q.ListPopularFeed(ctx, sqlc.ListPopularFeedParams{ViewerID: viewer.ID, Tz: "UTC", MaxResults: 50})
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, r := range popular {
		if r.ID == id {
			found = true
			check("ListPopularFeed", r.SnippetStartMs, r.SnippetDurationMs)
		}
	}
	if !found {
		t.Error("ListPopularFeed no trajo la reseña")
	}

	// Editar sin fragmento lo quita.
	if _, err := q.UpdateReview(ctx, sqlc.UpdateReviewParams{ID: id, Content: "Reseña editada REV-03"}); err != nil {
		t.Fatal(err)
	}
	byID, err = q.GetReviewByID(ctx, sqlc.GetReviewByIDParams{ID: id, ViewerID: viewer.ID})
	if err != nil {
		t.Fatal(err)
	}
	if byID.SnippetStartMs.Valid || byID.SnippetDurationMs.Valid {
		t.Errorf("tras editar sin fragmento: %v, %v", byID.SnippetStartMs, byID.SnippetDurationMs)
	}
}
