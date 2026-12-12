package postgres

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// PROF-02: historial de calificaciones contra PostgreSQL (se omite sin
// TEST_DATABASE_URL).
func TestUserRatingsContraPostgres(t *testing.T) {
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
	var album uuid.UUID
	if err := db.QueryRowContext(ctx, `SELECT id FROM albums ORDER BY id LIMIT 1`).Scan(&album); err != nil || len(songs) < 2 {
		t.Skipf("hacen falta 2 canciones y un álbum: %v", err)
	}

	upsertSong := func(song int32, score float64) sqlc.UpsertSongRatingRow {
		t.Helper()
		r, err := q.UpsertSongRating(ctx, sqlc.UpsertSongRatingParams{UserID: u.ID, SongID: song, Score: score})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// Tres votos con updated_at distinto (se fija a mano para no depender
	// del reloj): canción A (el más viejo), álbum y canción B. El trigger
	// solo salta si cambia score, así que el UPDATE de updated_at se queda.
	a := upsertSong(songs[0], 3.0)
	alb, err := q.UpsertAlbumRating(ctx, sqlc.UpsertAlbumRatingParams{UserID: u.ID, AlbumID: album, Score: 4.0})
	if err != nil {
		t.Fatal(err)
	}
	b := upsertSong(songs[1], 5.0)
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for i, id := range []uuid.UUID{a.ID, alb.ID, b.ID} {
		exec(t, db, `UPDATE ratings SET updated_at = $2 WHERE id = $1`, id, base.Add(time.Duration(i)*time.Hour))
	}
	// Reseña del álbum: debe salir como review_id.
	var review uuid.UUID
	if err := db.QueryRowContext(ctx, `INSERT INTO reviews (user_id, album_id, content) VALUES ($1, $2, 'Reseña del álbum') RETURNING id`, u.ID, album).Scan(&review); err != nil {
		t.Fatal(err)
	}
	// Otra persona: no debe salir, ni su reseña contar como review_id.
	exec(t, db, `INSERT INTO ratings (user_id, song_id, score) VALUES ($1, $2, 1.0)`, other.ID, songs[0])
	exec(t, db, `INSERT INTO reviews (user_id, song_id, content) VALUES ($1, $2, 'Reseña ajena')`, other.ID, songs[0])

	list := func(filter string, cursor *sqlc.ListUserRatingsRow, limit int32) []sqlc.ListUserRatingsRow {
		t.Helper()
		arg := sqlc.ListUserRatingsParams{UserID: u.ID, TargetType: sql.NullString{String: filter, Valid: filter != ""}, MaxResults: limit}
		if cursor != nil {
			arg.CursorID, arg.CursorUpdatedAt = &cursor.ID, sql.NullTime{Time: cursor.UpdatedAt, Valid: true}
		}
		got, err := q.ListUserRatings(ctx, arg)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	ids := func(rs []sqlc.ListUserRatingsRow) []uuid.UUID {
		out := make([]uuid.UUID, len(rs))
		for i, r := range rs {
			out[i] = r.ID
		}
		return out
	}
	same := func(got []uuid.UUID, want ...uuid.UUID) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	all := list("", nil, 10)
	if !same(ids(all), b.ID, alb.ID, a.ID) {
		t.Fatalf("orden por último voto: %v", ids(all))
	}
	if all[1].ReviewID == nil || *all[1].ReviewID != review || all[0].ReviewID != nil || all[2].ReviewID != nil || all[0].Score != 5 {
		t.Errorf("review_id y score: %+v", all)
	}

	// Repetir el mismo puntaje no cambia updated_at ni el orden.
	before := all[2].UpdatedAt
	if again := upsertSong(songs[0], 3.0); !again.UpdatedAt.Equal(before) || again.Inserted {
		t.Errorf("mismo voto: updated_at %v → %v (inserted=%v)", before, again.UpdatedAt, again.Inserted)
	}
	if !same(ids(list("", nil, 10)), b.ID, alb.ID, a.ID) {
		t.Error("el mismo voto no debía reordenar")
	}
	// Cambiar el puntaje lo sube al principio.
	if changed := upsertSong(songs[0], 2.5); !changed.UpdatedAt.After(before) {
		t.Errorf("cambio de puntaje: updated_at no avanzó")
	}
	all = list("", nil, 10)
	if !same(ids(all), a.ID, b.ID, alb.ID) || all[0].Score != 2.5 {
		t.Errorf("tras cambiar el puntaje: %v", ids(all))
	}

	// Cursor, filtro y total.
	first := list("", nil, 2)
	if rest := list("", &first[1], 2); !same(ids(rest), alb.ID) {
		t.Errorf("segunda página: %v", ids(rest))
	}
	if !same(ids(list("song", nil, 10)), a.ID, b.ID) || !same(ids(list("album", nil, 10)), alb.ID) || len(list("artist", nil, 10)) != 0 {
		t.Error("filtros")
	}
	count := func(filter string) int64 {
		n, _ := q.CountUserRatings(ctx, sqlc.CountUserRatingsParams{UserID: u.ID, TargetType: sql.NullString{String: filter, Valid: filter != ""}})
		return n
	}
	if count("") != 3 || count("song") != 2 || count("album") != 1 || count("artist") != 0 {
		t.Errorf("totales: %d %d %d %d", count(""), count("song"), count("album"), count("artist"))
	}
}
