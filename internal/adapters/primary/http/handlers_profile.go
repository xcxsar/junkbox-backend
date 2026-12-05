package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/dto"
	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/middleware"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

// Mensajes de respuesta del cambio de correo.
const (
	msgEmailChangeRequested = "Te enviamos un enlace a %s para confirmar el cambio."
	msgEmailChanged         = "Correo actualizado. Inicia sesión de nuevo."
)

// ProfileHandler expone la edición del perfil propio (USER-01). PATCH
// /users/me y POST /users/me/email requieren AuthMiddleware; la
// confirmación del correo se autentica con el token del enlace.
type ProfileHandler struct {
	profile *services.ProfileService
	account *services.AccountEmailService
}

// NewProfileHandler crea el handler.
func NewProfileHandler(profile *services.ProfileService, account *services.AccountEmailService) *ProfileHandler {
	return &ProfileHandler{profile: profile, account: account}
}

// Update: PATCH /api/v1/users/me. Solo cambia los campos enviados.
func (h *ProfileHandler) Update(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	var req dto.UpdateProfileRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}

	var in services.ProfileUpdate
	var msg string
	if in.DisplayName, msg = requiredString(req.DisplayName, "display_name"); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if in.Username, msg = requiredString(req.Username, "username"); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if req.AvatarURL != nil {
		in.SetAvatarURL = true
		if string(req.AvatarURL) != "null" {
			var avatar string
			if err := json.Unmarshal(req.AvatarURL, &avatar); err != nil {
				writeError(w, http.StatusBadRequest, "avatar_url debe ser texto o null")
				return
			}
			in.AvatarURL = &avatar
		}
	}

	profile, err := h.profile.Update(r.Context(), claims.UserID, in)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

// requiredString lee un campo de texto opcional que no admite null: nil si
// no se envió. Si es null o no es texto, devuelve el mensaje de error.
func requiredString(raw json.RawMessage, name string) (*string, string) {
	if raw == nil {
		return nil, ""
	}
	var s string
	if string(raw) == "null" || json.Unmarshal(raw, &s) != nil {
		return nil, name + " debe ser texto y no puede ser null"
	}
	return &s, ""
}

// RequestEmailChange: POST /api/v1/users/me/email. Envía el enlace de
// confirmación al correo nuevo; el correo no cambia hasta confirmarlo.
func (h *ProfileHandler) RequestEmailChange(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	var req dto.ChangeEmailRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	if req.Email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "email y password son requeridos")
		return
	}
	if err := h.account.RequestEmailChange(r.Context(), claims, req.Email, req.Password); err != nil {
		writeServiceError(w, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	writeJSON(w, http.StatusOK, dto.MessageResponse{Message: fmt.Sprintf(msgEmailChangeRequested, email)})
}

// ConfirmEmailChange: POST /api/v1/users/me/email/confirm. Sin Bearer: el
// enlace puede abrirse en otro dispositivo; se autentica con su token.
func (h *ProfileHandler) ConfirmEmailChange(w http.ResponseWriter, r *http.Request) {
	var req dto.ConfirmEmailChangeRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	if req.Token == "" {
		writeError(w, http.StatusBadRequest, "token es requerido")
		return
	}
	if err := h.account.ConfirmEmailChange(r.Context(), req.Token); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dto.MessageResponse{Message: msgEmailChanged})
}
