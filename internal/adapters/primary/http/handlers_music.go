package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/middleware"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

// MusicHandler expone la búsqueda y el detalle del catálogo musical. Todas
// sus rutas requieren AuthMiddleware.
type MusicHandler struct {
	music *services.MusicService
}

// NewMusicHandler crea el handler.
func NewMusicHandler(music *services.MusicService) *MusicHandler {
	return &MusicHandler{music: music}
}

// Search: GET /api/v1/music/search?q=&type=&limit=
func (h *MusicHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, ok := parseLimit(w, q.Get("limit"), services.MaxSearchLimit)
	if !ok {
		return
	}

	result, err := h.music.Search(r.Context(), q.Get("q"), q.Get("type"), limit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// parseLimit lee el parámetro limit (vacío → 0, el default del servicio).
// Un limit=0 explícito se rechaza aquí porque el servicio lo tomaría como
// el default; el resto del rango lo valida el servicio. Si devuelve false
// ya respondió 400.
func parseLimit(w http.ResponseWriter, raw string, maxLimit int) (int, bool) {
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "limit debe ser un entero")
		return 0, false
	}
	if n == 0 {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("limit debe estar entre 1 y %d", maxLimit))
		return 0, false
	}
	return n, true
}

// Track: GET /api/v1/music/tracks/{id} (id local o ID de Spotify)
func (h *MusicHandler) Track(w http.ResponseWriter, r *http.Request) {
	track, err := h.music.GetTrack(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, track)
}

// Artist: GET /api/v1/music/artists/{id} (UUID local o ID de Spotify)
func (h *MusicHandler) Artist(w http.ResponseWriter, r *http.Request) {
	artist, err := h.music.GetArtist(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, artist)
}

// SyncArtist: POST /api/v1/music/artists/{id}/sync (CAT-01). Encola la
// sincronización completa de la discografía y responde 202 con su estado:
// queued, syncing o fresh (sincronizada hace menos de 7 días).
func (h *MusicHandler) SyncArtist(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	status, err := h.music.RequestArtistSync(r.Context(), chi.URLParam(r, "id"), claims.UserID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": status})
}

// listResponse es la respuesta de los listados de la discografía.
type listResponse struct {
	Count   int `json:"count"`
	Results any `json:"results"`
}

// ArtistTracks: GET /api/v1/music/artists/{id}/tracks?limit=
func (h *MusicHandler) ArtistTracks(w http.ResponseWriter, r *http.Request) {
	limit, ok := parseLimit(w, r.URL.Query().Get("limit"), services.MaxSearchLimit)
	if !ok {
		return
	}
	tracks, err := h.music.ArtistTracks(r.Context(), chi.URLParam(r, "id"), limit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, listResponse{Count: len(tracks), Results: tracks})
}

// ArtistAlbums: GET /api/v1/music/artists/{id}/albums?limit=
func (h *MusicHandler) ArtistAlbums(w http.ResponseWriter, r *http.Request) {
	limit, ok := parseLimit(w, r.URL.Query().Get("limit"), services.MaxSearchLimit)
	if !ok {
		return
	}
	albums, err := h.music.ArtistAlbums(r.Context(), chi.URLParam(r, "id"), limit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, listResponse{Count: len(albums), Results: albums})
}

// Album: GET /api/v1/music/albums/{id} (UUID local o ID de Spotify), con
// sus pistas.
func (h *MusicHandler) Album(w http.ResponseWriter, r *http.Request) {
	album, err := h.music.GetAlbum(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, album)
}
