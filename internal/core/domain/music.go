package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Errores del catálogo musical. Los handlers los traducen a HTTP.
var (
	// ErrNotFound: la canción, el artista o el álbum no existe.
	ErrNotFound = errors.New("music: no encontrado")
	// ErrMusicProviderUnavailable: no hay resultados locales y Spotify no
	// está configurado o falló.
	ErrMusicProviderUnavailable = errors.New("music: proveedor de música no disponible")
	// ErrArtistNotOnSpotify: un artista del CSV sin spotify_id que no se
	// pudo identificar en Spotify con sus canciones (CAT-01). 409.
	ErrArtistNotOnSpotify = errors.New("music: no se pudo identificar al artista en Spotify")
	// ErrCatalogSyncUnavailable: la sincronización de discografías necesita
	// Spotify (SPOTIFY_CLIENT_ID/SECRET) y no está configurado. 503.
	ErrCatalogSyncUnavailable = errors.New("music: la sincronización con Spotify no está disponible")
)

// SyncQueueFullError: la cola de sincronizaciones está llena (CAT-01). 503
// con Retry-After.
type SyncQueueFullError struct {
	RetryAfter time.Duration
}

func (e *SyncQueueFullError) Error() string {
	return "music: la cola de sincronizaciones está llena"
}

// Estados de la discografía de un artista (ArtistDetail.discography, CAT-01).
const (
	DiscographyIdle    = "idle"    // nunca se sincronizó completa
	DiscographySyncing = "syncing" // en cola o en curso
	DiscographyDone    = "done"    // la última terminó bien
	DiscographyFailed  = "failed"  // la última falló (lo importado se conserva)
)

// Respuestas de POST /music/artists/{id}/sync.
const (
	SyncQueued  = "queued"  // en cola (nueva o ya estaba)
	SyncRunning = "syncing" // en curso
	SyncFresh   = "fresh"   // sincronizada hace menos de 7 días: no se hace nada
)

// DiscographyStatus es el estado de la sincronización completa de la
// discografía de un artista. SyncedAt es cuándo terminó la última exitosa.
type DiscographyStatus struct {
	Status   string     `json:"status"`
	SyncedAt *time.Time `json:"synced_at"`
}

// Tipos de entidad que admite la búsqueda.
const (
	SearchTypeTrack  = "track"
	SearchTypeArtist = "artist"
	SearchTypeAlbum  = "album"
)

// Origen de los resultados de búsqueda.
const (
	SourceLocalCache      = "local_cache"
	SourceSpotifyFallback = "spotify_fallback"
)

// SearchResult es la respuesta de GET /music/search. Results contiene
// []Track, []Artist o []Album según Type.
type SearchResult struct {
	Source  string `json:"source"`
	Query   string `json:"query"`
	Type    string `json:"type"`
	Count   int    `json:"count"`
	Results any    `json:"results"`
}

// Track es una canción en listados (búsqueda, discografía, pistas de un
// álbum, Inicio) y en el detalle. AlbumImageURL es la portada y
// ArtistImageURL la foto del artista principal; son nil si aún no se
// conocen. Ratings va en el detalle y en los listados; el resumen de una
// reseña (target.summary) sale sin él.
//
// PreviewURL es el enlace estable de la vista previa de 30 s (PLAY-01):
// GET /music/tracks/{id}/preview redirige al MP3 de Deezer. Es nil si la
// canción no tiene ISRC o Deezer no la tiene. HasPreview es lo que dice el
// catálogo; el servicio arma PreviewURL con él (ver services.PreviewLinks).
type Track struct {
	ID               int32        `json:"id"`
	SpotifyID        string       `json:"spotify_id"`
	TrackName        string       `json:"track_name"`
	ArtistName       string       `json:"artist_name"`
	AlbumTitle       *string      `json:"album_title,omitempty"`
	AlbumImageURL    *string      `json:"album_image_url"`
	ArtistImageURL   *string      `json:"artist_image_url"`
	Year             *int32       `json:"year"`
	Genre            *string      `json:"genre"`
	Popularity       *int32       `json:"popularity"`
	DurationMs       *int32       `json:"duration_ms"`
	HasEmbedding     bool         `json:"has_embedding"`
	PendingEmbedding bool         `json:"pending_embedding"`
	Ratings          *RatingStats `json:"ratings,omitempty"`
	PreviewURL       *string      `json:"preview_url"`
	HasPreview       bool         `json:"-"`
}

// TrackDetail es la respuesta de GET /music/tracks/{id}.
type TrackDetail struct {
	Track
	ArtistID      *uuid.UUID     `json:"artist_id"`
	AlbumID       *uuid.UUID     `json:"album_id"`
	ISRC          *string        `json:"isrc"`
	AudioFeatures *AudioFeatures `json:"audio_features"`
}

