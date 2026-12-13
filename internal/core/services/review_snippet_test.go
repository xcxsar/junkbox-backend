package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

// REV-03: fragmento de la reseña.

const snippetSongID = 10924

// snippetSvc arma el servicio con una canción de 200 s.
func snippetSvc() (*ReviewService, *fakeReviews) {
	store := newFakeReviews()
	store.durations = map[int32]sql.NullInt32{snippetSongID: {Int32: 200000, Valid: true}}
	return NewReviewService(store, &fakeResolver{target: domain.Target{SongID: snippetSongID}}, nil), store
}

func snippetInput(start, duration *int32) ReviewInput {
	return ReviewInput{Content: "Una reseña con fragmento", SnippetStartMs: start, SnippetDurationMs: duration}
}

func i32(v int32) *int32 { return &v }

func wantValidation(t *testing.T, err error, msg string) {
	t.Helper()
	var validation *domain.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("esperaba ValidationError %q, obtuve %v", msg, err)
	}
	if validation.Msg != msg {
		t.Errorf("mensaje = %q, esperaba %q", validation.Msg, msg)
	}
}

func TestCreateReviewConFragmento(t *testing.T) {
	svc, store := snippetSvc()
	review, err := svc.Create(context.Background(), uuid.New(), domain.TargetSong, "10924", snippetInput(i32(80000), i32(30000)))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if review.SnippetStartMs == nil || *review.SnippetStartMs != 80000 || review.SnippetDurationMs == nil || *review.SnippetDurationMs != 30000 {
		t.Errorf("fragmento = %v, %v", review.SnippetStartMs, review.SnippetDurationMs)
	}
	for _, r := range store.rows {
		if !r.SnippetStartMs.Valid || r.SnippetStartMs.Int32 != 80000 || r.SnippetDurationMs.Int32 != 30000 {
			t.Errorf("guardado = %+v, %+v", r.SnippetStartMs, r.SnippetDurationMs)
		}
	}
}

func TestCreateReviewFragmentoEnLosLimites(t *testing.T) {
	cases := map[string][2]int32{
		"duración mínima":        {0, 5000},
		"duración máxima":        {0, 30000},
		"termina justo al final": {170000, 30000},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			svc, _ := snippetSvc()
			if _, err := svc.Create(context.Background(), uuid.New(), domain.TargetSong, "10924", snippetInput(i32(c[0]), i32(c[1]))); err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
		})
	}
}

func TestCreateReviewSinFragmentoSaleNull(t *testing.T) {
	svc, _ := snippetSvc()
	review, err := svc.Create(context.Background(), uuid.New(), domain.TargetSong, "10924", snippetInput(nil, nil))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	b, _ := json.Marshal(review)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"snippet_start_ms", "snippet_duration_ms"} {
		if v, ok := m[k]; !ok || v != nil {
			t.Errorf("%s debía salir como null: %s", k, b)
		}
	}
}

func TestCreateReviewFragmentoInvalido(t *testing.T) {
	cases := []struct {
		name            string
		start, duration *int32
		msg             string
	}{
		{"solo inicio", i32(0), nil, "snippet_start_ms y snippet_duration_ms deben enviarse juntos"},
		{"solo duración", nil, i32(10000), "snippet_start_ms y snippet_duration_ms deben enviarse juntos"},
		{"muy corto", i32(0), i32(4999), "el fragmento debe durar entre 5 y 30 segundos"},
		{"muy largo", i32(0), i32(30001), "el fragmento debe durar entre 5 y 30 segundos"},
		{"inicio negativo", i32(-1), i32(10000), "snippet_start_ms no puede ser negativo"},
		{"se pasa del final", i32(170001), i32(30000), "el fragmento termina después del final de la canción"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := snippetSvc()
			_, err := svc.Create(context.Background(), uuid.New(), domain.TargetSong, "10924", snippetInput(tc.start, tc.duration))
			wantValidation(t, err, tc.msg)
			if len(store.rows) != 0 {
				t.Error("no debía guardarse la reseña")
			}
		})
	}
}

func TestCreateReviewFragmentoSoloEnCanciones(t *testing.T) {
	for _, targetType := range []string{domain.TargetAlbum, domain.TargetArtist} {
		svc, _ := snippetSvc()
		_, err := svc.Create(context.Background(), uuid.New(), targetType, uuid.NewString(), snippetInput(i32(0), i32(10000)))
		wantValidation(t, err, "el fragmento solo se puede agregar a reseñas de canciones")
	}
}

func TestCreateReviewFragmentoSinDuracionDeLaCancion(t *testing.T) {
	svc, store := snippetSvc()
	store.durations[snippetSongID] = sql.NullInt32{}
	_, err := svc.Create(context.Background(), uuid.New(), domain.TargetSong, "10924", snippetInput(i32(0), i32(10000)))
	wantValidation(t, err, "no se conoce la duración de la canción; no se puede agregar un fragmento")
}

func TestUpdateReviewFragmento(t *testing.T) {
	svc, store := snippetSvc()
	owner := uuid.New()
	review, err := svc.Create(context.Background(), owner, domain.TargetSong, "10924", snippetInput(i32(1000), i32(10000)))
	if err != nil {
		t.Fatal(err)
	}

	// Cambiarlo.
	got, err := svc.Update(context.Background(), owner, review.ID, snippetInput(i32(20000), i32(15000)))
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.SnippetStartMs == nil || *got.SnippetStartMs != 20000 || *got.SnippetDurationMs != 15000 {
		t.Errorf("tras cambiarlo: %v, %v", got.SnippetStartMs, got.SnippetDurationMs)
	}

	// Inválido: no cambia nada.
	_, err = svc.Update(context.Background(), owner, review.ID, snippetInput(i32(190000), i32(15000)))
	wantValidation(t, err, "el fragmento termina después del final de la canción")
	if store.rows[review.ID].SnippetStartMs.Int32 != 20000 {
		t.Error("un PUT inválido no debía cambiar el fragmento")
	}

	// Omitirlo lo quita, como el título.
	got, err = svc.Update(context.Background(), owner, review.ID, snippetInput(nil, nil))
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.SnippetStartMs != nil || got.SnippetDurationMs != nil {
		t.Errorf("omitirlo debía quitarlo: %v, %v", got.SnippetStartMs, got.SnippetDurationMs)
	}
}

func TestUpdateReviewFragmentoEnResenaDeAlbum(t *testing.T) {
	store := newFakeReviews()
	albumID := uuid.New()
	svc := NewReviewService(store, &fakeResolver{target: domain.Target{AlbumID: albumID}}, nil)
	owner := uuid.New()
	review, err := svc.Create(context.Background(), owner, domain.TargetAlbum, albumID.String(), snippetInput(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(context.Background(), owner, review.ID, snippetInput(i32(0), i32(10000)))
	wantValidation(t, err, "el fragmento solo se puede agregar a reseñas de canciones")
}

func TestUpdateReviewFragmentoDeOtroUsuario(t *testing.T) {
	svc, _ := snippetSvc()
	review, err := svc.Create(context.Background(), uuid.New(), domain.TargetSong, "10924", snippetInput(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	// La autorización va antes que validar contra la canción.
	if _, err := svc.Update(context.Background(), uuid.New(), review.ID, snippetInput(i32(0), i32(10000))); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperaba ErrForbidden, obtuve %v", err)
	}
}
