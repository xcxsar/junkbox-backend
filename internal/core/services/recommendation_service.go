package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// Límites del feed de Inicio.
const (
	// DefaultHomeLimit coincide con la plantilla de 8 canciones que usaba
	// el frontend.
	DefaultHomeLimit = 8
	MaxHomeLimit     = 50
	// homeSelectionSize es cuántas canciones se guardan por selección
	// (PREF-02): al leer se quitan las ya calificadas y se toman las
	// primeras limit, así que se guardan de más.
	homeSelectionSize = MaxHomeLimit
)

// RecommendationService arma el feed de Inicio con el motor de
// recomendaciones de ../recommendation-engine (recommend_songs): canciones
// acústicamente parecidas a la última que el usuario calificó o reseñó,
// del mismo género si se conoce. Sin semilla, responde las más populares.
//
// PREF-02: la selección se guarda por usuario y se renueva según su
// frecuencia de recomendaciones (refresh_schedule.go), al pedirla.
type RecommendationService struct {
	store     ports.RecommendationStore
	enrich    SearchEnrichment
	defaultTZ string
	// previews arma preview_url (PLAY-01); en cero, sale null.
	previews PreviewLinks
	now      func() time.Time
}

// SetPreviewLinks activa preview_url en las canciones (PLAY-01).
func (s *RecommendationService) SetPreviewLinks(l PreviewLinks) {
	s.previews = l
}

// NewRecommendationService crea el servicio. enrich es la misma
// configuración de imágenes que usa la búsqueda; defaultTZ es la zona del
// calendario de renovación si el cliente no envía tz (vacío usa
// DefaultFeedTimezone).
func NewRecommendationService(store ports.RecommendationStore, enrich SearchEnrichment, defaultTZ string) *RecommendationService {
	if defaultTZ == "" {
		defaultTZ = DefaultFeedTimezone
	}
	return &RecommendationService{store: store, enrich: enrich.withDefaults(), defaultTZ: defaultTZ, now: time.Now}
}

// Home devuelve el feed de Inicio del usuario. limit = 0 usa
// DefaultHomeLimit; tz es la zona IANA del calendario de renovación (vacía
// usa la de por defecto).
//
// Sirve la selección guardada mientras no venza. La recalcula si no hay,
// si venció según la frecuencia y la zona con que se calculó, si era de
// populares y desde entonces apareció una semilla (también con never), o si
// el usuario ya calificó o reseñó todas sus canciones.
func (s *RecommendationService) Home(ctx context.Context, userID uuid.UUID, limit int, tz string) (*domain.HomeFeed, error) {
	if limit == 0 {
		limit = DefaultHomeLimit
	}
	if limit < 1 || limit > MaxHomeLimit {
		return nil, domain.NewValidationError(fmt.Sprintf("limit debe estar entre 1 y %d", MaxHomeLimit))
	}
	if tz = strings.TrimSpace(tz); tz == "" {
		tz = s.defaultTZ
	}
	loc, err := loadTimezone(tz)
	if err != nil {
		return nil, err
	}
	frequency, err := recommendationFrequency(ctx, s.store, userID)
	if err != nil {
		return nil, err
	}
	now := s.now()

	sel, err := s.store.GetHomeSelection(ctx, userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, fmt.Errorf("recomendaciones: leer selección: %w", err)
	default:
		selLoc := storedLocation(sel.Timezone, loc)
		stale, err := s.stale(ctx, userID, sel, frequency, selLoc, now)
		if err != nil {
			return nil, err
		}
		if !stale {
			section, ok, err := s.storedSection(ctx, userID, sel, int32(limit))
			if err != nil {
				return nil, err
			}
			if ok {
				section.NextRefreshAt = nextRefresh(frequency, sel.ComputedAt, selLoc)
				return &domain.HomeFeed{Sections: []domain.HomeSection{section}}, nil
			}
		}
	}

	section, err := s.computeSection(ctx, userID, limit, tz, now)
	if err != nil {
		return nil, err
	}
	section.NextRefreshAt = nextRefresh(frequency, now, loc)
	return &domain.HomeFeed{Sections: []domain.HomeSection{section}}, nil
}

