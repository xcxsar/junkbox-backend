package domain

import (
	"errors"
	"fmt"
	"time"
)

// Vista previa de 30 s (PLAY-01).

var (
	// ErrPreviewNotFound: la canción no tiene vista previa (sin ISRC, o
	// Deezer no la tiene). Es definitivo. 404.
	ErrPreviewNotFound = errors.New("music: la canción no tiene vista previa")
)

// PreviewUnavailableError: Deezer no respondió (red, 5xx o cuota). Es
// temporal: no se guarda nada y se reintenta en la siguiente reproducción.
// 503 con Retry-After.
type PreviewUnavailableError struct {
	RetryAfter time.Duration
	Err        error
}

func (e *PreviewUnavailableError) Error() string {
	return fmt.Sprintf("music: proveedor de vistas previas no disponible: %v", e.Err)
}

func (e *PreviewUnavailableError) Unwrap() error { return e.Err }

// Preview es una vista previa resuelta en Deezer. URL es un enlace firmado
// que caduca en ExpiresAt; DeezerID sirve para pedir uno nuevo.
type Preview struct {
	DeezerID  int64
	URL       string
	ExpiresAt time.Time
}
