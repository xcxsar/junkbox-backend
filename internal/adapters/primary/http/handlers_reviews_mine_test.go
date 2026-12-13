package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// mineStore es un ReviewStore mínimo con una reseña del usuario sobre la
// canción 7 (REV-02).
type mineStore struct {
	owner, id uuid.UUID
	dup       bool // CreateReview responde unique_violation
}

func (s *mineStore) CreateReview(context.Context, sqlc.CreateReviewParams) (uuid.UUID, error) {
	if s.dup {
		return uuid.Nil, uniqueErr{}
	}
	return uuid.New(), nil
}
func (s *mineStore) GetReviewByID(_ context.Context, arg sqlc.GetReviewByIDParams) (sqlc.GetReviewByIDRow, error) {
	if arg.ID != s.id {
		return sqlc.GetReviewByIDRow{}, sql.ErrNoRows
	}
	return sqlc.GetReviewByIDRow{ID: s.id, UserID: s.owner, SongID: sql.NullInt32{Int32: 7, Valid: true}, Content: "la mía", AuthorUsername: "yo"}, nil
}
func (s *mineStore) GetUserReviewIDByTarget(_ context.Context, arg sqlc.GetUserReviewIDByTargetParams) (uuid.UUID, error) {
	if arg.UserID == s.owner && arg.SongID.Int32 == 7 {
		return s.id, nil
	}
	return uuid.Nil, sql.ErrNoRows
}
func (s *mineStore) GetReviewOwner(context.Context, uuid.UUID) (uuid.UUID, error) {
	return s.owner, nil
}
func (s *mineStore) ListReviewsByTarget(context.Context, sqlc.ListReviewsByTargetParams) ([]sqlc.ListReviewsByTargetRow, error) {
	return nil, nil
}
func (s *mineStore) CountReviewsByTarget(context.Context, sqlc.CountReviewsByTargetParams) (int64, error) {
	return 0, nil
}
func (s *mineStore) UpdateReview(context.Context, sqlc.UpdateReviewParams) (int64, error) {
	return 1, nil
}
func (s *mineStore) DeleteReview(context.Context, uuid.UUID) (int64, error) { return 1, nil }
func (s *mineStore) GetSongDuration(context.Context, int32) (sql.NullInt32, error) {
	return sql.NullInt32{Int32: 200000, Valid: true}, nil
}
func (s *mineStore) GetReviewSong(context.Context, uuid.UUID) (sqlc.GetReviewSongRow, error) {
	return sqlc.GetReviewSongRow{SongID: sql.NullInt32{Int32: 7, Valid: true}, DurationMs: sql.NullInt32{Int32: 200000, Valid: true}}, nil
}

// songResolver resuelve canciones con id numérico; el resto es 404 o 400.
type songResolver struct{}

func (songResolver) ResolveTarget(_ context.Context, targetType, id string) (domain.Target, error) {
	if targetType != domain.TargetSong {
		return domain.Target{}, domain.NewValidationError("target_type inválido")
	}
	if id != "7" {
		return domain.Target{}, domain.ErrNotFound
	}
	return domain.Target{Type: targetType, SongID: 7}, nil
}

func TestMiResenaHTTP(t *testing.T) {
	owner := uuid.New()
	store := &mineStore{owner: owner, id: uuid.New()}
	svc := services.NewReviewService(store, songResolver{}, nil)
	h := NewRouter(RouterOptions{Auth: &AuthHandler{}, Reviews: NewReviewHandler(svc), JWT: staticJWT{userID: owner}})

	if rec := spotifyRequest(h, http.MethodGet, "/api/v1/reviews/my?target_type=song&target_id=7", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin Bearer: %d", rec.Code)
	}
	// /reviews/my llega a su handler, no a /reviews/{id} (que daría 400).
	rec := spotifyRequest(h, http.MethodGet, "/api/v1/reviews/my?target_type=song&target_id=7", "valid")
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != http.StatusOK || got["id"] != store.id.String() || got["content"] != "la mía" {
		t.Fatalf("mi reseña: %d %s", rec.Code, rec.Body)
	}

	cases := []struct {
		query string
		code  int
		msg   string
	}{
		{"target_type=song&target_id=8", http.StatusNotFound, "no encontrado"},
		{"target_type=playlist&target_id=7", http.StatusBadRequest, "target_type inválido"},
	}
	for _, c := range cases {
		rec := spotifyRequest(h, http.MethodGet, "/api/v1/reviews/my?"+c.query, "valid")
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.msg) {
			t.Errorf("%s: %d %s", c.query, rec.Code, rec.Body)
		}
	}

	// Otro usuario no ve la mía: 404 con su propio mensaje.
	other := NewRouter(RouterOptions{Auth: &AuthHandler{}, Reviews: NewReviewHandler(svc), JWT: staticJWT{userID: uuid.New()}})
	rec = spotifyRequest(other, http.MethodGet, "/api/v1/reviews/my?target_type=song&target_id=7", "valid")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "no has publicado una reseña de este objetivo") {
		t.Errorf("sin reseña propia: %d %s", rec.Code, rec.Body)
	}

	// El 409 de publicar trae el id de la existente.
	store.dup = true
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reviews", strings.NewReader(`{"target_type":"song","target_id":"7","content":"otra reseña"}`))
	req.Header.Set("Authorization", "Bearer valid")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var conflict map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &conflict)
	if rec.Code != http.StatusConflict || conflict["review_id"] != store.id.String() || !strings.Contains(conflict["error"], "edítala con PUT") {
		t.Errorf("409: %d %s", rec.Code, rec.Body)
	}
}

// REV-03: el fragmento viaja en el JSON de POST y PUT y sus errores son 400
// con mensaje en español.
func TestFragmentoDeResenaHTTP(t *testing.T) {
	owner := uuid.New()
	store := &mineStore{owner: owner, id: uuid.New()}
	svc := services.NewReviewService(store, songResolver{}, nil)
	h := NewRouter(RouterOptions{Auth: &AuthHandler{}, Reviews: NewReviewHandler(svc), JWT: staticJWT{userID: owner}})

	send := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer valid")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	put := "/api/v1/reviews/" + store.id.String()
	cases := []struct {
		name, method, path, body string
		code                     int
		msg                      string
	}{
		{"PUT válido", http.MethodPut, put, `{"content":"la mía","snippet_start_ms":1000,"snippet_duration_ms":30000}`, 200, ""},
		{"PUT con null", http.MethodPut, put, `{"content":"la mía","snippet_start_ms":null,"snippet_duration_ms":null}`, 200, ""},
		{"PUT muy corto", http.MethodPut, put, `{"content":"la mía","snippet_start_ms":0,"snippet_duration_ms":3000}`, 400, "el fragmento debe durar entre 5 y 30 segundos"},
		{"PUT se pasa del final", http.MethodPut, put, `{"content":"la mía","snippet_start_ms":190000,"snippet_duration_ms":30000}`, 400, "el fragmento termina después del final de la canción"},
		{"POST solo uno", http.MethodPost, "/api/v1/reviews", `{"target_type":"song","target_id":"7","content":"otra reseña","snippet_start_ms":0}`, 400, "snippet_start_ms y snippet_duration_ms deben enviarse juntos"},
		{"no entero", http.MethodPut, put, `{"content":"la mía","snippet_start_ms":1.5,"snippet_duration_ms":10000}`, 400, "solicitud inválida"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := send(c.method, c.path, c.body)
			if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.msg) {
				t.Errorf("%d %s", rec.Code, rec.Body)
			}
		})
	}
}
