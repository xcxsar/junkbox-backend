package ports

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// CatalogStore son las queries de lectura del catálogo musical.
type CatalogStore interface {
	SearchTracksTrigram(ctx context.Context, arg sqlc.SearchTracksTrigramParams) ([]sqlc.SearchTracksTrigramRow, error)
	SearchArtistsTrigram(ctx context.Context, arg sqlc.SearchArtistsTrigramParams) ([]sqlc.SearchArtistsTrigramRow, error)
	SearchAlbumsTrigram(ctx context.Context, arg sqlc.SearchAlbumsTrigramParams) ([]sqlc.SearchAlbumsTrigramRow, error)
	GetTrack(ctx context.Context, arg sqlc.GetTrackParams) (sqlc.GetTrackRow, error)
	GetArtist(ctx context.Context, arg sqlc.GetArtistParams) (sqlc.GetArtistRow, error)
	GetAlbum(ctx context.Context, arg sqlc.GetAlbumParams) (sqlc.GetAlbumRow, error)
	ListTracksByAlbum(ctx context.Context, albumID *uuid.UUID) ([]sqlc.ListTracksByAlbumRow, error)
	// Discografía de un artista (SEARCH-02).
	ListTracksByArtist(ctx context.Context, arg sqlc.ListTracksByArtistParams) ([]sqlc.ListTracksByArtistRow, error)
	ListAlbumsByArtist(ctx context.Context, arg sqlc.ListAlbumsByArtistParams) ([]sqlc.ListAlbumsByArtistRow, error)
	ListAlbumsToFillByArtist(ctx context.Context, arg sqlc.ListAlbumsToFillByArtistParams) ([]sqlc.ListAlbumsToFillByArtistRow, error)
	MarkArtistAlbumsSynced(ctx context.Context, id uuid.UUID) error
	MarkArtistTracksSynced(ctx context.Context, id uuid.UUID) error
	MarkAlbumTracksSynced(ctx context.Context, id uuid.UUID) error
	// UndeferSongEmbedding pasa a pendiente el embedding de una canción
	// diferida por la sincronización completa (CAT-01). sql.ErrNoRows si no
	// estaba diferida.
	UndeferSongEmbedding(ctx context.Context, id int32) (sqlc.UndeferSongEmbeddingRow, error)
	// Reparto de votos por media estrella de un objetivo (RATE-01).
	GetSongRatingDistribution(ctx context.Context, songID sql.NullInt32) ([]sqlc.GetSongRatingDistributionRow, error)
	GetAlbumRatingDistribution(ctx context.Context, albumID *uuid.UUID) ([]sqlc.GetAlbumRatingDistributionRow, error)
	GetArtistRatingDistribution(ctx context.Context, artistID *uuid.UUID) ([]sqlc.GetArtistRatingDistributionRow, error)
	// Lanzamientos y canciones del artista en el catálogo (ART-01).
	GetArtistCatalogCounts(ctx context.Context, artistID uuid.UUID) (sqlc.GetArtistCatalogCountsRow, error)
}

// ArtistResolveStore son las queries para resolver el spotify_id de un
// artista del CSV a partir de sus canciones (CAT-01).
type ArtistResolveStore interface {
	ListArtistSongsForResolve(ctx context.Context, arg sqlc.ListArtistSongsForResolveParams) ([]sql.NullString, error)
	SetArtistSpotifyID(ctx context.Context, arg sqlc.SetArtistSpotifyIDParams) (int64, error)
	MarkArtistResolveFailed(ctx context.Context, arg sqlc.MarkArtistResolveFailedParams) error
}

// CatalogSyncStore es la cola de sincronizaciones completas de
// discografías (catalog_sync_jobs, CAT-01).
type CatalogSyncStore interface {
	InsertCatalogSyncJob(ctx context.Context, arg sqlc.InsertCatalogSyncJobParams) (uuid.UUID, error)
	GetArtistSyncState(ctx context.Context, artistID uuid.UUID) (sqlc.GetArtistSyncStateRow, error)
	CountActiveCatalogSyncJobs(ctx context.Context) (int64, error)
	CountUserCatalogSyncJobsSince(ctx context.Context, arg sqlc.CountUserCatalogSyncJobsSinceParams) (sqlc.CountUserCatalogSyncJobsSinceRow, error)
	ClaimNextCatalogSyncJob(ctx context.Context) (sqlc.ClaimNextCatalogSyncJobRow, error)
	FinishCatalogSyncJob(ctx context.Context, arg sqlc.FinishCatalogSyncJobParams) error
	RequeueRunningCatalogSyncJobs(ctx context.Context) (int64, error)
}

// CatalogImporter persiste en una sola transacción lo que devuelve Spotify
// (artistas → álbumes → canciones). Si algo falla no queda nada a medias.
// Devuelve las entidades ya persistidas, en el mismo orden de entrada.
type CatalogImporter interface {
	ImportTracks(ctx context.Context, tracks []domain.ImportedTrack) ([]domain.ImportedSong, error)
	// ImportTracksDeferred importa sin dejar pendiente el embedding de las
	// canciones nuevas (sincronización completa, CAT-01).
	ImportTracksDeferred(ctx context.Context, tracks []domain.ImportedTrack) ([]domain.ImportedSong, error)
	ImportArtists(ctx context.Context, artists []domain.ImportedArtist) ([]domain.Artist, error)
	ImportAlbums(ctx context.Context, albums []domain.ImportedAlbum) ([]domain.Album, error)
}

