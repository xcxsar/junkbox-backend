package httpapi

import (
	"errors"
	"log"
	"net/http"
	"net/url"

	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/dto"
	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/middleware"
	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

// SpotifyHandler expone la vinculación de la cuenta de Spotify (SPOT-01).
// Con svc nil (vinculación sin configurar) las rutas responden 503 y el
// callback redirige con reason=failed.
type SpotifyHandler struct {
	svc *services.SpotifyLinkService
	// settingsURL es {FRONTEND_URL}/configuracion, adonde vuelve el callback.
	settingsURL string
}

// NewSpotifyHandler crea el handler. svc puede ser nil.
func NewSpotifyHandler(svc *services.SpotifyLinkService, frontendURL string) *SpotifyHandler {
	return &SpotifyHandler{svc: svc, settingsURL: frontendURL + "/configuracion"}
}

// Link: GET /api/v1/spotify/link → 200 { authorize_url }. El frontend
// navega a esa URL; Spotify vuelve al callback.
func (h *SpotifyHandler) Link(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authorized(w, r)
	if !ok {
		return
	}
	authorizeURL, err := h.svc.StartLink(r.Context(), claims.UserID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, dto.SpotifyLinkResponse{AuthorizeURL: authorizeURL})
}

// Callback: GET /api/v1/spotify/callback?code=&state= (o ?error=&state=).
// Es pública: llega desde Spotify por redirección del navegador, sin
// Bearer; el usuario se identifica por el state. Siempre redirige a
// {FRONTEND_URL}/configuracion?spotify=linked o
// ?spotify=error&reason=denied|expired|already_linked|not_allowed|failed.
func (h *SpotifyHandler) Callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	reason := ""
	if h.svc == nil {
		reason = "failed"
	} else {
		err := h.svc.CompleteLink(r.Context(), services.CallbackInput{
			State: q.Get("state"),
			Code:  q.Get("code"),
			Error: q.Get("error"),
		})
		reason = callbackReason(err)
	}

	params := url.Values{"spotify": {"linked"}}
	if reason != "" {
		params = url.Values{"spotify": {"error"}, "reason": {reason}}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, h.settingsURL+"?"+params.Encode(), http.StatusFound)
}

// callbackReason traduce el resultado del callback al parámetro reason.
func callbackReason(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, domain.ErrSpotifyAuthDenied):
		return "denied"
	case errors.Is(err, domain.ErrSpotifyStateInvalid):
		return "expired"
	case errors.Is(err, domain.ErrSpotifyAccountTaken):
		return "already_linked"
	case errors.Is(err, domain.ErrSpotifyUserNotAllowed):
		return "not_allowed"
	default:
		log.Printf("spotify: callback: %v", err)
		return "failed"
	}
}

// Token: GET /api/v1/spotify/token → 200 { access_token, expires_in }.
func (h *SpotifyHandler) Token(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authorized(w, r)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	token, err := h.svc.Token(r.Context(), claims.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no tienes una cuenta de Spotify vinculada")
			return
		}
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, token)
}

// Unlink: DELETE /api/v1/spotify/link → 204, también si no había cuenta.
func (h *SpotifyHandler) Unlink(w http.ResponseWriter, r *http.Request) {
	claims, ok := h.authorized(w, r)
	if !ok {
		return
	}
	if err := h.svc.Unlink(r.Context(), claims.UserID); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// authorized lee los claims y responde 503 si la vinculación no está
// configurada.
func (h *SpotifyHandler) authorized(w http.ResponseWriter, r *http.Request) (*domain.AccessClaims, bool) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return nil, false
	}
	if h.svc == nil {
		writeServiceError(w, domain.ErrSpotifyLinkDisabled)
		return nil, false
	}
	return claims, true
}
