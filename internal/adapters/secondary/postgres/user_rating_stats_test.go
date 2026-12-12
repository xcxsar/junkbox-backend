package postgres

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// PROF-03: los contadores de user_rating_stats que mantiene el trigger
// cuadran siempre con un agregado real sobre ratings (se omite sin
// TEST_DATABASE_URL).
func TestUserRatingStatsContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	u, other := newProfileTestUser(t, db), newProfileTestUser(t, db)

	var songs []int32
	rows, err := db.QueryContext(ctx, `SELECT id FROM song_metadata ORDER BY id LIMIT 2`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int32
		_ = rows.Scan(&id)
		songs = append(songs, id)
	}
	_ = rows.Close()
	var album, artist uuid.UUID
	if err := db.QueryRowContext(ctx, `SELECT id FROM albums ORDER BY id LIMIT 1`).Scan(&album); err != nil || len(songs) < 2 {
		t.Skipf("hacen falta 2 canciones y un álbum: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT id FROM artists ORDER BY id LIMIT 1`).Scan(&artist); err != nil {
		t.Skipf("hace falta un artista: %v", err)
	}

	// check compara la tabla con el agregado real, tipo por tipo.
	check := func(step string, userID uuid.UUID) {
		t.Helper()
		var mismatches int
		err := db.QueryRowContext(ctx, `
			WITH real AS (
				SELECT CASE WHEN song_id IS NOT NULL THEN 'song' WHEN album_id IS NOT NULL THEN 'album' ELSE 'artist' END AS target_type,
				       count(*) AS n, sum((score * 2)::bigint) AS halves, count(*) FILTER (WHERE score = 5) AS five
				FROM ratings WHERE user_id = $1 GROUP BY 1
			)
			SELECT count(*) FROM (
				SELECT target_type, n, halves, five FROM real
				EXCEPT
				SELECT target_type, ratings_count, score_halves, five_star_count FROM user_rating_stats
				WHERE user_id = $1 AND ratings_count > 0
			) d`, userID).Scan(&mismatches)
		if err != nil {
			t.Fatal(err)
		}
		var extra int
		_ = db.QueryRowContext(ctx, `
			SELECT count(*) FROM user_rating_stats s
			WHERE s.user_id = $1 AND s.ratings_count <> (
				SELECT count(*) FROM ratings r WHERE r.user_id = s.user_id AND
				  CASE WHEN r.song_id IS NOT NULL THEN 'song' WHEN r.album_id IS NOT NULL THEN 'album' ELSE 'artist' END = s.target_type)`,
			userID).Scan(&extra)
		if mismatches != 0 || extra != 0 {
			t.Errorf("%s: los contadores no cuadran con ratings (%d, %d)", step, mismatches, extra)
		}
	}
	profile := func() sqlc.GetPublicProfileRow {
		t.Helper()
		p, err := q.GetPublicProfile(ctx, sqlc.GetPublicProfileParams{ID: u.ID})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	// Sin votos: todo en 0.
	if p := profile(); p.SongRatings+p.AlbumRatings+p.ArtistRatings != 0 || p.SongHalves != 0 {
		t.Errorf("sin votos: %+v", p)
	}

	mustExec := func(query string, args ...any) {
		t.Helper()
		exec(t, db, query, args...)
	}
	if _, err := q.UpsertSongRating(ctx, sqlc.UpsertSongRatingParams{UserID: u.ID, SongID: songs[0], Score: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertSongRating(ctx, sqlc.UpsertSongRatingParams{UserID: u.ID, SongID: songs[1], Score: 2.5}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertAlbumRating(ctx, sqlc.UpsertAlbumRatingParams{UserID: u.ID, AlbumID: album, Score: 4}); err != nil {
		t.Fatal(err)
	}
	mustExec(`INSERT INTO ratings (user_id, artist_id, score) VALUES ($1, $2, 5.0)`, u.ID, artist)
	mustExec(`INSERT INTO ratings (user_id, song_id, score) VALUES ($1, $2, 5.0)`, other.ID, songs[0])
	check("tras insertar", u.ID)
	p := profile()
	if p.SongRatings != 2 || p.SongHalves != 15 || p.SongFiveStar != 1 ||
		p.AlbumRatings != 1 || p.AlbumHalves != 8 || p.AlbumFiveStar != 0 ||
		p.ArtistRatings != 1 || p.ArtistHalves != 10 || p.ArtistFiveStar != 1 {
		t.Errorf("perfil tras insertar: %+v", p)
	}

	// Repetir el mismo puntaje no cambia nada; cambiarlo mueve el 5 estrellas.
	if _, err := q.UpsertSongRating(ctx, sqlc.UpsertSongRatingParams{UserID: u.ID, SongID: songs[0], Score: 5}); err != nil {
		t.Fatal(err)
	}
	check("mismo puntaje", u.ID)
	if _, err := q.UpsertSongRating(ctx, sqlc.UpsertSongRatingParams{UserID: u.ID, SongID: songs[0], Score: 3.5}); err != nil {
		t.Fatal(err)
	}
	check("cambio de puntaje", u.ID)
	if p := profile(); p.SongRatings != 2 || p.SongHalves != 12 || p.SongFiveStar != 0 {
		t.Errorf("tras cambiar el puntaje: %+v", p)
	}

	// Borrar un voto.
	mustExec(`DELETE FROM ratings WHERE user_id = $1 AND album_id = $2`, u.ID, album)
	check("tras borrar", u.ID)
	if p := profile(); p.AlbumRatings != 0 || p.AlbumHalves != 0 {
		t.Errorf("tras borrar el álbum: %+v", p)
	}

	// Eliminar al usuario: la cascada no falla y no quedan filas suyas; las
	// de otra persona siguen intactas.
	n, err := q.DeleteUser(ctx, u.ID)
	if err != nil || n != 1 {
		t.Fatalf("DeleteUser: %d, %v", n, err)
	}
	var left int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM user_rating_stats WHERE user_id = $1`, u.ID).Scan(&left)
	if left != 0 {
		t.Errorf("quedaron %d filas del usuario eliminado", left)
	}
	check("otra persona", other.ID)
	if _, err := q.GetPublicProfile(ctx, sqlc.GetPublicProfileParams{ID: u.ID}); err != sql.ErrNoRows {
		t.Errorf("perfil del eliminado: %v", err)
	}
}
