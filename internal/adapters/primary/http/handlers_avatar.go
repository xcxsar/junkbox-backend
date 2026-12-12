package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/middleware"
	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

const (
	// multipartOverhead es el margen sobre MaxAvatarBytes para las cabeceras
	// y los campos de texto del formulario.
	multipartOverhead = 64 << 10
	msgAvatarTooLarge = "la imagen no puede superar 5 MB"
	msgAvatarNoFile   = "falta la imagen en el campo file (multipart/form-data)"
	msgAvatarCrop     = "x, y y size deben ser números enteros"
)

// AvatarHandler sube (USER-06, con AuthMiddleware) y sirve (público) las
// fotos de perfil.
type AvatarHandler struct {
	avatars *services.AvatarService
}

// NewAvatarHandler crea el handler.
func NewAvatarHandler(avatars *services.AvatarService) *AvatarHandler {
	return &AvatarHandler{avatars: avatars}
}

// Upload: POST /api/v1/users/me/avatar (multipart/form-data). Campos: file
// (obligatorio) y x, y, size (recorte opcional; solo cuenta si llegan los
// tres). Responde 200 con el UserProfile.
func (h *AvatarHandler) Upload(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "no autorizado")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, services.MaxAvatarBytes+multipartOverhead)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, msgAvatarNoFile)
		return
	}

	var data []byte
	crop := map[string]int{}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeMultipartError(w, err)
			return
		}
		switch name := part.FormName(); name {
		case "file":
			b, err := io.ReadAll(io.LimitReader(part, services.MaxAvatarBytes+1))
			if err != nil {
				writeMultipartError(w, err)
				return
			}
			if len(b) > services.MaxAvatarBytes {
				writeError(w, http.StatusRequestEntityTooLarge, msgAvatarTooLarge)
				return
			}
			data = b
		case "x", "y", "size":
			b, err := io.ReadAll(io.LimitReader(part, 32))
			if err != nil {
				writeMultipartError(w, err)
				return
			}
			n, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				writeError(w, http.StatusBadRequest, msgAvatarCrop)
				return
			}
			crop[name] = n
		default:
			if _, err := io.Copy(io.Discard, part); err != nil {
				writeMultipartError(w, err)
				return
			}
		}
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, msgAvatarNoFile)
		return
	}
	var c *services.AvatarCrop
	if len(crop) == 3 {
		c = &services.AvatarCrop{X: crop["x"], Y: crop["y"], Size: crop["size"]}
	}

	profile, err := h.avatars.Upload(r.Context(), claims.UserID, data, c)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

// writeMultipartError responde 413 si se superó el tamaño máximo del cuerpo
// y 400 si el formulario está mal formado.
func writeMultipartError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, msgAvatarTooLarge)
		return
	}
	writeError(w, http.StatusBadRequest, "solicitud inválida")
}

// Serve: GET /api/v1/avatars/{file} ({id}.jpg o {id}.png), público. Cada
// subida tiene un id nuevo, así que la respuesta es inmutable.
func (h *AvatarHandler) Serve(w http.ResponseWriter, r *http.Request) {
	name, ext, _ := strings.Cut(chi.URLParam(r, "file"), ".")
	id, err := uuid.Parse(name)
	if err != nil || (ext != "jpg" && ext != "png") {
		writeError(w, http.StatusNotFound, "no encontrado")
		return
	}
	avatar, err := h.avatars.Get(r.Context(), id, ext)
	if errors.Is(err, domain.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no encontrado")
		return
	}
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Content-Type", avatar.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(avatar.Data)))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(avatar.Data)
}
