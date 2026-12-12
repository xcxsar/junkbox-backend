package services

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// PREF-02: "Hecho para tus oídos" y las sugerencias se renuevan según la
// frecuencia del usuario.

var mazatlan = func() *time.Location {
	loc, err := time.LoadLocation("America/Mazatlan")
	if err != nil {
		panic(err)
	}
	return loc
}()

// jueves 2026-12-10 15:00 en Mazatlán; el lunes siguiente es el 14.
var (
	thursday   = time.Date(2026, 12, 10, 15, 0, 0, 0, mazatlan)
	nextMonday = time.Date(2026, 12, 14, 0, 0, 0, 0, mazatlan)
)

func popularRows(ids ...int32) []sqlc.ListPopularTracksRow {
	rows := make([]sqlc.ListPopularTracksRow, len(ids))
	for i, id := range ids {
		rows[i] = sqlc.ListPopularTracksRow(similarRow(id, "pop"))
	}
	return rows
}

// homeAt crea el servicio con el reloj fijo en *clock.
func homeAt(store *fakeRecommendationStore, clock *time.Time) *RecommendationService {
	svc := NewRecommendationService(store, SearchEnrichment{}, "America/Mazatlan")
	svc.now = func() time.Time { return *clock }
	return svc
}

func itemIDs(section domain.HomeSection) []int32 {
	ids := make([]int32, len(section.Items))
	for i, it := range section.Items {
		ids[i] = it.ID
	}
	return ids
}

