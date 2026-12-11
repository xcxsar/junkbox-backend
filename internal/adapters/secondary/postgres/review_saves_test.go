package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// REV-01 contra PostgreSQL: guardados idempotentes y en cascada, saves_count
// interno, peso en popularity_score, saved_by_me en las consultas de
// reseñas, el listado con su cursor y que Me gusta, guardados y comentarios
// ya no cambian updated_at.
func TestGuardadosContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)

	var songID int32
	if err := db.QueryRowContext(ctx, `SELECT id FROM song_metadata ORDER BY id LIMIT 1`).Scan(&songID); err != nil {
		t.Skipf("sin canciones en el catálogo: %v", err)
	}
	viewer := newProfileTestUser(t, db)
	other := newProfileTestUser(t, db)
	// Tres autores con una reseña cada uno sobre la misma canción.
	reviews := make([]uuid.UUID, 3)
	for i := range reviews {
		author := newProfileTestUser(t, db)
		id, err := q.CreateReview(ctx, sqlc.CreateReviewParams{UserID: author.ID, SongID: sql.NullInt32{Int32: songID, Valid: true}, Content: "Reseña de prueba REV-01"})
		if err != nil {
			t.Fatal(err)
		}
		reviews[i] = id
	}
	a, b, c := reviews[0], reviews[1], reviews[2]
	exec(t, db, `UPDATE reviews SET updated_at = created_at - interval '1 day' WHERE id = ANY($1)`, uuidArray(reviews))

	state := func(id uuid.UUID) (saves, popularity int32, updated time.Time) {
		t.Helper()
		if err := db.QueryRowContext(ctx, `SELECT saves_count, popularity_score, updated_at FROM reviews WHERE id = $1`, id).Scan(&saves, &popularity, &updated); err != nil {
			t.Fatal(err)
		}
		return
	}
	_, _, before := state(a)
	_, _, beforeB := state(b)
	_, _, beforeC := state(c)

	// a: 1 guardado (3); b: 1 Me gusta (2); c: 1 comentario (4).
	for range 2 {
		if err := q.SaveReview(ctx, sqlc.SaveReviewParams{ReviewID: a, UserID: viewer.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.LikeReview(ctx, sqlc.LikeReviewParams{ReviewID: b, UserID: viewer.ID}); err != nil {
		t.Fatal(err)
	}
	exec(t, db, `INSERT INTO review_comments (review_id, user_id, content) VALUES ($1, $2, 'Comentario')`, c, viewer.ID)

	if saves, pop, updated := state(a); saves != 1 || pop != 3 || !updated.Equal(before) {
		t.Errorf("a: guardado idempotente, peso 3 y sin tocar updated_at: saves=%d pop=%d updated=%v (antes %v)", saves, pop, updated, before)
	}
	if _, pop, updated := state(b); pop != 2 || !updated.Equal(beforeB) {
		t.Errorf("b: Me gusta pesa 2 y no toca updated_at: pop=%d updated=%v", pop, updated)
	}
	if _, pop, updated := state(c); pop != 4 || !updated.Equal(beforeC) {
		t.Errorf("c: comentario pesa 4 y no toca updated_at: pop=%d updated=%v", pop, updated)
	}
	// Editar la reseña sí cambia updated_at.
	if _, err := q.UpdateReview(ctx, sqlc.UpdateReviewParams{ID: a, Content: "Reseña editada REV-01"}); err != nil {
		t.Fatal(err)
	}
	if _, _, updated := state(a); !updated.After(before) {
		t.Errorf("editar debe cambiar updated_at: %v", updated)
	}

	// saved_by_me es de quien pide.
	for _, tc := range []struct {
		viewer uuid.UUID
		want   bool
	}{{viewer.ID, true}, {other.ID, false}} {
		row, err := q.GetReviewByID(ctx, sqlc.GetReviewByIDParams{ID: a, ViewerID: tc.viewer})
		if err != nil || row.SavedByMe != tc.want {
			t.Errorf("GetReviewByID saved_by_me = %v, esperaba %v (%v)", row.SavedByMe, tc.want, err)
		}
	}
	list, err := q.ListReviewsByTarget(ctx, sqlc.ListReviewsByTargetParams{ViewerID: viewer.ID, SongID: sql.NullInt32{Int32: songID, Valid: true}, MaxResults: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list {
		if (r.ID == a) != r.SavedByMe && (r.ID == a || r.ID == b || r.ID == c) {
			t.Errorf("ListReviewsByTarget: %s saved_by_me=%v", r.ID, r.SavedByMe)
		}
	}

	// "Para ti": dentro del día, c (4) > a (3) > b (2).
	feed := services.NewFeedService(q, nil, "")
	var order []uuid.UUID
	for cursor := ""; ; {
		page, err := feed.Feed(ctx, other.ID, "popular", "UTC", cursor, 50)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range page.Reviews {
			if r.ID == a || r.ID == b || r.ID == c {
				order = append(order, r.ID)
				if r.SavedByMe {
					t.Errorf("feed de otro usuario: saved_by_me debe ser false")
				}
			}
		}
		if page.NextCursor == nil || len(order) == 3 {
			break
		}
		cursor = *page.NextCursor
	}
	if len(order) != 3 || order[0] != c || order[1] != a || order[2] != b {
		t.Errorf("orden del feed: %v; esperaba c, a, b", order)
	}

	// Listado de guardados: del más reciente al más antiguo, con cursor.
	if err := q.SaveReview(ctx, sqlc.SaveReviewParams{ReviewID: b, UserID: viewer.ID}); err != nil {
		t.Fatal(err)
	}
	exec(t, db, `UPDATE review_saves SET created_at = NOW() - interval '1 hour' WHERE review_id = $1 AND user_id = $2`, a, viewer.ID)
	page, err := feed.Saved(ctx, viewer.ID, "", 1)
	if err != nil || len(page.Reviews) != 1 || page.Reviews[0].ID != b || !page.Reviews[0].SavedByMe || page.Reviews[0].SavedAt == nil || page.NextCursor == nil {
		t.Fatalf("primera página: %+v %v", page, err)
	}
	if !page.Reviews[0].LikedByMe {
		t.Error("el listado conserva liked_by_me")
	}
	page, err = feed.Saved(ctx, viewer.ID, *page.NextCursor, 1)
	if err != nil || len(page.Reviews) != 1 || page.Reviews[0].ID != a {
		t.Fatalf("segunda página: %+v %v", page, err)
	}
	if empty, _ := feed.Saved(ctx, other.ID, "", 0); len(empty.Reviews) != 0 {
		t.Errorf("los guardados son de cada usuario: %+v", empty.Reviews)
	}

	// Quitar es idempotente y resta del contador.
	for range 2 {
		if err := q.UnsaveReview(ctx, sqlc.UnsaveReviewParams{ReviewID: a, UserID: viewer.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if saves, pop, _ := state(a); saves != 0 || pop != 0 {
		t.Errorf("tras quitar: saves=%d pop=%d", saves, pop)
	}

	// Cascada: borrar la reseña o el usuario borra el guardado.
	exec(t, db, `DELETE FROM reviews WHERE id = $1`, b)
	var n int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM review_saves WHERE review_id = $1`, b).Scan(&n)
	if n != 0 {
		t.Error("borrar la reseña debe borrar sus guardados")
	}
	if err := q.SaveReview(ctx, sqlc.SaveReviewParams{ReviewID: c, UserID: other.ID}); err != nil {
		t.Fatal(err)
	}
	exec(t, db, `DELETE FROM users WHERE id = $1`, other.ID)
	if saves, _, _ := state(c); saves != 0 {
		t.Errorf("borrar al usuario debe restar su guardado: %d", saves)
	}
	if err := q.SaveReview(ctx, sqlc.SaveReviewParams{ReviewID: uuid.New(), UserID: viewer.ID}); !isForeignKeyViolation(err) {
		t.Errorf("guardar una reseña inexistente debe violar la FK: %v", err)
	}
}

func uuidArray(ids []uuid.UUID) any {
	out := "{"
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id.String()
	}
	return out + "}"
}

func isForeignKeyViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23503"
}
