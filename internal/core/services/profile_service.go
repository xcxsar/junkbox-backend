package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// DefaultUsernameChangeCooldown es el tiempo mínimo entre dos cambios de
// username (USERNAME_CHANGE_COOLDOWN).
const DefaultUsernameChangeCooldown = 30 * 24 * time.Hour

// ProfileService implementa la edición del perfil propio (USER-01): nombre
// visible, foto y username. El correo se cambia con confirmación en
// AccountEmailService.
type ProfileService struct {
	store ports.ProfileStore
	// cooldown es el tiempo mínimo entre dos cambios de username; 0 lo
	// desactiva. El primer cambio siempre se permite.
	cooldown time.Duration
	// spotifyLinks completa UserProfile.spotify (SPOT-01); nil = siempre null.
	spotifyLinks ports.SpotifyLinkSummaryStore
}

// SetSpotifyLinks hace que el perfil devuelto incluya la cuenta de Spotify
// vinculada (SPOT-01).
func (s *ProfileService) SetSpotifyLinks(store ports.SpotifyLinkSummaryStore) {
	s.spotifyLinks = store
}

// NewProfileService crea el servicio. Un cooldown negativo se trata como 0.
func NewProfileService(store ports.ProfileStore, cooldown time.Duration) *ProfileService {
	return &ProfileService{store: store, cooldown: max(cooldown, 0)}
}

// ProfileUpdate son los cambios pedidos; un campo nil no cambia.
// DisplayName no se puede borrar (es obligatorio): el handler rechaza null.
// AvatarURL solo se aplica con SetAvatarURL; nil o vacío vuelve al robot por
// defecto (USER-03) con el username resultante de este mismo cambio.
type ProfileUpdate struct {
	DisplayName  *string
	Username     *string
	SetAvatarURL bool
	AvatarURL    *string
}

// Update valida y aplica los cambios en una sola consulta y devuelve el
// perfil resultante. Un username ocupado devuelve domain.ErrUsernameTaken y
// uno cambiado antes del cooldown, *domain.RateLimitError.
func (s *ProfileService) Update(ctx context.Context, userID uuid.UUID, in ProfileUpdate) (*domain.UserProfile, error) {
	arg := sqlc.UpdateUserProfileParams{ID: userID, CooldownSeconds: s.cooldown.Seconds(), DefaultAvatarBase: defaultAvatarBase}
	if in.DisplayName != nil {
		name := strings.TrimSpace(*in.DisplayName)
		if err := validateDisplayName(name); err != nil {
			return nil, err
		}
		arg.DisplayName = sql.NullString{String: name, Valid: true}
	}
	if in.Username != nil {
		username := strings.ToLower(strings.TrimSpace(*in.Username))
		if err := validateUsername(username); err != nil {
			return nil, err
		}
		arg.Username = sql.NullString{String: username, Valid: true}
	}
	if in.SetAvatarURL {
		arg.SetAvatarUrl = true
		if in.AvatarURL != nil {
			avatar := strings.TrimSpace(*in.AvatarURL)
			if avatar != "" {
				if err := validateAvatarURL(avatar); err != nil {
					return nil, err
				}
			}
			arg.AvatarUrl = nullString(avatar)
		}
	}

	row, err := s.store.UpdateUserProfile(ctx, arg)
	user := sqlc.User(row)
	switch {
	case isUniqueViolation(err):
		// La única restricción UNIQUE que puede romper esta consulta es la
		// del username.
		return nil, domain.ErrUsernameTaken
	case errors.Is(err, sql.ErrNoRows):
		return nil, s.notUpdated(ctx, userID)
	case err != nil:
		return nil, fmt.Errorf("perfil: actualizar: %w", err)
	}
	profile := profileFromUser(user)
	if profile.Spotify, err = SpotifyProfileFor(ctx, s.spotifyLinks, user.ID); err != nil {
		return nil, err
	}
	return &profile, nil
}

// notUpdated explica por qué UpdateUserProfile no devolvió filas: el
// usuario ya no existe o el username se cambió hace menos del cooldown.
func (s *ProfileService) notUpdated(ctx context.Context, userID uuid.UUID) error {
	user, err := s.store.GetUserByID(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		// Usuario borrado con un access token aún vigente (como en Me).
		return domain.ErrInvalidCredentials
	}
	if err != nil {
		return fmt.Errorf("perfil: leer usuario: %w", err)
	}
	retryAt := user.UsernameChangedAt.Time.Add(s.cooldown)
	return &domain.RateLimitError{
		Msg:     fmt.Sprintf("solo puedes cambiar tu username una vez cada %s; podrás volver a cambiarlo a partir de %s", humanCooldown(s.cooldown), retryAt.UTC().Format(time.RFC3339)),
		RetryAt: retryAt,
	}
}

// humanCooldown expresa el cooldown en días si es exacto ("30 días") y si
// no, como humanDuration.
func humanCooldown(d time.Duration) string {
	const day = 24 * time.Hour
	if d >= day && d%day == 0 {
		return plural(int(d/day), "día", "días")
	}
	return humanDuration(d)
}
