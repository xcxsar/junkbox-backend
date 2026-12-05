package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// PreferencesService lee y cambia las preferencias del usuario autenticado
// (PREF-01).
type PreferencesService struct {
	store ports.PreferencesStore
}

// NewPreferencesService crea el servicio.
func NewPreferencesService(store ports.PreferencesStore) *PreferencesService {
	return &PreferencesService{store: store}
}

// PreferencesUpdate son los cambios pedidos; un campo nil no cambia.
type PreferencesUpdate struct {
	RecommendationFrequency *string
}

// Get devuelve las preferencias del usuario, o las de por defecto si nunca
// las guardó.
func (s *PreferencesService) Get(ctx context.Context, userID uuid.UUID) (*domain.UserPreferences, error) {
	row, err := s.store.GetUserPreferences(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		prefs := domain.DefaultUserPreferences
		return &prefs, nil
	}
	if err != nil {
		return nil, fmt.Errorf("preferencias: leer: %w", err)
	}
	return preferencesFromRow(row), nil
}

// Update valida y aplica solo las preferencias enviadas, y devuelve todas.
// Sin cambios no escribe nada.
func (s *PreferencesService) Update(ctx context.Context, userID uuid.UUID, in PreferencesUpdate) (*domain.UserPreferences, error) {
	if in.RecommendationFrequency == nil {
		return s.Get(ctx, userID)
	}
	freq := *in.RecommendationFrequency
	if !slices.Contains(domain.RecommendationFrequencies, freq) {
		return nil, domain.NewValidationError("recommendation_frequency debe ser " + strings.Join(domain.RecommendationFrequencies, ", "))
	}
	row, err := s.store.UpsertUserPreferences(ctx, sqlc.UpsertUserPreferencesParams{
		UserID:                  userID,
		RecommendationFrequency: sql.NullString{String: freq, Valid: true},
	})
	if isForeignKeyViolation(err) {
		// Usuario borrado con un access token aún vigente (como en Me).
		return nil, domain.ErrInvalidCredentials
	}
	if err != nil {
		return nil, fmt.Errorf("preferencias: guardar: %w", err)
	}
	return preferencesFromRow(row), nil
}

func preferencesFromRow(row sqlc.UserPreference) *domain.UserPreferences {
	return &domain.UserPreferences{RecommendationFrequency: row.RecommendationFrequency}
}
