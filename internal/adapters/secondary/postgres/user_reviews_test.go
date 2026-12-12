package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// PROF-01: reseñas de un usuario contra PostgreSQL (se omite sin
// TEST_DATABASE_URL).
func TestUserReviewsContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	author, viewer := newProfileTestUser(t, db), newProfileTestUser(t, db)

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

	// Tres reseñas con fechas distintas: canción (la más vieja), álbum y
	// canción (la más nueva). La segunda canción tiene calificación.
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	insert := func(col string, target any, at time.Time) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := db.QueryRowContext(ctx, `INSERT INTO reviews (user_id, `+col+`, content, created_at) VALUES ($1, $2, 'Reseña de prueba', $3) RETURNING id`, author.ID, target, at).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	oldest := insert("song_id", songs[0], base)
	middle := insert("album_id", album, base.Add(time.Hour))
	newest := insert("song_id", songs[1], base.Add(2*time.Hour))
	exec(t, db, `INSERT INTO ratings (user_id, song_id, score) VALUES ($1, $2, 4.5)`, author.ID, songs[1])
	exec(t, db, `INSERT INTO review_likes (review_id, user_id) VALUES ($1, $2)`, newest, viewer.ID)
	exec(t, db, `INSERT INTO follows (follower_id, followee_id) VALUES ($1, $2)`, viewer.ID, author.ID)
	// Una reseña de otra persona no debe salir.
	exec(t, db, `INSERT INTO reviews (user_id, song_id, content) VALUES ($1, $2, 'Reseña ajena')`, viewer.ID, songs[0])

	list := func(filter string, cursor *sqlc.ListUserReviewsRow, limit int32) []sqlc.ListUserReviewsRow {
		t.Helper()
		arg := sqlc.ListUserReviewsParams{ViewerID: viewer.ID, UserID: author.ID, TargetType: sql.NullString{String: filter, Valid: filter != ""}, MaxResults: limit}
		if cursor != nil {
			arg.CursorID, arg.CursorCreatedAt = &cursor.ID, sql.NullTime{Time: cursor.CreatedAt, Valid: true}
		}
		got, err := q.ListUserReviews(ctx, arg)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	count := func(filter string) int64 {
		n, err := q.CountUserReviews(ctx, sqlc.CountUserReviewsParams{UserID: author.ID, TargetType: sql.NullString{String: filter, Valid: filter != ""}})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	all := list("", nil, 10)
	if len(all) != 3 || all[0].ID != newest || all[1].ID != middle || all[2].ID != oldest {
		t.Fatalf("orden: %v", all)
	}
	if r := all[0]; !r.LikedByMe || r.SavedByMe || !r.FollowingAuthor || r.RatingScore == nil || *r.RatingScore != 4.5 || r.AuthorUsername != author.Username {
		t.Errorf("campos de la más nueva: %+v", r)
	}
	if all[1].LikedByMe || all[1].RatingScore != nil {
		t.Errorf("la del álbum no tiene Me gusta ni calificación: %+v", all[1])
	}
	// Paginación con cursor.
	first := list("", nil, 2)
	if rest := list("", &first[1], 2); len(rest) != 1 || rest[0].ID != oldest {
		t.Errorf("segunda página: %v", rest)
	}
	// Filtro y total.
	if songsOnly := list("song", nil, 10); len(songsOnly) != 2 || songsOnly[0].ID != newest || songsOnly[1].ID != oldest {
		t.Errorf("filtro song: %v", songsOnly)
	}
	if albums := list("album", nil, 10); len(albums) != 1 || albums[0].ID != middle {
		t.Errorf("filtro album: %v", albums)
	}
	if count("") != 3 || count("song") != 2 || count("album") != 1 || count("artist") != 0 {
		t.Errorf("totales: %d %d %d %d", count(""), count("song"), count("album"), count("artist"))
	}

	// ResolveUserID por UUID o username.
	if id, err := q.ResolveUserID(ctx, sqlc.ResolveUserIDParams{Username: author.Username}); err != nil || id != author.ID {
		t.Errorf("por username: %v, %v", id, err)
	}
	if id, err := q.ResolveUserID(ctx, sqlc.ResolveUserIDParams{ID: author.ID}); err != nil || id != author.ID {
		t.Errorf("por UUID: %v, %v", id, err)
	}
	if _, err := q.ResolveUserID(ctx, sqlc.ResolveUserIDParams{Username: "no_existe_prof01"}); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("inexistente: %v", err)
	}
}
