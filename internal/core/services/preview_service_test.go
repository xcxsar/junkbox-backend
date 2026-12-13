package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

type fakePreviewStore struct {
	row      *sqlc.GetTrackPreviewRow
	gotArg   sqlc.GetTrackPreviewParams
	saved    []sqlc.SaveTrackPreviewParams
	notFound []int32
}

func (f *fakePreviewStore) GetTrackPreview(_ context.Context, arg sqlc.GetTrackPreviewParams) (sqlc.GetTrackPreviewRow, error) {
	f.gotArg = arg
	if f.row == nil {
		return sqlc.GetTrackPreviewRow{}, sql.ErrNoRows
	}
	return *f.row, nil
}

func (f *fakePreviewStore) SaveTrackPreview(_ context.Context, arg sqlc.SaveTrackPreviewParams) error {
	f.saved = append(f.saved, arg)
	return nil
}

func (f *fakePreviewStore) MarkTrackPreviewNotFound(_ context.Context, id int32) error {
	f.notFound = append(f.notFound, id)
	return nil
}

type fakePreviewProvider struct {
	byISRC func(isrc string) (domain.Preview, error)
	byID   func(id int64) (domain.Preview, error)
	calls  []string
}

func (f *fakePreviewProvider) PreviewByISRC(_ context.Context, isrc string) (domain.Preview, error) {
	f.calls = append(f.calls, "isrc:"+isrc)
	return f.byISRC(isrc)
}

func (f *fakePreviewProvider) PreviewByID(_ context.Context, id int64) (domain.Preview, error) {
	f.calls = append(f.calls, "id")
	return f.byID(id)
}

type retryErr struct{ d time.Duration }

func (e retryErr) Error() string             { return "cuota" }
func (e retryErr) RetryAfter() time.Duration { return e.d }

var previewNow = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

func newPreviewTest(row *sqlc.GetTrackPreviewRow, p *fakePreviewProvider) (*PreviewService, *fakePreviewStore) {
	store := &fakePreviewStore{row: row}
	svc := NewPreviewService(store, p)
	svc.now = func() time.Time { return previewNow }
	return svc, store
}

func isrcRow() *sqlc.GetTrackPreviewRow {
	return &sqlc.GetTrackPreviewRow{ID: 7, Isrc: sql.NullString{String: "GBAYE0601498", Valid: true}, PreviewStatus: "unknown"}
}

func found(url string) func(string) (domain.Preview, error) {
	return func(string) (domain.Preview, error) {
		return domain.Preview{DeezerID: 99, URL: url, ExpiresAt: previewNow.Add(15 * time.Minute)}, nil
	}
}

func TestPreviewResolvePrimeraVezPorISRC(t *testing.T) {
	p := &fakePreviewProvider{byISRC: found("https://cdn/a.mp3")}
	svc, store := newPreviewTest(isrcRow(), p)

	got, err := svc.Resolve(context.Background(), "7")
	if err != nil || got != "https://cdn/a.mp3" {
		t.Fatalf("Resolve = %q, %v", got, err)
	}
	if len(p.calls) != 1 || p.calls[0] != "isrc:GBAYE0601498" {
		t.Errorf("llamadas = %v", p.calls)
	}
	if len(store.saved) != 1 {
		t.Fatalf("guardados = %d, esperaba 1", len(store.saved))
	}
	s := store.saved[0]
	if s.ID != 7 || s.DeezerID.Int64 != 99 || s.PreviewUrl.String != "https://cdn/a.mp3" || !s.PreviewExpiresAt.Time.Equal(previewNow.Add(15*time.Minute)) {
		t.Errorf("guardado = %+v", s)
	}
}

func TestPreviewResolveAceptaSpotifyID(t *testing.T) {
	p := &fakePreviewProvider{byISRC: found("https://cdn/a.mp3")}
	svc, store := newPreviewTest(isrcRow(), p)
	if _, err := svc.Resolve(context.Background(), "4uLU6hMCjMI75M1A2tKUQC"); err != nil {
		t.Fatal(err)
	}
	if store.gotArg.SpotifyID != "4uLU6hMCjMI75M1A2tKUQC" || store.gotArg.ID != 0 {
		t.Errorf("arg = %+v", store.gotArg)
	}
}