// stale indica si la selección guardada debe recalcularse: venció, o era de
// populares y el usuario calificó o reseñó desde entonces una canción que
// sirve de semilla.
func (s *RecommendationService) stale(ctx context.Context, userID uuid.UUID, sel sqlc.HomeSelection, frequency string, loc *time.Location, now time.Time) (bool, error) {
	if refreshDue(frequency, sel.ComputedAt, loc, now) {
		return true, nil
	}
	if sel.Strategy != domain.StrategyPopular {
		return false, nil
	}
	seed, err := s.store.GetRecommendationSeed(ctx, userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("recomendaciones: obtener semilla: %w", err)
	}
	return seed.ActivityAt.After(sel.ComputedAt), nil
}

// storedSection rehidrata la selección guardada: sus canciones en orden,
// sin las ya calificadas o reseñadas, hasta limit. ok es false si el
// usuario ya votó todas (hay que recalcular).
func (s *RecommendationService) storedSection(ctx context.Context, userID uuid.UUID, sel sqlc.HomeSelection, limit int32) (domain.HomeSection, bool, error) {
	section := domain.HomeSection{ID: domain.HomeSectionMadeForYou, Title: domain.HomeSectionMadeForYouTitle, Strategy: sel.Strategy}
	rows, err := s.store.ListHomeTracksByIDs(ctx, sqlc.ListHomeTracksByIDsParams{Ids: sel.TrackIds, UserID: userID, MaxResults: limit})
	if err != nil {
		return section, false, fmt.Errorf("recomendaciones: leer canciones guardadas: %w", err)
	}
	if len(rows) == 0 && len(sel.TrackIds) > 0 {
		return section, false, nil
	}
	if sel.Strategy == domain.StrategySimilarToLast && sel.SeedID.Valid {
		seed, err := s.store.GetHomeSeed(ctx, sel.SeedID.Int32)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			// La canción semilla ya no existe: la selección sigue valiendo.
		case err != nil:
			return section, false, fmt.Errorf("recomendaciones: leer semilla: %w", err)
		default:
			section.Seed = &domain.RecommendationSeed{
				ID:         seed.ID,
				SpotifyID:  seed.TrackID.String,
				TrackName:  seed.TrackName.String,
				ArtistName: seed.ArtistName.String,
				Genre:      stringPtr(seed.Genre),
			}
		}
	}
	popularShape := make([]sqlc.ListPopularTracksRow, len(rows))
	for i, r := range rows {
		popularShape[i] = sqlc.ListPopularTracksRow(r)
	}
	section.Items = s.items(ctx, popularShape)
	return section, true, nil
}

