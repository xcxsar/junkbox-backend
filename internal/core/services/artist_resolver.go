package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// Resolución del spotify_id de un artista del CSV (CAT-01).
const (
	// resolveSongs es cuántas canciones del artista se prueban, de la más
	// popular a la menos.
	resolveSongs = 3
	// resolveNoMatchRetry es cuándo se vuelve a intentar si ninguna canción
	// es del artista (o no tiene canciones con track_id).
	resolveNoMatchRetry = 7 * 24 * time.Hour
	// resolveRetryBase es la base del backoff ante un error de Spotify:
	// base·2^intentos, hasta resolveNoMatchRetry.
	resolveRetryBase = 30 * time.Second
)

// ArtistResolver identifica en Spotify a un artista del CSV que no tiene
// spotify_id. Las canciones del CSV sí traen su track_id de Spotify: se pide
// GET /v1/tracks/{track_id} de sus canciones más populares y se toma el
// artista principal de la primera cuyo nombre coincida (sin distinguir
// mayúsculas ni tildes). La canción usada queda además enlazada con su
// álbum. Sin buscar por nombre, que en SEARCH-02 resultó ruidoso.
type ArtistResolver struct {
	provider ports.MusicMetadataProvider
	store    ports.ArtistResolveStore
	importer ports.CatalogImporter
	now      func() time.Time
}

// NewArtistResolver crea el resolvedor.
func NewArtistResolver(provider ports.MusicMetadataProvider, store ports.ArtistResolveStore, importer ports.CatalogImporter) *ArtistResolver {
	return &ArtistResolver{provider: provider, store: store, importer: importer, now: time.Now}
}

// Resolve devuelve el spotify_id del artista, resolviéndolo si falta.
// Devuelve domain.ErrArtistNotOnSpotify si no se pudo (o si un intento
// anterior falló y aún no toca reintentar) y el error de Spotify si falló
// la llamada (con el siguiente intento programado con backoff).
func (r *ArtistResolver) Resolve(ctx context.Context, artist sqlc.GetArtistRow) (string, error) {
	if artist.SpotifyID.Valid {
		return artist.SpotifyID.String, nil
	}
	if artist.SpotifyResolveNextAt.Valid && artist.SpotifyResolveNextAt.Time.After(r.now()) {
		return "", domain.ErrArtistNotOnSpotify
	}

	songs, err := r.store.ListArtistSongsForResolve(ctx, sqlc.ListArtistSongsForResolveParams{ArtistID: artist.ID, MaxResults: resolveSongs})
	if err != nil {
		return "", fmt.Errorf("music: canciones del artista %s: %w", artist.ID, err)
	}
	want := normalizeName(artist.Name)
	for _, song := range songs {
		trackID := song.String
		t, err := r.provider.GetTrack(ctx, trackID)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			// Un corte por tiempo o un 429 no cuentan como intento fallido:
			// no dicen nada del artista.
			if providerFailure(ctx, err) {
				r.markFailed(ctx, artist, r.backoff(artist.SpotifyResolveAttempts))
			}
			return "", err
		}
		if t.Artist.SpotifyID == "" || normalizeName(t.Artist.Name) != want {
			continue
		}

		wctx, cancel := persistContext(ctx)
		defer cancel()
		_, err = r.store.SetArtistSpotifyID(wctx, sqlc.SetArtistSpotifyIDParams{ID: artist.ID, SpotifyID: nullString(t.Artist.SpotifyID)})
		if isUniqueViolation(err) {
			// Otro artista del catálogo ya tiene ese ID (un homónimo creado
			// desde Spotify con otra grafía). Fusionarlos queda fuera de
			// alcance.
			log.Printf("music: el spotify_id %s del artista %s ya pertenece a otro artista", t.Artist.SpotifyID, artist.ID)
			r.markFailed(ctx, artist, resolveNoMatchRetry)
			return "", domain.ErrArtistNotOnSpotify
		}
		if err != nil {
			return "", fmt.Errorf("music: guardar spotify_id del artista %s: %w", artist.ID, err)
		}
		// Se aprovecha la llamada: la canción queda enlazada con su álbum
		// (se guarda bajo el ID pedido, como en LinkTrack).
		t.SpotifyID = trackID
		if _, err := r.importer.ImportTracks(wctx, []domain.ImportedTrack{t}); err != nil {
			log.Printf("music: enlazar la canción %s al resolver el artista: %v", trackID, err)
		}
		return t.Artist.SpotifyID, nil
	}

	r.markFailed(ctx, artist, resolveNoMatchRetry)
	return "", domain.ErrArtistNotOnSpotify
}

func (r *ArtistResolver) backoff(attempts int32) time.Duration {
	d := resolveRetryBase << min(attempts, 20)
	return min(d, resolveNoMatchRetry)
}

func (r *ArtistResolver) markFailed(ctx context.Context, artist sqlc.GetArtistRow, retry time.Duration) {
	wctx, cancel := persistContext(ctx)
	defer cancel()
	if err := r.store.MarkArtistResolveFailed(wctx, sqlc.MarkArtistResolveFailedParams{ID: artist.ID, RetryInSeconds: retry.Seconds()}); err != nil {
		log.Printf("music: registrar intento de resolver el artista %s: %v", artist.ID, err)
	}
}

// normalizeName compara nombres de artista sin mayúsculas, tildes ni
// espacios repetidos ("Beyoncé" = "beyonce").
func normalizeName(name string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(name)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
