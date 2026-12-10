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

// DiscographySyncWorkerConfig ajusta el worker. Los valores en cero usan los
// defaults de NewDiscographySyncWorker.
type DiscographySyncWorkerConfig struct {
	// PollInterval es cada cuánto mira la cola cuando está vacía (default 5s).
	PollInterval time.Duration
	// MaxPause es la espera máxima ante un 429 de Spotify dentro de una
	// sincronización. Con un Retry-After mayor, la sincronización falla y
	// el worker se pausa hasta entonces (default 10m).
	MaxPause time.Duration
	// JobTimeout acota una sincronización completa (default 30m).
	JobTimeout time.Duration
}

// maxDiscographyAlbums es el tope de lanzamientos que se piden (sin tope
// práctico: Spotify pagina de 10 en 10 y la lista termina antes).
const maxDiscographyAlbums = 1000

// DiscographySyncWorker procesa catalog_sync_jobs de uno en uno (CAT-01):
// foto del artista, todos sus álbumes y sencillos (album,single, sin
// recopilaciones ni apariciones) y las pistas de cada uno que aún no las
// tenga completas. Las canciones nuevas quedan con el embedding diferido.
//
// El ritmo de las llamadas lo marca el cliente de Spotify que recibe
// (spotify.Config.MinInterval): uno propio, para no gastar de golpe la
// cuota que la app comparte con la búsqueda.
type DiscographySyncWorker struct {
	jobs     ports.CatalogSyncStore
	catalog  ports.CatalogStore
	importer ports.CatalogImporter
	provider ports.MusicProvider
	enricher *CatalogEnricher
	resolver *ArtistResolver
	cfg      DiscographySyncWorkerConfig

	now   func() time.Time
	sleep func(ctx context.Context, d time.Duration) error
}

// NewDiscographySyncWorker crea el worker. Run debe lanzarse en una
// goroutine.
func NewDiscographySyncWorker(jobs ports.CatalogSyncStore, catalog ports.CatalogStore, importer ports.CatalogImporter, provider ports.MusicProvider, enricher *CatalogEnricher, resolver *ArtistResolver, cfg DiscographySyncWorkerConfig) *DiscographySyncWorker {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 5 * time.Second
	}
	if cfg.MaxPause <= 0 {
		cfg.MaxPause = 10 * time.Minute
	}
	if cfg.JobTimeout <= 0 {
		cfg.JobTimeout = 30 * time.Minute
	}
	return &DiscographySyncWorker{
		jobs: jobs, catalog: catalog, importer: importer, provider: provider, enricher: enricher, resolver: resolver, cfg: cfg,
		now: time.Now, sleep: sleepCtx,
	}
}

// pauseError: Spotify pidió esperar más que MaxPause.
type pauseError struct {
	until time.Time
	err   error
}

func (e *pauseError) Error() string {
	return fmt.Sprintf("Spotify pidió esperar hasta %s: %v", e.until.UTC().Format(time.RFC3339), e.err)
}

func (e *pauseError) Unwrap() error { return e.err }

// Run procesa la cola hasta que ctx se cancela. Al arrancar devuelve a la
// cola las sincronizaciones que quedaron en curso.
func (w *DiscographySyncWorker) Run(ctx context.Context) {
	if n, err := w.jobs.RequeueRunningCatalogSyncJobs(ctx); err != nil {
		log.Printf("sincronización de discografías: recuperar las que quedaron en curso: %v", err)
	} else if n > 0 {
		log.Printf("sincronización de discografías: %d vuelven a la cola tras un reinicio", n)
	}
	for ctx.Err() == nil {
		processed, pausedUntil := w.RunOnce(ctx)
		switch {
		case !pausedUntil.IsZero():
			log.Printf("sincronización de discografías: en pausa hasta %s por el límite de Spotify", pausedUntil.UTC().Format(time.RFC3339))
			_ = w.sleep(ctx, pausedUntil.Sub(w.now()))
		case !processed:
			_ = w.sleep(ctx, w.cfg.PollInterval)
		}
	}
}

// RunOnce toma y procesa la siguiente sincronización. Devuelve si había
// alguna y, si Spotify pidió una pausa larga, hasta cuándo.
func (w *DiscographySyncWorker) RunOnce(ctx context.Context) (bool, time.Time) {
	job, err := w.jobs.ClaimNextCatalogSyncJob(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return false, time.Time{}
	}
	if err != nil {
		log.Printf("sincronización de discografías: tomar de la cola: %v", err)
		return false, time.Time{}
	}

	jctx, cancel := context.WithTimeout(ctx, w.cfg.JobTimeout)
	err = w.sync(jctx, job.ArtistID)
	cancel()
	if ctx.Err() != nil {
		// El servidor se está deteniendo: queda en curso y al arrancar
		// vuelve a la cola (RequeueRunningCatalogSyncJobs).
		return true, time.Time{}
	}

	status, lastError := "done", sql.NullString{}
	var pausedUntil time.Time
	if err != nil {
		status, lastError = "failed", sql.NullString{String: err.Error(), Valid: true}
		var pause *pauseError
		if errors.As(err, &pause) {
			pausedUntil = pause.until
		}
		log.Printf("sincronización de discografías: artista %s: %v", job.ArtistID, err)
	}
	fctx, fcancel := persistContext(ctx)
	defer fcancel()
	if err := w.jobs.FinishCatalogSyncJob(fctx, sqlc.FinishCatalogSyncJobParams{ID: job.ID, Status: status, LastError: lastError}); err != nil {
		log.Printf("sincronización de discografías: cerrar %s: %v", job.ID, err)
	}
	return true, pausedUntil
}