// computeSection calcula una selección nueva, la guarda con la zona tz y
// devuelve sus primeras limit canciones. Si no se puede guardar, se
// registra y se responde igual: la siguiente visita vuelve a calcular.
func (s *RecommendationService) computeSection(ctx context.Context, userID uuid.UUID, limit int, tz string, now time.Time) (domain.HomeSection, error) {
	section, rows, err := s.selectTracks(ctx, userID)
	if err != nil {
		return section, err
	}
	ids := make([]int32, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	arg := sqlc.UpsertHomeSelectionParams{UserID: userID, Strategy: section.Strategy, TrackIds: ids, Timezone: tz, ComputedAt: now}
	if section.Seed != nil {
		arg.SeedID = sql.NullInt32{Int32: section.Seed.ID, Valid: true}
	}
	if err := s.store.UpsertHomeSelection(ctx, arg); err != nil {
		log.Printf("recomendaciones: guardar selección de %s: %v", userID, err)
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	section.Items = s.items(ctx, rows)
	return section, nil
}

// selectTracks elige hasta homeSelectionSize canciones para "Hecho para tus
// oídos". Si el filtro de género deja la lista vacía se repite sin género,
// y si aun así no hay nada, se usan las populares. Devuelve la sección sin
// elementos (estrategia y semilla) y las filas.
func (s *RecommendationService) selectTracks(ctx context.Context, userID uuid.UUID) (domain.HomeSection, []sqlc.ListPopularTracksRow, error) {
	section := domain.HomeSection{ID: domain.HomeSectionMadeForYou, Title: domain.HomeSectionMadeForYouTitle}

	seed, err := s.store.GetRecommendationSeed(ctx, userID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return section, nil, fmt.Errorf("recomendaciones: obtener semilla: %w", err)
	default:
		arg := sqlc.RecommendSimilarTracksParams{
			Embedding:      seed.Embedding,
			SeedID:         seed.ID,
			Genre:          seed.Genre,
			SeedTrackName:  seed.TrackName.String,
			SeedArtistName: seed.ArtistName.String,
			UserID:         userID,
			MaxResults:     homeSelectionSize,
		}
		rows, err := s.store.RecommendSimilarTracks(ctx, arg)
		if err == nil && len(rows) == 0 && arg.Genre.Valid {
			arg.Genre = sql.NullString{}
			rows, err = s.store.RecommendSimilarTracks(ctx, arg)
		}
		if err != nil {
			return section, nil, fmt.Errorf("recomendaciones: canciones similares: %w", err)
		}
		if len(rows) > 0 {
			popularShape := make([]sqlc.ListPopularTracksRow, len(rows))
			for i, r := range rows {
				popularShape[i] = sqlc.ListPopularTracksRow(r)
			}
			section.Strategy = domain.StrategySimilarToLast
			section.Seed = &domain.RecommendationSeed{
				ID:         seed.ID,
				SpotifyID:  seed.TrackID.String,
				TrackName:  seed.TrackName.String,
				ArtistName: seed.ArtistName.String,
				Genre:      stringPtr(seed.Genre),
			}
			return section, popularShape, nil
		}
	}

	rows, err := s.store.ListPopularTracks(ctx, sqlc.ListPopularTracksParams{UserID: userID, MaxResults: homeSelectionSize})
	if err != nil {
		return section, nil, fmt.Errorf("recomendaciones: canciones populares: %w", err)
	}
	section.Strategy = domain.StrategyPopular
	return section, rows, nil
}

// items convierte las filas en elementos del feed y completa con Spotify
// las imágenes que faltan, igual que la búsqueda. RecommendSimilarTracks
// devuelve las mismas columnas, convertidas a esta forma.
func (s *RecommendationService) items(ctx context.Context, rows []sqlc.ListPopularTracksRow) []domain.HomeItem {
	tracks := make([]domain.Track, len(rows))
	artists := make([]string, len(rows))
	var jobs []domain.EnrichmentJob
	for i, r := range rows {
		tracks[i] = domain.Track{
			ID:               r.ID,
			SpotifyID:        r.TrackID.String,
			TrackName:        r.TrackName.String,
			ArtistName:       r.ArtistName.String,
			AlbumTitle:       stringPtr(r.AlbumTitle),
			AlbumImageURL:    stringPtr(r.AlbumImageUrl),
			ArtistImageURL:   stringPtr(r.ArtistImageUrl),
			Year:             int32Ptr(r.Year),
			Genre:            stringPtr(r.Genre),
			Popularity:       int32Ptr(r.Popularity),
			DurationMs:       int32Ptr(r.DurationMs),
			HasEmbedding:     r.HasEmbedding,
			PendingEmbedding: r.PendingEmbedding,
			Ratings:          ratingStats(r.RatingsCount, r.AvgRating),
			HasPreview:       r.HasPreview,
		}
		artists[i] = r.ArtistSpotifyID.String
		jobs = append(jobs, trackEnrichmentState{
			SpotifyID:            r.TrackID.String,
			AlbumID:              r.AlbumID,
			LinkAttempts:         r.LinkAttempts,
			HasArtistImage:       r.ArtistImageUrl.Valid,
			ArtistSpotifyID:      r.ArtistSpotifyID.String,
			ArtistEnriched:       r.ArtistEnriched,
			ArtistEnrichAttempts: r.ArtistEnrichAttempts,
		}.jobs()...)
	}
	if got, ok := resolveEnrichment(ctx, s.enrich, jobs); ok {
		applyTrackEnrichment(tracks, artists, got)
	}
	s.previews.fill(tracks)

	items := make([]domain.HomeItem, len(tracks))
	for i, t := range tracks {
		items[i] = domain.HomeItem{Type: domain.HomeItemTrack, Track: t}
	}
	return items
}
