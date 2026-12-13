package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// Vista previa de 30 s (PLAY-01). Los listados no consultan Deezer: si la
// canción tiene ISRC y no se sabe que Deezer no la tiene, devuelven el
// enlace estable PreviewPath; al reproducir, PreviewService resuelve el MP3
// y el endpoint redirige.

const (
	// previewRefreshMargin: un enlace guardado que caduca antes de este
	// margen se renueva, para que el navegador alcance a pedir el MP3.
	previewRefreshMargin = 2 * time.Minute
	// previewResolveTimeout acota la consulta compartida a Deezer, que no
	// se cancela si el primer oyente se va (ver Resolve).
	previewResolveTimeout = 10 * time.Second
	// previewStatusNotFound es song_metadata.preview_status cuando Deezer
	// no tiene la canción.
	previewStatusNotFound = "not_found"
)

// PreviewPath es la ruta del enlace estable de la vista previa.
func PreviewPath(trackID int32) string {
	return fmt.Sprintf("/api/v1/music/tracks/%d/preview", trackID)
}

// PreviewLinks arma el preview_url de las canciones. Con base vacía
// (PUBLIC_BASE_URL sin definir o Deezer desactivado) siempre sale null.
type PreviewLinks struct {
	base string
}

// NewPreviewLinks crea el armador; base es PUBLIC_BASE_URL.
func NewPreviewLinks(base string) PreviewLinks {
	return PreviewLinks{base: base}
}

// fill llena PreviewURL de las canciones según su HasPreview.
func (l PreviewLinks) fill(tracks []domain.Track) {
	for i := range tracks {
		l.fillOne(&tracks[i])
	}
}

func (l PreviewLinks) fillOne(t *domain.Track) {
	t.PreviewURL = nil
	if l.base != "" && t.HasPreview && t.ID > 0 {
		u := l.base + PreviewPath(t.ID)
		t.PreviewURL = &u
	}
}

// PreviewService resuelve el MP3 de la vista previa de una canción en
// Deezer y guarda el enlace firmado mientras está vigente.
type PreviewService struct {
	store    ports.PreviewStore
	provider ports.PreviewProvider
	// inflight junta las reproducciones simultáneas de la misma canción en
	// una sola consulta a Deezer.
	inflight singleflight.Group
	now      func() time.Time
}

// NewPreviewService crea el servicio.
func NewPreviewService(store ports.PreviewStore, provider ports.PreviewProvider) *PreviewService {
	return &PreviewService{store: store, provider: provider, now: time.Now}
}

// Resolve devuelve el enlace vigente del MP3 de la canción id (id local o
// ID de Spotify). Errores: domain.ErrNotFound (la canción no existe),
// domain.ErrPreviewNotFound (no tiene vista previa) o
// *domain.PreviewUnavailableError (Deezer no respondió; no se guarda nada).
func (s *PreviewService) Resolve(ctx context.Context, id string) (string, error) {
	arg, err := parseTrackID(id)
	if err != nil {
		return "", err
	}
	row, err := s.store.GetTrackPreview(ctx, sqlc.GetTrackPreviewParams{ID: arg.ID, SpotifyID: arg.SpotifyID})
	if err != nil {
		return "", notFoundOr(err, "vista previa: leer canción")
	}
	if !row.Isrc.Valid || row.Isrc.String == "" || row.PreviewStatus == previewStatusNotFound {
		return "", domain.ErrPreviewNotFound
	}
	if row.PreviewUrl.Valid && row.PreviewExpiresAt.Valid && row.PreviewExpiresAt.Time.After(s.now().Add(previewRefreshMargin)) {
		return row.PreviewUrl.String, nil
	}

	// La consulta compartida no depende del primero que llegó: si él se
	// va, los demás siguen esperando el resultado.
	v, err, _ := s.inflight.Do(strconv.Itoa(int(row.ID)), func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), previewResolveTimeout)
		defer cancel()
		return s.refresh(ctx, row)
	})
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

// refresh pide a Deezer un enlace nuevo: por deezer_id si ya se conoce y,
// si no (o Deezer ya no tiene ese id), por ISRC.
func (s *PreviewService) refresh(ctx context.Context, row sqlc.GetTrackPreviewRow) (string, error) {
	var (
		p   domain.Preview
		err error
	)
	if row.DeezerID.Valid {
		p, err = s.provider.PreviewByID(ctx, row.DeezerID.Int64)
	}
	if !row.DeezerID.Valid || errors.Is(err, domain.ErrPreviewNotFound) {
		p, err = s.provider.PreviewByISRC(ctx, row.Isrc.String)
	}

	switch {
	case errors.Is(err, domain.ErrPreviewNotFound):
		if err := s.store.MarkTrackPreviewNotFound(ctx, row.ID); err != nil {
			log.Printf("vista previa: marcar %d sin vista previa: %v", row.ID, err)
		}
		return "", domain.ErrPreviewNotFound
	case err != nil:
		unavailable := &domain.PreviewUnavailableError{Err: err}
		if ra, ok := errors.AsType[ports.RetryAfterError](err); ok {
			unavailable.RetryAfter = ra.RetryAfter()
		}
		return "", unavailable
	}

	// Si no se pudo leer la caducidad, el enlace sirve para esta vez pero
	// no se guarda como vigente.
	expires := sql.NullTime{Time: p.ExpiresAt, Valid: !p.ExpiresAt.IsZero()}
	if err := s.store.SaveTrackPreview(ctx, sqlc.SaveTrackPreviewParams{
		ID:               row.ID,
		DeezerID:         sql.NullInt64{Int64: p.DeezerID, Valid: p.DeezerID != 0},
		PreviewUrl:       sql.NullString{String: p.URL, Valid: true},
		PreviewExpiresAt: expires,
	}); err != nil {
		log.Printf("vista previa: guardar %d: %v", row.ID, err)
	}
	return p.URL, nil
}
