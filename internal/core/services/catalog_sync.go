package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// Sincronización completa de la discografía de un artista (CAT-01).
const (
	// SyncFreshFor: una sincronización exitosa más reciente que esto hace
	// que no se vuelva a sincronizar (el mismo plazo que SEARCH-02).
	SyncFreshFor = DiscographyTTL
	// SyncUserDailyLimit es cuántas sincronizaciones manuales puede pedir un
	// usuario en 24 horas.
	SyncUserDailyLimit = 20
	// SyncQueueLimit es el máximo de sincronizaciones activas; con la cola
	// llena, POST /sync responde 503.
	SyncQueueLimit = 100
	// SyncAutoQueueLimit: el disparo automático (al abrir el detalle) solo
	// encola si hay menos activas que esto, para dejar sitio a las manuales.
	SyncAutoQueueLimit = 20
	// syncAutoRetryAfterFailure: tras una sincronización fallida, el disparo
	// automático espera esto antes de reintentar (el manual no espera).
	syncAutoRetryAfterFailure = time.Hour
	// syncQueueFullRetry es el Retry-After con la cola llena.
	syncQueueFullRetry = time.Minute
)

// SetCatalogSync activa la resolución de artistas del CSV y la cola de
// sincronizaciones completas. Cualquiera de los dos puede ser nil.
func (s *MusicService) SetCatalogSync(resolver *ArtistResolver, jobs ports.CatalogSyncStore) {
	s.resolver = resolver
	s.syncJobs = jobs
}

// resolveArtist completa el spotify_id de un artista del CSV dentro del
// presupuesto de enriquecimiento y devuelve la fila releída. Si no se
// puede, devuelve la fila tal cual: el artista se muestra con lo que hay.
func (s *MusicService) resolveArtist(ctx context.Context, r sqlc.GetArtistRow) sqlc.GetArtistRow {
	if s.resolver == nil || r.SpotifyID.Valid {
		return r
	}
	_, err, _ := s.inflight.Do("resolve:"+r.ID.String(), func() (any, error) {
		ctx, cancel := context.WithTimeout(ctx, s.enrich.Budget)
		defer cancel()
		return s.resolver.Resolve(ctx, r)
	})
	if err != nil {
		if !errors.Is(err, domain.ErrArtistNotOnSpotify) {
			log.Printf("music: resolver el artista %s en Spotify: %v", r.ID, err)
		}
		return r
	}
	fresh, err := s.catalog.GetArtist(ctx, sqlc.GetArtistParams{ID: r.ID})
	if err != nil {
		log.Printf("music: releer el artista %s: %v", r.ID, err)
		return r
	}
	return fresh
}

// discography devuelve el estado de la sincronización completa del
// artista y, si hace falta, la encola (disparo automático): si tiene
// spotify_id, no está sincronizado desde hace menos de SyncFreshFor, no
// falló hace menos de una hora y la cola tiene sitio. nil si la
// sincronización no está configurada.
func (s *MusicService) discography(ctx context.Context, artist *domain.Artist) *domain.DiscographyStatus {
	if s.syncJobs == nil || s.provider == nil {
		return nil
	}
	state, err := s.syncJobs.GetArtistSyncState(ctx, artist.ID)
	if err != nil {
		log.Printf("music: estado de la discografía de %s: %v", artist.ID, err)
		return nil
	}
	if artist.SpotifyID != nil && state.ActiveStatus == "" && s.autoSyncDue(state) {
		if s.enqueueAuto(ctx, artist.ID) {
			state.ActiveStatus = "queued"
		}
	}
	return discographyStatus(state)
}

// autoSyncDue: el disparo automático no repite una sincronización fresca
// ni reintenta enseguida una fallida.
func (s *MusicService) autoSyncDue(state sqlc.GetArtistSyncStateRow) bool {
	if s.fresh(state) {
		return false
	}
	return state.LastStatus != "failed" || s.now().Sub(state.LastFinishedAt) > syncAutoRetryAfterFailure
}

func (s *MusicService) enqueueAuto(ctx context.Context, artistID uuid.UUID) bool {
	active, err := s.syncJobs.CountActiveCatalogSyncJobs(ctx)
	if err != nil || active >= SyncAutoQueueLimit {
		return false
	}
	_, err = s.syncJobs.InsertCatalogSyncJob(ctx, sqlc.InsertCatalogSyncJobParams{ArtistID: artistID, Source: "auto"})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("music: encolar la discografía de %s: %v", artistID, err)
		return false
	}
	// sql.ErrNoRows: otra petición la encoló a la vez; también está en cola.
	return true
}

