package httpapi

import (
	"net/http"

	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/dto"
	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/middleware"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

// PreferencesHandler expone las preferencias del usuario autenticado
// (PREF-01). Sus rutas requieren AuthMiddleware.
type PreferencesHandler struct {
	prefs *services.PreferencesService
}

// NewPreferencesHandler crea el handler.
func NewPreferencesHandler(prefs *services.PreferencesService) *PreferencesHandler {
	return &PreferencesHandler{prefs: prefs}
}

// Get: GET /api/v1/users/me/preferences
func (h *PreferencesHandler) Get(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	prefs, err := h.prefs.Get(r.Context(), claims.UserID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}

// Update: PATCH /api/v1/users/me/preferences. Solo cambia lo enviado.
func (h *PreferencesHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	var req dto.UpdatePreferencesRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	var in services.PreferencesUpdate
	var msg string
	if in.RecommendationFrequency, msg = requiredString(req.RecommendationFrequency, "recommendation_frequency"); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	prefs, err := h.prefs.Update(r.Context(), claims.UserID, in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}