func sameIDs(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestHomeGuardaLaSeleccion(t *testing.T) {
	clock := thursday
	store := &fakeRecommendationStore{
		seed: seedRow("rock"),
		similar: func(sqlc.RecommendSimilarTracksParams) []sqlc.RecommendSimilarTracksRow {
			return []sqlc.RecommendSimilarTracksRow{similarRow(1, "rock"), similarRow(2, "rock"), similarRow(3, "rock")}
		},
	}
	feed, err := homeAt(store, &clock).Home(context.Background(), uuid.New(), 2, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.upserts) != 1 {
		t.Fatalf("debía guardar una selección: %d", len(store.upserts))
	}
	up := store.upserts[0]
	if !sameIDs(up.TrackIds, []int32{1, 2, 3}) || up.Strategy != domain.StrategySimilarToLast || !up.SeedID.Valid || up.SeedID.Int32 != 10 ||
		up.Timezone != "America/Mazatlan" || !up.ComputedAt.Equal(thursday) {
		t.Fatalf("selección guardada inesperada: %+v", up)
	}
	s := feed.Sections[0]
	if !sameIDs(itemIDs(s), []int32{1, 2}) {
		t.Errorf("debía responder las primeras limit: %v", itemIDs(s))
	}
	// Sin preferencias = weekly: el lunes siguiente a medianoche.
	if s.NextRefreshAt == nil || !s.NextRefreshAt.Equal(nextMonday) {
		t.Errorf("next_refresh_at = %v, esperaba %v", s.NextRefreshAt, nextMonday)
	}
}

// Antes de vencer se sirve lo guardado sin recalcular, sin las canciones
// que el usuario calificó después y rellenando con las siguientes.
func TestHomeSirveLoGuardadoMientrasNoVence(t *testing.T) {
	clock := thursday
	store := &fakeRecommendationStore{popular: popularRows(1, 2, 3, 4, 5)}
	svc := homeAt(store, &clock)
	user := uuid.New()
	if _, err := svc.Home(context.Background(), user, 3, ""); err != nil {
		t.Fatal(err)
	}

	store.popular = popularRows(9, 8, 7) // el catálogo cambió: no debe notarse
	store.rated = map[int32]bool{2: true}
	clock = nextMonday.Add(-time.Second)
	feed, err := svc.Home(context.Background(), user, 3, "Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.popularCalls) != 1 || len(store.upserts) != 1 {
		t.Fatalf("no debía recalcular: populares=%d guardados=%d", len(store.popularCalls), len(store.upserts))
	}
	s := feed.Sections[0]
	if !sameIDs(itemIDs(s), []int32{1, 3, 4}) || s.Strategy != domain.StrategyPopular {
		t.Errorf("items = %v, esperaba [1 3 4] (sin la calificada)", itemIDs(s))
	}
	// El calendario sigue la zona con que se calculó, no la de la petición.
	if s.NextRefreshAt == nil || !s.NextRefreshAt.Equal(nextMonday) {
		t.Errorf("next_refresh_at = %v, esperaba %v", s.NextRefreshAt, nextMonday)
	}

	// Al vencer se recalcula con la zona de la petición.
	clock = nextMonday
	feed, err = svc.Home(context.Background(), user, 3, "Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.upserts) != 2 || store.upserts[1].Timezone != "Europe/Madrid" || !sameIDs(itemIDs(feed.Sections[0]), []int32{9, 8, 7}) {
		t.Fatalf("debía recalcular al vencer: %+v %v", store.upserts, itemIDs(feed.Sections[0]))
	}
}

// Cambiar la frecuencia no invalida nada: la fecha se recalcula desde
// computed_at con la frecuencia nueva.
func TestHomeCambioDeFrecuencia(t *testing.T) {
	clock := thursday
	store := &fakeRecommendationStore{popular: popularRows(1, 2)}
	svc := homeAt(store, &clock)
	user := uuid.New()
	if _, err := svc.Home(context.Background(), user, 0, ""); err != nil {
		t.Fatal(err)
	}

	store.frequency = domain.FrequencyDaily
	clock = time.Date(2026, 12, 10, 23, 0, 0, 0, mazatlan)
	feed, err := svc.Home(context.Background(), user, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	midnight := time.Date(2026, 12, 11, 0, 0, 0, 0, mazatlan)
	if len(store.upserts) != 1 || feed.Sections[0].NextRefreshAt == nil || !feed.Sections[0].NextRefreshAt.Equal(midnight) {
		t.Fatalf("daily: no debía recalcular aún y renovar a medianoche: guardados=%d next=%v", len(store.upserts), feed.Sections[0].NextRefreshAt)
	}
	clock = midnight
	if _, err := svc.Home(context.Background(), user, 0, ""); err != nil {
		t.Fatal(err)
	}
	if len(store.upserts) != 2 {
		t.Fatal("daily: debía recalcular a medianoche")
	}
}

// Con never no se recalcula nunca y next_refresh_at es null.
func TestHomeNeverNoRecalcula(t *testing.T) {
	clock := thursday
	store := &fakeRecommendationStore{
		frequency: domain.FrequencyNever,
		seed:      seedRow(""),
		similar: func(sqlc.RecommendSimilarTracksParams) []sqlc.RecommendSimilarTracksRow {
			return []sqlc.RecommendSimilarTracksRow{similarRow(1, "pop"), similarRow(2, "pop")}
		},
	}
	svc := homeAt(store, &clock)
	user := uuid.New()
	feed, err := svc.Home(context.Background(), user, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if feed.Sections[0].NextRefreshAt != nil {
		t.Errorf("never: next_refresh_at = %v, esperaba null", feed.Sections[0].NextRefreshAt)
	}
	clock = thursday.AddDate(2, 0, 0)
	feed, err = svc.Home(context.Background(), user, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	s := feed.Sections[0]
	if len(store.upserts) != 1 || s.Strategy != domain.StrategySimilarToLast || s.Seed == nil || s.Seed.ID != 10 {
		t.Fatalf("never: debía mantener la selección (con su semilla): guardados=%d %+v", len(store.upserts), s)
	}
}

// Una selección de populares se renueva en cuanto aparece una semilla
// posterior a ella, aunque no haya vencido (también con never).
func TestHomePopularesSeRenuevanAlTenerSemilla(t *testing.T) {
	clock := thursday
	store := &fakeRecommendationStore{frequency: domain.FrequencyNever, popular: popularRows(1, 2)}
	svc := homeAt(store, &clock)
	user := uuid.New()
	if _, err := svc.Home(context.Background(), user, 0, ""); err != nil {
		t.Fatal(err)
	}

	// Semilla anterior al cálculo (p. ej. sin similares entonces): no renueva.
	store.seed = seedRow("")
	store.seed.ActivityAt = thursday.Add(-time.Hour)
	clock = thursday.Add(time.Hour)
	if _, err := svc.Home(context.Background(), user, 0, ""); err != nil {
		t.Fatal(err)
	}
	if len(store.upserts) != 1 {
		t.Fatal("una semilla anterior a la selección no debe renovarla")
	}

	store.seed.ActivityAt = thursday.Add(30 * time.Minute)
	store.similar = func(sqlc.RecommendSimilarTracksParams) []sqlc.RecommendSimilarTracksRow {
		return []sqlc.RecommendSimilarTracksRow{similarRow(5, "pop")}
	}
	feed, err := svc.Home(context.Background(), user, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.upserts) != 2 || feed.Sections[0].Strategy != domain.StrategySimilarToLast {
		t.Fatalf("debía renovar con la semilla nueva: guardados=%d %+v", len(store.upserts), feed.Sections[0])
	}
}

// Si el usuario ya calificó todas las canciones guardadas, se recalcula.
func TestHomeTodasCalificadasRecalcula(t *testing.T) {
	clock := thursday
	store := &fakeRecommendationStore{frequency: domain.FrequencyNever, popular: popularRows(1, 2)}
	svc := homeAt(store, &clock)
	user := uuid.New()
	if _, err := svc.Home(context.Background(), user, 0, ""); err != nil {
		t.Fatal(err)
	}
	store.rated = map[int32]bool{1: true, 2: true}
	store.popular = popularRows(3)
	feed, err := svc.Home(context.Background(), user, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.upserts) != 2 || !sameIDs(itemIDs(feed.Sections[0]), []int32{3}) {
		t.Fatalf("debía recalcular: guardados=%d items=%v", len(store.upserts), itemIDs(feed.Sections[0]))
	}
}

func TestHomeValidaTZ(t *testing.T) {
	_, err := NewRecommendationService(&fakeRecommendationStore{}, SearchEnrichment{}, "").Home(context.Background(), uuid.New(), 0, "Mars/Base")
	var v *domain.ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("esperaba ValidationError, obtuve %v", err)
	}
}

// --- sugerencias ---

func suggestionsAt(store *fakeSuggestions, clock *time.Time) *SuggestionService {
	svc := NewSuggestionService(store, store, "America/Mazatlan")
	svc.now = func() time.Time { return *clock }
	return svc
}

func TestSuggestionsSeRenuevanSegunLaFrecuencia(t *testing.T) {
	clock := thursday
	store := newFakeSuggestions()
	store.rows = []sqlc.ListSuggestionsForUserRow{suggestionRow(domain.SuggestionSimilarTaste, 0, nil, 0.9)}
	svc := suggestionsAt(store, &clock)
	user := uuid.New()

	page, err := svc.Suggestions(context.Background(), user, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.userRuns) != 1 {
		t.Fatalf("la primera visita debía calcular: %d", len(store.userRuns))
	}
	run := store.userRuns[0]
	if run.UserID != user || run.Timezone != "America/Mazatlan" || !run.ComputedAt.Equal(thursday) || run.MinScore != SuggestionMinScore || run.MaxPerUser != suggestionsPerUser {
		t.Fatalf("cálculo inesperado: %+v", run)
	}
	if page.ComputedAt == nil || !page.ComputedAt.Equal(thursday) || page.NextRefreshAt == nil || !page.NextRefreshAt.Equal(nextMonday) {
		t.Fatalf("computed_at=%v next_refresh_at=%v", page.ComputedAt, page.NextRefreshAt)
	}

	clock = nextMonday.Add(-time.Second)
	if _, err := svc.Suggestions(context.Background(), user, 1, ""); err != nil {
		t.Fatal(err)
	}
	if len(store.userRuns) != 1 {
		t.Fatal("antes de vencer no debía recalcular")
	}
	clock = nextMonday
	if _, err := svc.Suggestions(context.Background(), user, 1, "UTC"); err != nil {
		t.Fatal(err)
	}
	if len(store.userRuns) != 2 || store.userRuns[1].Timezone != "UTC" {
		t.Fatalf("al vencer debía recalcular con la zona de la petición: %+v", store.userRuns)
	}
}

func TestSuggestionsNeverYListaVacia(t *testing.T) {
	clock := thursday
	store := newFakeSuggestions()
	store.frequency = domain.FrequencyNever
	svc := suggestionsAt(store, &clock)
	user := uuid.New()

	page, err := svc.Suggestions(context.Background(), user, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.userRuns) != 1 || page.NextRefreshAt != nil {
		t.Fatalf("never sin cálculo previo: debía calcular una vez y next_refresh_at null: %d %v", len(store.userRuns), page.NextRefreshAt)
	}

	// Lista vacía sin gustos nuevos: no se recalcula.
	clock = thursday.AddDate(1, 0, 0)
	if _, err := svc.Suggestions(context.Background(), user, 0, ""); err != nil {
		t.Fatal(err)
	}
	if len(store.userRuns) != 1 {
		t.Fatal("never: no debía recalcular")
	}
	// Lista vacía y calificó algo que le gusta: se recalcula aunque sea never.
	store.run.NewLikes = true
	if _, err := svc.Suggestions(context.Background(), user, 0, ""); err != nil {
		t.Fatal(err)
	}
	if len(store.userRuns) != 2 {
		t.Fatal("con gustos nuevos y lista vacía debía recalcular")
	}
	// Con sugerencias guardadas, los gustos nuevos no adelantan nada.
	store.run.Stored, store.run.NewLikes = 3, true
	if _, err := svc.Suggestions(context.Background(), user, 0, ""); err != nil {
		t.Fatal(err)
	}
	if len(store.userRuns) != 2 {
		t.Fatal("con sugerencias guardadas, never no debía recalcular")
	}
}

// Si el recálculo falla, se sirven las anteriores con su computed_at.
func TestSuggestionsFallaAlRecalcularSirveLasAnteriores(t *testing.T) {
	clock := nextMonday
	store := newFakeSuggestions()
	store.run = &sqlc.GetSuggestionRefreshRow{Timezone: "America/Mazatlan", ComputedAt: thursday, Stored: 1}
	store.rows = []sqlc.ListSuggestionsForUserRow{suggestionRow(domain.SuggestionSimilarTaste, 0, nil, 0.9)}
	store.refreshErr = errors.New("conexión perdida")
	page, err := suggestionsAt(store, &clock).Suggestions(context.Background(), uuid.New(), 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(store.userRuns) != 1 || page.ComputedAt == nil || !page.ComputedAt.Equal(thursday) || len(page.Users) != 1 {
		t.Fatalf("debía intentar y servir lo anterior: %+v", page)
	}
}

func TestSuggestionsValidaTZ(t *testing.T) {
	_, err := NewSuggestionService(newFakeSuggestions(), nil, "").Suggestions(context.Background(), uuid.New(), 0, "Mars/Base")
	var v *domain.ValidationError
	if !errors.As(err, &v) {
		t.Fatalf("esperaba ValidationError, obtuve %v", err)
	}
}

// Las preferencias que fallan al leerse son un error, no la de por defecto.
func TestRecommendationFrequencyError(t *testing.T) {
	if _, err := recommendationFrequency(context.Background(), failingPrefs{}, uuid.New()); err == nil {
		t.Fatal("esperaba error")
	}
}

type failingPrefs struct{}

func (failingPrefs) GetUserPreferences(context.Context, uuid.UUID) (sqlc.UserPreference, error) {
	return sqlc.UserPreference{}, sql.ErrConnDone
}