func TestPreviewResolveUsaCacheVigente(t *testing.T) {
	row := isrcRow()
	row.PreviewStatus = "found"
	row.DeezerID = sql.NullInt64{Int64: 99, Valid: true}
	row.PreviewUrl = sql.NullString{String: "https://cdn/cache.mp3", Valid: true}
	row.PreviewExpiresAt = sql.NullTime{Time: previewNow.Add(10 * time.Minute), Valid: true}
	p := &fakePreviewProvider{}
	svc, store := newPreviewTest(row, p)

	got, err := svc.Resolve(context.Background(), "7")
	if err != nil || got != "https://cdn/cache.mp3" {
		t.Fatalf("Resolve = %q, %v", got, err)
	}
	if len(p.calls) != 0 || len(store.saved) != 0 {
		t.Errorf("no debía llamar a Deezer: llamadas %v, guardados %d", p.calls, len(store.saved))
	}
}

func TestPreviewResolveRenuevaPorIDAlCaducar(t *testing.T) {
	row := isrcRow()
	row.PreviewStatus = "found"
	row.DeezerID = sql.NullInt64{Int64: 99, Valid: true}
	row.PreviewUrl = sql.NullString{String: "https://cdn/viejo.mp3", Valid: true}
	// Dentro del margen de renovación: se trata como caducado.
	row.PreviewExpiresAt = sql.NullTime{Time: previewNow.Add(time.Minute), Valid: true}
	p := &fakePreviewProvider{byID: func(id int64) (domain.Preview, error) {
		if id != 99 {
			t.Errorf("id = %d", id)
		}
		return domain.Preview{DeezerID: 99, URL: "https://cdn/nuevo.mp3", ExpiresAt: previewNow.Add(15 * time.Minute)}, nil
	}}
	svc, store := newPreviewTest(row, p)

	got, err := svc.Resolve(context.Background(), "7")
	if err != nil || got != "https://cdn/nuevo.mp3" {
		t.Fatalf("Resolve = %q, %v", got, err)
	}
	if len(p.calls) != 1 || p.calls[0] != "id" || len(store.saved) != 1 {
		t.Errorf("llamadas = %v, guardados = %d", p.calls, len(store.saved))
	}
}

func TestPreviewResolveIDDesaparecidoVuelveAlISRC(t *testing.T) {
	row := isrcRow()
	row.PreviewStatus = "found"
	row.DeezerID = sql.NullInt64{Int64: 99, Valid: true}
	p := &fakePreviewProvider{
		byID:   func(int64) (domain.Preview, error) { return domain.Preview{}, domain.ErrPreviewNotFound },
		byISRC: found("https://cdn/otra.mp3"),
	}
	svc, _ := newPreviewTest(row, p)
	got, err := svc.Resolve(context.Background(), "7")
	if err != nil || got != "https://cdn/otra.mp3" {
		t.Fatalf("Resolve = %q, %v", got, err)
	}
	if len(p.calls) != 2 {
		t.Errorf("llamadas = %v", p.calls)
	}
}

func TestPreviewResolveNoEncontradaSeMarca(t *testing.T) {
	p := &fakePreviewProvider{byISRC: func(string) (domain.Preview, error) { return domain.Preview{}, domain.ErrPreviewNotFound }}
	svc, store := newPreviewTest(isrcRow(), p)
	if _, err := svc.Resolve(context.Background(), "7"); !errors.Is(err, domain.ErrPreviewNotFound) {
		t.Fatalf("err = %v, esperaba ErrPreviewNotFound", err)
	}
	if len(store.notFound) != 1 || store.notFound[0] != 7 || len(store.saved) != 0 {
		t.Errorf("marcadas = %v, guardados = %d", store.notFound, len(store.saved))
	}
}