// sync sincroniza la discografía completa del artista.
func (w *DiscographySyncWorker) sync(ctx context.Context, artistID uuid.UUID) error {
	artist, err := w.catalog.GetArtist(ctx, sqlc.GetArtistParams{ID: artistID})
	if err != nil {
		return fmt.Errorf("leer artista: %w", err)
	}

	spotifyID := artist.SpotifyID.String
	if !artist.SpotifyID.Valid {
		if err := w.call(ctx, func() error {
			var err error
			spotifyID, err = w.resolver.Resolve(ctx, artist)
			return err
		}); err != nil {
			return fmt.Errorf("identificar al artista en Spotify: %w", err)
		}
	}

	// Foto, géneros y popularidad. Un fallo aquí no detiene el resto.
	if !artist.ImageUrl.Valid && artistEnrichable(spotifyID, artist.Enriched, artist.EnrichAttempts) {
		if err := w.call(ctx, func() error {
			_, err := w.enricher.EnrichArtist(ctx, spotifyID)
			return err
		}); err != nil {
			var pause *pauseError
			if errors.As(err, &pause) {
				return err
			}
			log.Printf("sincronización de discografías: foto de %s: %v", artistID, err)
		}
	}

	// Todos los álbumes y sencillos (Spotify pagina de 10 en 10).
	var albums []domain.ImportedAlbum
	if err := w.call(ctx, func() error {
		var err error
		albums, err = w.provider.ArtistAlbums(ctx, spotifyID, maxDiscographyAlbums)
		return err
	}); err != nil {
		return fmt.Errorf("pedir álbumes: %w", err)
	}
	if _, err := w.importer.ImportAlbums(ctx, albums); err != nil {
		return fmt.Errorf("guardar álbumes: %w", err)
	}
	if err := w.catalog.MarkArtistAlbumsSynced(ctx, artistID); err != nil {
		return fmt.Errorf("marcar álbumes: %w", err)
	}

	// Pistas de cada álbum que aún no las tenga todas (los ya completos no
	// gastan llamadas).
	pending, err := w.catalog.ListAlbumsToFillByArtist(ctx, sqlc.ListAlbumsToFillByArtistParams{ArtistID: artistID, MaxResults: maxDiscographyAlbums})
	if err != nil {
		return fmt.Errorf("listar álbumes por completar: %w", err)
	}
	failed := 0
	var lastErr error
	for _, al := range pending {
		err := w.call(ctx, func() error { return w.fillAlbum(ctx, al.ID, al.SpotifyID.String) })
		var pause *pauseError
		switch {
		case errors.As(err, &pause), ctx.Err() != nil:
			if err == nil {
				err = ctx.Err()
			}
			return fmt.Errorf("sincronización interrumpida (lo importado se conserva): %w", err)
		case err != nil:
			failed++
			lastErr = err
			log.Printf("sincronización de discografías: álbum %s: %v", al.SpotifyID.String, err)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d de %d álbumes sin completar; el último error: %w", failed, len(pending), lastErr)
	}
	return w.catalog.MarkArtistTracksSynced(ctx, artistID)
}

// fillAlbum importa las pistas del álbum con el embedding diferido y lo
// marca como completo. Un álbum que ya no existe en Spotify también se marca.
func (w *DiscographySyncWorker) fillAlbum(ctx context.Context, albumID uuid.UUID, spotifyID string) error {
	_, tracks, err := w.provider.AlbumWithTracks(ctx, spotifyID)
	if errors.Is(err, domain.ErrNotFound) {
		return w.catalog.MarkAlbumTracksSynced(ctx, albumID)
	}
	if err != nil {
		return err
	}
	if _, err := w.importer.ImportTracksDeferred(ctx, tracks); err != nil {
		return fmt.Errorf("guardar pistas: %w", err)
	}
	return w.catalog.MarkAlbumTracksSynced(ctx, albumID)
}

// call ejecuta fn y, si Spotify pide esperar (429 con Retry-After), espera
// y reintenta hasta 3 veces. Una espera mayor que MaxPause devuelve un
// *pauseError sin esperar.
func (w *DiscographySyncWorker) call(ctx context.Context, fn func() error) error {
	var err error
	for range 3 {
		err = fn()
		var ra ports.RetryAfterError
		if !errors.As(err, &ra) || ra.RetryAfter() <= 0 {
			return err
		}
		if ra.RetryAfter() > w.cfg.MaxPause {
			return &pauseError{until: w.now().Add(ra.RetryAfter()), err: err}
		}
		if serr := w.sleep(ctx, ra.RetryAfter()); serr != nil {
			return serr
		}
	}
	return err
}

// sleepCtx espera d o hasta que ctx se cancele.
func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
