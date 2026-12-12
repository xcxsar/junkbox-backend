package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// USER-05: eliminación de la cuenta contra PostgreSQL (se omite sin
// TEST_DATABASE_URL). A se elimina; B y C son otras personas.
func TestDeleteAccountContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	a, b, c := newProfileTestUser(t, db), newProfileTestUser(t, db), newProfileTestUser(t, db)

	var song int32
	if err := db.QueryRowContext(ctx, `SELECT id FROM song_metadata ORDER BY id LIMIT 1`).Scan(&song); err != nil {
		t.Skipf("hace falta una canción: %v", err)
	}
	var count0 int32
	var sum0 float64
	if err := db.QueryRowContext(ctx, `SELECT ratings_count, ratings_sum FROM song_metadata WHERE id = $1`, song).Scan(&count0, &sum0); err != nil {
		t.Fatal(err)
	}

	// Calificaciones: el promedio debe quedar solo con la de B.
	exec(t, db, `INSERT INTO ratings (user_id, song_id, score) VALUES ($1, $3, 4.0), ($2, $3, 2.0)`, a.ID, b.ID, song)

	// Reseña de A, con Me gusta de B y comentario de C: se va entera.
	var reviewA, reviewB uuid.UUID
	_ = db.QueryRowContext(ctx, `INSERT INTO reviews (user_id, song_id, content) VALUES ($1, $2, 'Reseña de A') RETURNING id`, a.ID, song).Scan(&reviewA)
	_ = db.QueryRowContext(ctx, `INSERT INTO reviews (user_id, song_id, content) VALUES ($1, $2, 'Reseña de B') RETURNING id`, b.ID, song).Scan(&reviewB)
	exec(t, db, `INSERT INTO review_likes (review_id, user_id) VALUES ($1, $2)`, reviewA, b.ID)
	exec(t, db, `INSERT INTO review_comments (review_id, user_id, content) VALUES ($1, $2, 'C en la reseña de A')`, reviewA, c.ID)

	// En la reseña de B: Me gusta y guardado de A, y cuatro hilos.
	exec(t, db, `INSERT INTO review_likes (review_id, user_id) VALUES ($1, $2)`, reviewB, a.ID)
	exec(t, db, `INSERT INTO review_saves (review_id, user_id) VALUES ($1, $2)`, reviewB, a.ID)
	comment := func(user uuid.UUID, parent *uuid.UUID, content string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := db.QueryRowContext(ctx, `INSERT INTO review_comments (review_id, user_id, parent_id, content) VALUES ($1, $2, $3, $4) RETURNING id`, reviewB, user, parent, content).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// 1. Raíz de A con respuesta de C → queda eliminado y sin autor.
	keptRoot := comment(a.ID, nil, "Raíz de A")
	replyC := comment(c.ID, &keptRoot, "C responde a A")
	// 2. Raíz de A con solo su propia respuesta → se borra.
	ownRoot := comment(a.ID, nil, "Otra raíz de A")
	comment(a.ID, &ownRoot, "A se responde")
	// 3. Raíz de C con respuesta de A → la respuesta se borra; el raíz queda.
	rootC := comment(c.ID, nil, "Raíz de C")
	comment(a.ID, &rootC, "A responde a C")
	// 4. Raíz de B ya eliminado cuya única respuesta es de A → se borra.
	emptyRoot := comment(b.ID, nil, "Raíz de B")
	comment(a.ID, &emptyRoot, "A responde a B")
	exec(t, db, `UPDATE review_comments SET content = NULL, deleted_at = NOW() WHERE id = $1`, emptyRoot)

	// Seguimientos en los dos sentidos, sesión, vínculo con Spotify y correos.
	exec(t, db, `INSERT INTO follows (follower_id, followee_id) VALUES ($1, $2), ($2, $1)`, a.ID, b.ID)
	exec(t, db, `INSERT INTO refresh_tokens (user_id, token_hash, family_id, expires_at) VALUES ($1, $2, gen_random_uuid(), NOW() + interval '1 day')`,
		a.ID, strings.Repeat("a", 32)+strings.ReplaceAll(a.ID.String(), "-", "")[:32])
	exec(t, db, `INSERT INTO spotify_links (user_id, spotify_user_id, scopes, access_token_enc, refresh_token_enc, expires_at) VALUES ($1, $2, 's', 'x', 'y', NOW())`, a.ID, "sp-"+a.ID.String())
	newEmail := "nuevo-" + a.Email
	exec(t, db, `INSERT INTO user_email_tokens (user_id, purpose, token_hash, expires_at, new_email) VALUES ($1, 'email_change', $2, NOW() + interval '1 hour', $3)`,
		a.ID, strings.Repeat("b", 32)+strings.ReplaceAll(a.ID.String(), "-", "")[:32], newEmail)
	exec(t, db, `INSERT INTO email_outbox (to_address, subject, text_body, html_body) VALUES ($1, 'pendiente', 't', 'h'), ($2, 'cambio', 't', 'h'), ($3, 'de B', 't', 'h')`,
		strings.ToUpper(a.Email), newEmail, b.Email)
	exec(t, db, `INSERT INTO email_outbox (to_address, subject, text_body, html_body, sent_at) VALUES ($1, 'enviado', 't', 'h', NOW())`, a.Email)
	t.Cleanup(func() {
		exec(t, db, `DELETE FROM email_outbox WHERE to_address IN ($1, $2, $3, $4)`, a.Email, strings.ToUpper(a.Email), newEmail, b.Email)
	})

	var countB0 struct{ likes, saves, comments int }
	_ = db.QueryRowContext(ctx, `SELECT likes_count, saves_count, comments_count FROM reviews WHERE id = $1`, reviewB).Scan(&countB0.likes, &countB0.saves, &countB0.comments)
	if countB0 != (struct{ likes, saves, comments int }{1, 1, 7}) {
		t.Fatalf("contadores de partida de la reseña de B: %+v", countB0)
	}

	tx := NewAccountTx(db)
	var notified sqlc.User
	var linked bool
	err := tx.DeleteAccount(ctx, a.ID, func(u sqlc.User, spotifyLinked bool) (domain.Email, error) {
		notified, linked = u, spotifyLinked
		return domain.Email{To: u.Email, Subject: "Tu cuenta fue eliminada", Text: "t", HTML: "h"}, nil
	})
	if err != nil {
		t.Fatalf("DeleteAccount: %v", err)
	}
	if notified.ID != a.ID || notified.Email != a.Email || !linked {
		t.Errorf("notify recibió %+v, spotifyLinked=%v", notified, linked)
	}

	// El usuario y todo lo suyo desaparecen.
	if _, err := q.GetUserByID(ctx, a.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("el usuario debía borrarse: %v", err)
	}
	if _, err := q.GetUserAccessState(ctx, a.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("el middleware debía dejar de encontrarlo: %v", err)
	}
	for table, query := range map[string]string{
		"ratings":        `SELECT count(*) FROM ratings WHERE user_id = $1`,
		"reviews":        `SELECT count(*) FROM reviews WHERE user_id = $1`,
		"review_likes":   `SELECT count(*) FROM review_likes WHERE user_id = $1`,
		"review_saves":   `SELECT count(*) FROM review_saves WHERE user_id = $1`,
		"comentarios":    `SELECT count(*) FROM review_comments WHERE user_id = $1`,
		"follows":        `SELECT count(*) FROM follows WHERE follower_id = $1 OR followee_id = $1`,
		"refresh_tokens": `SELECT count(*) FROM refresh_tokens WHERE user_id = $1`,
		"spotify_links":  `SELECT count(*) FROM spotify_links WHERE user_id = $1`,
		"email_tokens":   `SELECT count(*) FROM user_email_tokens WHERE user_id = $1`,
	} {
		var n int
		if err := db.QueryRowContext(ctx, query, a.ID).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: quedan %d filas (%v)", table, n, err)
		}
	}

	// Promedio recalculado: solo queda la calificación de B.
	var count int32
	var sum float64
	var avg sql.NullFloat64
	_ = db.QueryRowContext(ctx, `SELECT ratings_count, ratings_sum, avg_rating FROM song_metadata WHERE id = $1`, song).Scan(&count, &sum, &avg)
	if count != count0+1 || sum != sum0+2 {
		t.Errorf("estadísticas de la canción: count %d sum %v; esperaba %d y %v", count, sum, count0+1, sum0+2)
	}

	// Reseña de B: sin el Me gusta ni el guardado de A. Comentarios
	// visibles: la respuesta de C (hilo 1) y el raíz de C (hilo 3).
	var after struct{ likes, saves, comments int }
	_ = db.QueryRowContext(ctx, `SELECT likes_count, saves_count, comments_count FROM reviews WHERE id = $1`, reviewB).Scan(&after.likes, &after.saves, &after.comments)
	if after != (struct{ likes, saves, comments int }{0, 0, 2}) {
		t.Errorf("contadores de la reseña de B: %+v", after)
	}
	roots, err := q.ListRootComments(ctx, sqlc.ListRootCommentsParams{ReviewID: reviewB, MaxResults: 10})
	if err != nil || len(roots) != 2 {
		t.Fatalf("raíces de la reseña de B: %+v, %v", roots, err)
	}
	if roots[0].ID != keptRoot || roots[0].UserID != nil || !roots[0].DeletedAt.Valid || roots[0].Content.Valid || roots[0].AuthorUsername.Valid {
		t.Errorf("el raíz de A con respuestas debía quedar eliminado y sin autor: %+v", roots[0])
	}
	if roots[1].ID != rootC || roots[1].UserID == nil || *roots[1].UserID != c.ID {
		t.Errorf("el raíz de C debía quedar intacto: %+v", roots[1])
	}
	replies, _ := q.ListReplies(ctx, sqlc.ListRepliesParams{ParentID: &keptRoot, MaxResults: 10})
	if len(replies) != 1 || replies[0].ID != replyC {
		t.Errorf("la respuesta de C debía conservarse: %+v", replies)
	}
	if replies, _ := q.ListReplies(ctx, sqlc.ListRepliesParams{ParentID: &rootC, MaxResults: 10}); len(replies) != 0 {
		t.Errorf("la respuesta de A al raíz de C debía borrarse: %+v", replies)
	}
	var n int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM review_comments WHERE id IN ($1, $2)`, ownRoot, emptyRoot).Scan(&n)
	if n != 0 {
		t.Errorf("quedan %d raíces que debían borrarse", n)
	}
	// Un raíz sin autor solo puede ser un raíz eliminado.
	if _, err := db.ExecContext(ctx, `UPDATE review_comments SET content = 'revive', deleted_at = NULL WHERE id = $1`, keptRoot); err == nil {
		t.Error("el CHECK debía impedir un comentario visible sin autor")
	}

	// Correos: los pendientes a su dirección (sin importar mayúsculas) y a
	// la del cambio pendiente se van; quedan el ya enviado, el de B y el
	// aviso nuevo.
	rows, err := db.QueryContext(ctx, `SELECT to_address, subject FROM email_outbox WHERE to_address IN ($1, $2, $3, $4) ORDER BY created_at, subject`, a.Email, strings.ToUpper(a.Email), newEmail, b.Email)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var to, subject string
		_ = rows.Scan(&to, &subject)
		got = append(got, subject)
	}
	_ = rows.Close()
	if strings.Join(got, "|") != "de B|enviado|Tu cuenta fue eliminada" {
		t.Errorf("outbox = %v", got)
	}

	// Correo y username quedan libres.
	exec(t, db, `INSERT INTO users (id, username, email, hashed_password, display_name, avatar_url) VALUES ($1, $2, $3, 'x', 'De nuevo', 'https://x.mx/a.png')`, uuid.New(), a.Username, a.Email)
	exec(t, db, `DELETE FROM users WHERE username = $1`, a.Username)

	// Eliminarla otra vez: ya no existe.
	if err := tx.DeleteAccount(ctx, a.ID, func(sqlc.User, bool) (domain.Email, error) { return domain.Email{}, nil }); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("segunda eliminación: %v, esperaba ErrNotFound", err)
	}
}