// MusicProvider busca en un catálogo externo (Spotify).
type MusicProvider interface {
	SearchTracks(ctx context.Context, query string, limit int) ([]domain.ImportedTrack, error)
	SearchArtists(ctx context.Context, query string, limit int) ([]domain.ImportedArtist, error)
	SearchAlbums(ctx context.Context, query string, limit int) ([]domain.ImportedAlbum, error)
	// ArtistAlbums devuelve hasta limit álbumes y sencillos del artista,
	// del más reciente al más antiguo (SEARCH-02).
	ArtistAlbums(ctx context.Context, artistID string, limit int) ([]domain.ImportedAlbum, error)
	// AlbumWithTracks devuelve el álbum y todas sus pistas.
	AlbumWithTracks(ctx context.Context, albumID string) (domain.ImportedAlbum, []domain.ImportedTrack, error)
}

// MusicMetadataProvider obtiene una entidad del catálogo externo por su ID
// (Spotify). Si no existe, devuelve un error que envuelve domain.ErrNotFound.
type MusicMetadataProvider interface {
	GetArtist(ctx context.Context, id string) (domain.ImportedArtist, error)
	GetTrack(ctx context.Context, id string) (domain.ImportedTrack, error)
}

// EnrichmentStore son las queries del enriquecimiento con Spotify. Los
// filtros los usa solo el worker de respaldo.
type EnrichmentStore interface {
	UpdateArtistEnrichment(ctx context.Context, arg sqlc.UpdateArtistEnrichmentParams) (sql.NullString, error)
	MarkArtistEnrichmentFailed(ctx context.Context, arg sqlc.MarkArtistEnrichmentFailedParams) error
	MarkSongLinkFailed(ctx context.Context, arg sqlc.MarkSongLinkFailedParams) error
	FilterArtistsForEnrichment(ctx context.Context, arg sqlc.FilterArtistsForEnrichmentParams) ([]sql.NullString, error)
	FilterSongsForLinking(ctx context.Context, arg sqlc.FilterSongsForLinkingParams) ([]sql.NullString, error)
}

// EnrichmentQueue recibe lo que la búsqueda no alcanzó a completar dentro
// de su presupuesto. No debe bloquear.
type EnrichmentQueue interface {
	Enqueue(jobs ...domain.EnrichmentJob)
}

// AudioFeaturesProvider obtiene audio features por ISRC o Spotify ID
// (FreqBlog). Los IDs que no se resuelven no aparecen en el mapa. Un error
// significa que el proveedor no respondió (credencial, cuota, red); si
// implementa RetryAfterError, indica cuánto esperar.
type AudioFeaturesProvider interface {
	GetAudioFeatures(ctx context.Context, ids []string) (map[string]*domain.AudioFeatures, error)
}

// RetryAfterError lo implementan los errores de un proveedor que pide
// esperar antes de reintentar (HTTP 429 con Retry-After).
type RetryAfterError interface {
	error
	RetryAfter() time.Duration
}

// EmbeddingStore son las queries del worker de embeddings.
type EmbeddingStore interface {
	ListPendingEmbeddingTracks(ctx context.Context, arg sqlc.ListPendingEmbeddingTracksParams) ([]sqlc.ListPendingEmbeddingTracksRow, error)
	UpdateSongAudioFeaturesAndEmbedding(ctx context.Context, arg sqlc.UpdateSongAudioFeaturesAndEmbeddingParams) (int64, error)
	MarkEmbeddingAttemptFailed(ctx context.Context, arg sqlc.MarkEmbeddingAttemptFailedParams) error
	GetCatalogFeatureMedians(ctx context.Context) (sqlc.GetCatalogFeatureMediansRow, error)
}

// EmbeddingQueue recibe las canciones recién importadas que necesitan
// embedding. No debe bloquear.
type EmbeddingQueue interface {
	Enqueue(jobs ...domain.EmbeddingJob)
}

// PreviewProvider resuelve la vista previa de 30 s de una canción (Deezer,
// PLAY-01). Devuelve domain.ErrPreviewNotFound si la canción no existe en
// el proveedor o no tiene vista previa (definitivo); cualquier otro error
// es temporal (red, 5xx, cuota) y, si implementa RetryAfterError, indica
// cuánto esperar.
type PreviewProvider interface {
	PreviewByISRC(ctx context.Context, isrc string) (domain.Preview, error)
	PreviewByID(ctx context.Context, deezerID int64) (domain.Preview, error)
}

// PreviewStore son las queries de la caché de vistas previas.
type PreviewStore interface {
	GetTrackPreview(ctx context.Context, arg sqlc.GetTrackPreviewParams) (sqlc.GetTrackPreviewRow, error)
	SaveTrackPreview(ctx context.Context, arg sqlc.SaveTrackPreviewParams) error
	MarkTrackPreviewNotFound(ctx context.Context, id int32) error
}
