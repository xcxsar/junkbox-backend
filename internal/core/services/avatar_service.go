package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

const (
	// avatarUploadRate y avatarUploadBurst limitan POST /users/me/avatar:
	// ráfaga de 5 y recarga hasta 10 por hora.
	avatarUploadRate  = rate.Limit(10.0 / 3600.0)
	avatarUploadBurst = 5
	// maxConcurrentAvatars acota cuántas imágenes se procesan a la vez:
	// decodificar una de 40 MP ocupa ~160 MB.
	maxConcurrentAvatars = 2
)

// AvatarPath es la ruta pública de una foto subida, relativa a
// PUBLIC_BASE_URL.
func AvatarPath(id uuid.UUID, contentType string) string {
	ext := "jpg"
	if contentType == contentTypePNG {
		ext = "png"
	}
	return "/api/v1/avatars/" + id.String() + "." + ext
}

// Avatar es una foto subida lista para servir.
type Avatar struct {
	ContentType string
	Data        []byte
}

// AvatarService sube y sirve las fotos de perfil (USER-06).
type AvatarService struct {
	tx      ports.AvatarTx
	store   ports.AvatarStore
	baseURL string
	limiter *userLimiter
	slots   chan struct{}
	// spotifyLinks completa UserProfile.spotify (SPOT-01); nil = siempre null.
	spotifyLinks ports.SpotifyLinkSummaryStore
	now          func() time.Time
}

// NewAvatarService crea el servicio. baseURL es PUBLIC_BASE_URL; vacía, la
// subida responde domain.ErrAvatarUploadDisabled (servir sigue funcionando).
func NewAvatarService(tx ports.AvatarTx, store ports.AvatarStore, baseURL string, spotifyLinks ports.SpotifyLinkSummaryStore) *AvatarService {
	return &AvatarService{
		tx: tx, store: store, baseURL: baseURL, spotifyLinks: spotifyLinks,
		limiter: newUserLimiter(avatarUploadRate, avatarUploadBurst),
		slots:   make(chan struct{}, maxConcurrentAvatars),
		now:     time.Now,
	}
}

// Upload procesa la imagen (ver processAvatar), la guarda en lugar de la
// anterior y devuelve el perfil con el avatar_url nuevo. Errores: subida no
// configurada → domain.ErrAvatarUploadDisabled; demasiadas subidas →
// *domain.RateLimitError; imagen no admitida o demasiado grande →
// *domain.ValidationError; usuario eliminado → domain.ErrInvalidCredentials.
func (s *AvatarService) Upload(ctx context.Context, userID uuid.UUID, data []byte, crop *AvatarCrop) (*domain.UserProfile, error) {
	if s.baseURL == "" {
		return nil, domain.ErrAvatarUploadDisabled
	}
	if retryAt, ok := s.limiter.allow(userID, s.now()); !ok {
		return nil, &domain.RateLimitError{
			Msg:     fmt.Sprintf("demasiadas fotos subidas; inténtalo de nuevo en %s", humanDuration(max(retryAt.Sub(s.now()), time.Minute))),
			RetryAt: retryAt,
		}
	}
	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	img, err := processAvatar(data, crop)
	<-s.slots
	if err != nil {
		return nil, err
	}

	id := uuid.New()
	user, err := s.tx.ReplaceAvatar(ctx, sqlc.ReplaceUserAvatarParams{
		ID: id, UserID: userID, ContentType: img.ContentType, Data: img.Data,
	}, s.baseURL+AvatarPath(id, img.ContentType))
	if errors.Is(err, domain.ErrNotFound) {
		return nil, domain.ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	profile := profileFromUser(user)
	if profile.Spotify, err = SpotifyProfileFor(ctx, s.spotifyLinks, user.ID); err != nil {
		return nil, err
	}
	return &profile, nil
}

// Get devuelve la foto con ese id y extensión ("jpg" o "png"), o
// domain.ErrNotFound si no existe o la extensión no coincide.
func (s *AvatarService) Get(ctx context.Context, id uuid.UUID, ext string) (*Avatar, error) {
	row, err := s.store.GetAvatar(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("avatar: leer: %w", err)
	}
	if AvatarPath(id, row.ContentType) != "/api/v1/avatars/"+id.String()+"."+ext {
		return nil, domain.ErrNotFound
	}
	return &Avatar{ContentType: row.ContentType, Data: row.Data}, nil
}