func TestPreviewResolveErrorTemporalNoGuarda(t *testing.T) {
	p := &fakePreviewProvider{byISRC: func(string) (domain.Preview, error) {
		return domain.Preview{}, retryErr{d: 7 * time.Second}
	}}
	svc, store := newPreviewTest(isrcRow(), p)
	_, err := svc.Resolve(context.Background(), "7")
	var unavailable *domain.PreviewUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("err = %v, esperaba PreviewUnavailableError", err)
	}
	if unavailable.RetryAfter != 7*time.Second {
		t.Errorf("RetryAfter = %v", unavailable.RetryAfter)
	}
	if len(store.notFound) != 0 || len(store.saved) != 0 {
		t.Errorf("no debía guardar nada: marcadas %v, guardados %d", store.notFound, len(store.saved))
	}
}

func TestPreviewResolveSinConsultarDeezer(t *testing.T) {
	sinISRC := isrcRow()
	sinISRC.Isrc = sql.NullString{}
	marcada := isrcRow()
	marcada.PreviewStatus = "not_found"
	for name, row := range map[string]*sqlc.GetTrackPreviewRow{"sin ISRC": sinISRC, "ya marcada": marcada} {
		t.Run(name, func(t *testing.T) {
			p := &fakePreviewProvider{}
			svc, _ := newPreviewTest(row, p)
			if _, err := svc.Resolve(context.Background(), "7"); !errors.Is(err, domain.ErrPreviewNotFound) {
				t.Fatalf("err = %v, esperaba ErrPreviewNotFound", err)
			}
			if len(p.calls) != 0 {
				t.Errorf("no debía llamar a Deezer: %v", p.calls)
			}
		})
	}
}

func TestPreviewResolveCancionInexistente(t *testing.T) {
	svc, _ := newPreviewTest(nil, &fakePreviewProvider{})
	if _, err := svc.Resolve(context.Background(), "7"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v, esperaba ErrNotFound", err)
	}
	var validation *domain.ValidationError
	if _, err := svc.Resolve(context.Background(), "abc"); !errors.As(err, &validation) {
		t.Fatalf("err = %v, esperaba ValidationError", err)
	}
}

func TestPreviewResolveSinCaducidadNoQuedaVigente(t *testing.T) {
	p := &fakePreviewProvider{byISRC: func(string) (domain.Preview, error) {
		return domain.Preview{DeezerID: 99, URL: "https://cdn/a.mp3"}, nil
	}}
	svc, store := newPreviewTest(isrcRow(), p)
	if _, err := svc.Resolve(context.Background(), "7"); err != nil {
		t.Fatal(err)
	}
	if store.saved[0].PreviewExpiresAt.Valid {
		t.Errorf("sin caducidad no debía guardarse como vigente: %+v", store.saved[0])
	}
}

func TestPreviewLinksFill(t *testing.T) {
	tracks := []domain.Track{{ID: 1, HasPreview: true}, {ID: 2}}
	NewPreviewLinks("https://api.junkbox.app").fill(tracks)
	if tracks[0].PreviewURL == nil || *tracks[0].PreviewURL != "https://api.junkbox.app/api/v1/music/tracks/1/preview" {
		t.Errorf("preview_url = %v", tracks[0].PreviewURL)
	}
	if tracks[1].PreviewURL != nil {
		t.Errorf("sin vista previa debía ser null: %v", *tracks[1].PreviewURL)
	}

	// Sin PUBLIC_BASE_URL (o con Deezer desactivado) siempre null.
	tracks = []domain.Track{{ID: 1, HasPreview: true}}
	PreviewLinks{}.fill(tracks)
	if tracks[0].PreviewURL != nil {
		t.Errorf("sin base debía ser null: %v", *tracks[0].PreviewURL)
	}
}

func TestTrackJSONPreviewURLSiemprePresente(t *testing.T) {
	b, err := json.Marshal(domain.Track{HasPreview: true})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	if v, ok := m["preview_url"]; !ok || v != nil {
		t.Errorf("preview_url debía salir como null: %s", b)
	}
	if _, ok := m["has_preview"]; ok {
		t.Errorf("has_preview no debe salir en la respuesta: %s", b)
	}
}