// AudioFeatures son los atributos acústicos de una canción. Los campos nil
// no están disponibles (p. ej. FreqBlog no mide speechiness ni liveness).
type AudioFeatures struct {
	Danceability     *float64 `json:"danceability"`
	Energy           *float64 `json:"energy"`
	Key              *int32   `json:"key"`
	Loudness         *float64 `json:"loudness"`
	Mode             *int32   `json:"mode"`
	Speechiness      *float64 `json:"speechiness"`
	Acousticness     *float64 `json:"acousticness"`
	Instrumentalness *float64 `json:"instrumentalness"`
	Liveness         *float64 `json:"liveness"`
	Valence          *float64 `json:"valence"`
	Tempo            *float64 `json:"tempo"`
	TimeSignature    *int32   `json:"time_signature"`
}

// Artist es un artista del catálogo. Ratings se llena en el detalle y en
// los listados (no en target.summary).
type Artist struct {
	ID         uuid.UUID    `json:"id"`
	SpotifyID  *string      `json:"spotify_id"`
	Name       string       `json:"name"`
	Genres     []string     `json:"genres"`
	Popularity *int32       `json:"popularity"`
	ImageURL   *string      `json:"image_url"`
	CreatedAt  time.Time    `json:"created_at"`
	Ratings    *RatingStats `json:"ratings,omitempty"`
	// ReleasesCount y TracksCount son los lanzamientos y las canciones del
	// artista en el catálogo de Junkbox; solo en GET /music/artists/{id}
	// (ART-01).
	ReleasesCount *int64 `json:"releases_count,omitempty"`
	TracksCount   *int64 `json:"tracks_count,omitempty"`
	// Discography solo se llena en GET /music/artists/{id} (CAT-01), y solo
	// si Spotify está configurado.
	Discography *DiscographyStatus `json:"discography,omitempty"`
}

// Album es un álbum del catálogo. Tracks solo se llena en el detalle;
// Ratings, en el detalle y en los listados (no en target.summary).
type Album struct {
	ID          uuid.UUID    `json:"id"`
	SpotifyID   *string      `json:"spotify_id"`
	Title       string       `json:"title"`
	ArtistID    *uuid.UUID   `json:"artist_id"`
	ArtistName  string       `json:"artist_name"`
	ReleaseYear *int32       `json:"release_year"`
	AlbumType   string       `json:"album_type"`
	ImageURL    *string      `json:"image_url"`
	TotalTracks int32        `json:"total_tracks"`
	CreatedAt   time.Time    `json:"created_at"`
	Tracks      []Track      `json:"tracks,omitempty"`
	Ratings     *RatingStats `json:"ratings,omitempty"`
}

// --- Entidades importadas desde Spotify (entrada de CatalogImporter) ---

// ImportedArtist es un artista tal como llega de Spotify. Los artistas
// simplificados (dentro de una canción o álbum) no traen géneros,
// popularidad ni imagen.
type ImportedArtist struct {
	SpotifyID  string
	Name       string
	Genres     []string
	Popularity *int32
	ImageURL   *string
}

// ImportedAlbum es un álbum tal como llega de Spotify.
type ImportedAlbum struct {
	SpotifyID   string
	Title       string
	Artist      ImportedArtist
	ReleaseYear *int32
	AlbumType   string
	ImageURL    *string
	TotalTracks int32
}

// ImportedTrack es una canción tal como llega de Spotify.
type ImportedTrack struct {
	SpotifyID  string
	Name       string
	Artist     ImportedArtist // artista principal
	Album      ImportedAlbum
	ISRC       *string
	Popularity *int32
	DurationMs *int32
	// DiscNumber y TrackNumber ordenan las pistas dentro del álbum.
	DiscNumber  *int32
	TrackNumber *int32
}

// ImportedSong es una canción ya persistida por CatalogImporter, con lo
// necesario para responder, para encolarla en el worker de embeddings y
// para decidir si hay que pedir la imagen de su artista.
type ImportedSong struct {
	Track
	ISRC                 *string
	EmbeddingAttempts    int32
	ArtistSpotifyID      string
	ArtistEnriched       bool
	ArtistEnrichAttempts int32
}

// --- Enriquecimiento con Spotify ---

// Tipos de EnrichmentJob.
const (
	// EnrichArtist pide GET /v1/artists/{id} para obtener la imagen.
	EnrichArtist = "artist"
	// EnrichTrack enlaza una canción del CSV con su álbum y artista
	// (GET /v1/tracks/{id}).
	EnrichTrack = "track"
)

// EnrichmentJob es un artista o una canción que le falta información de
// Spotify. SpotifyID es el ID del artista o de la canción según Kind.
type EnrichmentJob struct {
	Kind      string
	SpotifyID string
}

// --- Worker de embeddings ---

// EmbeddingJob es una canción pendiente de embedding. Se consulta a
// FreqBlog por ISRC si existe (más fiable) o por el Spotify ID.
type EmbeddingJob struct {
	TrackID  string
	ISRC     string
	Attempts int32
}

// LookupID devuelve el identificador con el que se consulta a FreqBlog.
func (j EmbeddingJob) LookupID() string {
	if j.ISRC != "" {
		return j.ISRC
	}
	return j.TrackID
}
