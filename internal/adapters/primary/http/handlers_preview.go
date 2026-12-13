package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

// PreviewHandler expone la vista previa de 30 s (PLAY-01). Su ruta es
// pública: el elemento <audio> del navegador no envía Authorization.
type PreviewHandler struct {
	previews *services.PreviewService
}

// NewPreviewHandler crea el handler.
func NewPreviewHandler(previews *services.PreviewService) *PreviewHandler {
	return &PreviewHandler{previews: previews}
}

// Preview: GET|HEAD /api/v1/music/tracks/{id}/preview (id local o ID de
// Spotify). Redirige (302) al MP3 de Deezer, cuyo enlace caduca: la
// redirección no se guarda en caché. 404 si la canción no existe o no tiene
// vista previa; 503 con Retry-After si Deezer no responde.
func (h *PreviewHandler) Preview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	target, err := h.previews.Resolve(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}
