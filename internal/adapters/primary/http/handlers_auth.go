// Package httpapi define los adaptadores de entrada de la API REST (Chi).
package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/dto"
	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/middleware"
	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

// AuthHandler expone los endpoints de autenticación.
type AuthHandler struct {
	auth *services.AuthService
	// previousAccess valida el access token anterior en /auth/refresh
	// tolerando que haya expirado.
	previousAccess middleware.JWTValidator
}

// ExpiredAccessParser parsea Access Tokens verificando la firma pero
// tolerando un exp vencido. Lo implementa *security.JWTManager.
type ExpiredAccessParser interface {
	ParseAccessAllowExpired(token string) (*domain.AccessClaims, error)
}

// expiredAccessValidator adapta ExpiredAccessParser a JWTValidator para
// reutilizar middleware.ClaimsFromRequest.
type expiredAccessValidator struct{ p ExpiredAccessParser }

func (v expiredAccessValidator) ParseAccess(token string) (*domain.AccessClaims, error) {
	return v.p.ParseAccessAllowExpired(token)
}

// NewAuthHandler crea el handler.
func NewAuthHandler(auth *services.AuthService, jwt ExpiredAccessParser) *AuthHandler {
	return &AuthHandler{auth: auth, previousAccess: expiredAccessValidator{jwt}}
}

// Register: POST /api/v1/auth/register
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req dto.RegisterRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	if req.Username == "" || req.Email == "" || req.Password == "" || req.DisplayName == "" {
		writeError(w, http.StatusBadRequest, "username, email, password y display_name son requeridos")
		return
	}

	pair, profile, err := h.auth.Register(r.Context(), services.RegisterInput{
		Username:      req.Username,
		Email:         req.Email,
		Password:      req.Password,
		DisplayName:   req.DisplayName,
		AvatarURL:     req.AvatarURL,
		TermsAccepted: req.TermsAccepted,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, authResponse(pair, profile))
}

// Login: POST /api/v1/auth/login
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req dto.LoginRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	if req.Identifier == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "identifier y password son requeridos")
		return
	}

	pair, profile, err := h.auth.Login(r.Context(), req.Identifier, req.Password, requestIP(r))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, authResponse(pair, profile))
}

// requestIP es la IP del cliente. Tras chimw.ClientIP, RemoteAddr ya es
// solo la IP; sin el middleware (tests) trae el puerto.
func requestIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// Refresh: POST /api/v1/auth/refresh. Exige el access token anterior en
// `Authorization: Bearer` (puede estar expirado): sin la llave vieja no se
// entrega una nueva.
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	claims, err := middleware.ClaimsFromRequest(r, h.previousAccess)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	var req dto.RefreshRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	if req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "refresh_token es requerido")
		return
	}

	pair, err := h.auth.Refresh(r.Context(), req.RefreshToken, claims)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pair)
}

// Logout: POST /api/v1/auth/logout (requiere AuthMiddleware: el access
// token de la petición se revoca en la denylist).
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	var req dto.LogoutRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	if req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "refresh_token es requerido")
		return
	}
	if err := h.auth.Logout(r.Context(), claims, req.RefreshToken, req.AllSessions); err != nil {
		writeServiceError(w, err)
		return
	}
	// Idempotente: siempre 200 aunque el token ya estuviera revocado.
	writeJSON(w, http.StatusOK, map[string]string{"message": "sesión cerrada"})
}

// ChangePassword: POST /api/v1/auth/password/change (requiere
// AuthMiddleware). Cierra todas las sesiones y devuelve un par nuevo para
// seguir dentro en este dispositivo.
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	var req dto.ChangePasswordRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	if req.CurrentPassword == "" || req.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "current_password y new_password son requeridos")
		return
	}
	pair, err := h.auth.ChangePassword(r.Context(), claims, req.CurrentPassword, req.NewPassword)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dto.PasswordChangedResponse{Message: msgPasswordChanged, TokenPair: *pair})
}