// RequestArtistSync encola la sincronización completa de la discografía
// (POST /music/artists/{id}/sync) y devuelve domain.SyncQueued,
// domain.SyncRunning o domain.SyncFresh. Errores: ErrNotFound,
// ErrCatalogSyncUnavailable, ErrArtistNotOnSpotify, *RateLimitError (más de
// SyncUserDailyLimit al día) y *SyncQueueFullError.
func (s *MusicService) RequestArtistSync(ctx context.Context, id string, userID uuid.UUID) (string, error) {
	if s.syncJobs == nil || s.provider == nil {
		return "", domain.ErrCatalogSyncUnavailable
	}
	artist, err := s.artistRow(ctx, id) // resuelve el spotify_id si falta
	if err != nil {
		return "", err
	}
	if !artist.SpotifyID.Valid {
		return "", domain.ErrArtistNotOnSpotify
	}
	state, err := s.syncJobs.GetArtistSyncState(ctx, artist.ID)
	if err != nil {
		return "", fmt.Errorf("music: estado de la discografía: %w", err)
	}
	switch {
	case state.ActiveStatus == "running":
		return domain.SyncRunning, nil
	case state.ActiveStatus == "queued":
		return domain.SyncQueued, nil
	case s.fresh(state):
		return domain.SyncFresh, nil
	}

	now := s.now()
	mine, err := s.syncJobs.CountUserCatalogSyncJobsSince(ctx, sqlc.CountUserCatalogSyncJobsSinceParams{UserID: userID, Since: now.Add(-24 * time.Hour)})
	if err != nil {
		return "", fmt.Errorf("music: contar sincronizaciones del usuario: %w", err)
	}
	if mine.Total >= SyncUserDailyLimit {
		return "", &domain.RateLimitError{
			Msg:     fmt.Sprintf("puedes pedir como mucho %d sincronizaciones de discografía al día", SyncUserDailyLimit),
			RetryAt: mine.Oldest.Add(24 * time.Hour),
		}
	}
	active, err := s.syncJobs.CountActiveCatalogSyncJobs(ctx)
	if err != nil {
		return "", fmt.Errorf("music: contar sincronizaciones activas: %w", err)
	}
	if active >= SyncQueueLimit {
		return "", &domain.SyncQueueFullError{RetryAfter: syncQueueFullRetry}
	}
	_, err = s.syncJobs.InsertCatalogSyncJob(ctx, sqlc.InsertCatalogSyncJobParams{ArtistID: artist.ID, RequestedBy: &userID, Source: "manual"})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("music: encolar la discografía: %w", err)
	}
	return domain.SyncQueued, nil
}

func (s *MusicService) fresh(state sqlc.GetArtistSyncStateRow) bool {
	return hasTime(state.LastDoneAt) && s.now().Sub(state.LastDoneAt) < SyncFreshFor
}

// discographyStatus traduce el estado de la cola a ArtistDetail.discography.
func discographyStatus(state sqlc.GetArtistSyncStateRow) *domain.DiscographyStatus {
	out := &domain.DiscographyStatus{Status: domain.DiscographyIdle}
	if hasTime(state.LastDoneAt) {
		t := state.LastDoneAt
		out.SyncedAt = &t
		out.Status = domain.DiscographyDone
	}
	switch {
	case state.ActiveStatus != "":
		out.Status = domain.DiscographySyncing
	case state.LastStatus == "failed":
		out.Status = domain.DiscographyFailed
	}
	return out
}

// hasTime: las consultas de la cola devuelven la época Unix en lugar de NULL.
func hasTime(t time.Time) bool { return t.Unix() > 0 }

// undeferEmbedding pasa a pendiente el embedding de una canción importada
// por una sincronización completa (CAT-01) cuando alguien la ve o la
// califica, y la encola.
func (s *MusicService) undeferEmbedding(ctx context.Context, songID int32) {
	row, err := s.catalog.UndeferSongEmbedding(ctx, songID)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		log.Printf("music: pasar a pendiente el embedding de %d: %v", songID, err)
		return
	}
	if s.queue != nil && row.TrackID.Valid {
		s.queue.Enqueue(domain.EmbeddingJob{TrackID: row.TrackID.String, ISRC: row.Isrc.String, Attempts: row.EmbeddingAttempts})
	}
}