// DeleteAccount: DELETE /api/v1/users/me (requiere AuthMiddleware).
// Elimina la cuenta tras confirmar la contraseña y responde 204 (USER-05).
// La contraseña incorrecta es 403, no 401: el cliente trata el 401 como
// sesión caducada.
func (h *AuthHandler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	var req dto.DeleteAccountRequest
	if err := decodeBody(w, r, &req); err != nil {
		return
	}
	if req.Password == "" {
		writeError(w, http.StatusBadRequest, "password es requerido")
		return
	}
	err := h.auth.DeleteAccount(r.Context(), claims, req.Password)
	switch {
	case errors.Is(err, domain.ErrWrongPassword):
		writeError(w, http.StatusForbidden, "contraseña incorrecta")
	case err != nil:
		writeServiceError(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// msgReviewExists es el mensaje del 409 de POST /reviews.
const msgReviewExists = "ya publicaste una reseña para este objetivo; edítala con PUT"

// msgPasswordChanged es el mensaje de POST /auth/password/change.
const msgPasswordChanged = "Contraseña actualizada. Cerramos tus otras sesiones."

// Me: GET /api/v1/auth/me (requiere AuthMiddleware).
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	profile, err := h.auth.Me(r.Context(), claims)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func authResponse(pair *domain.TokenPair, profile *domain.UserProfile) dto.AuthResponse {
	return dto.AuthResponse{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		ExpiresIn:    pair.ExpiresInSec,
		User:         profile,
	}
}

// writeServiceError traduce los errores de dominio a códigos HTTP.
func writeServiceError(w http.ResponseWriter, err error) {
	var (
		validation *domain.ValidationError
		rateLimit  *domain.RateLimitError
		spotify    *domain.SpotifyUnavailableError
		queueFull  *domain.SyncQueueFullError
		existing   *domain.ReviewExistsError
		preview    *domain.PreviewUnavailableError
	)
	switch {
	case errors.As(err, &validation):
		writeError(w, http.StatusBadRequest, validation.Msg)
	case errors.As(err, &rateLimit):
		secs := int(math.Ceil(time.Until(rateLimit.RetryAt).Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		writeError(w, http.StatusTooManyRequests, rateLimit.Msg)
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "credenciales inválidas")
	case errors.Is(err, domain.ErrWrongPassword):
		// 401 con mensaje propio: el cliente no debe tratarlo como sesión
		// expirada (USER-02).
		writeError(w, http.StatusUnauthorized, "la contraseña actual es incorrecta")
	case errors.Is(err, domain.ErrRefreshReuse):
		// Familia revocada: el cliente debe volver a login.
		writeError(w, http.StatusUnauthorized, "refresh token reutilizado; sesión revocada")
	case errors.Is(err, domain.ErrInvalidRefresh):
		writeError(w, http.StatusUnauthorized, "refresh token inválido")
	case errors.Is(err, domain.ErrInvalidEmailToken):
		writeError(w, http.StatusUnauthorized, "token inválido o expirado")
	case errors.Is(err, domain.ErrUserAlreadyExists):
		writeError(w, http.StatusConflict, "el email o el username ya están registrados")
	case errors.Is(err, domain.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "el username ya está registrado")
	case errors.Is(err, domain.ErrEmailTaken):
		writeError(w, http.StatusConflict, "el email ya está registrado")
	case errors.As(err, &existing):
		writeJSON(w, http.StatusConflict, dto.ReviewConflictResponse{Error: msgReviewExists, ReviewID: existing.ReviewID.String()})
	case errors.Is(err, domain.ErrReviewNotFoundForTarget):
		writeError(w, http.StatusNotFound, "no has publicado una reseña de este objetivo")
	case errors.Is(err, domain.ErrReviewAlreadyExists):
		writeError(w, http.StatusConflict, msgReviewExists)
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, "no puedes modificar un recurso de otro usuario")
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "no encontrado")
	case errors.Is(err, domain.ErrAvatarUploadDisabled):
		writeError(w, http.StatusServiceUnavailable, "la subida de fotos no está disponible en este servidor")
	case errors.Is(err, domain.ErrSpotifyLinkDisabled):
		writeError(w, http.StatusServiceUnavailable, "la vinculación con Spotify no está disponible en este servidor")
	case errors.As(err, &spotify):
		// Spotify no respondió: se reintenta cuando indicó, o en 5 s.
		secs := int(math.Ceil(spotify.RetryAfter.Seconds()))
		if secs <= 0 {
			secs = 5
		}
		log.Printf("spotify no disponible: %v", err)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeError(w, http.StatusServiceUnavailable, "Spotify no responde; vuelve a intentarlo en unos segundos")
	case errors.Is(err, domain.ErrArtistNotOnSpotify):
		writeError(w, http.StatusConflict, "no se pudo identificar a este artista en Spotify")
	case errors.Is(err, domain.ErrCatalogSyncUnavailable):
		writeError(w, http.StatusServiceUnavailable, "la sincronización con Spotify no está disponible en este servidor")
	case errors.As(err, &queueFull):
		w.Header().Set("Retry-After", strconv.Itoa(max(int(queueFull.RetryAfter.Seconds()), 1)))
		writeError(w, http.StatusServiceUnavailable, "hay demasiadas sincronizaciones en cola; vuelve a intentarlo en un minuto")
	case errors.Is(err, domain.ErrPreviewNotFound):
		writeError(w, http.StatusNotFound, "esta canción no tiene vista previa")
	case errors.As(err, &preview):
		// Deezer no respondió: se reintenta cuando indicó, o en 5 s.
		secs := int(math.Ceil(preview.RetryAfter.Seconds()))
		if secs <= 0 {
			secs = 5
		}
		log.Printf("vista previa no disponible: %v", err)
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeError(w, http.StatusServiceUnavailable, "la vista previa no está disponible; vuelve a intentarlo en unos segundos")
	case errors.Is(err, domain.ErrMusicProviderUnavailable):
		writeError(w, http.StatusBadGateway, "servicio de música no disponible")
	case isDeletedUserFK(err):
		writeError(w, http.StatusUnauthorized, "no autorizado")
	default:
		log.Printf("error interno: %v", err)
		writeError(w, http.StatusInternalServerError, "error interno")
	}
}

// isDeletedUserFK detecta una escritura del usuario que pasó el middleware
// justo antes de que se eliminara su cuenta (USER-05): su FK hacia users
// falla al confirmarse el borrado. Es una sesión que ya no existe → 401.
func isDeletedUserFK(err error) bool {
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) || pqErr.Code != "23503" {
		return false
	}
	return strings.HasSuffix(pqErr.Constraint, "_user_id_fkey") || pqErr.Constraint == "follows_follower_id_fkey"
}

// --- utilidades de respuesta ---

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)) // 1 MiB máx.
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "solicitud inválida")
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, dto.ErrorResponse{Error: msg})
}
