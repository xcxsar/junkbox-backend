package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// SuggestionRefresher implementa ports.SuggestionRefresher.
type SuggestionRefresher struct {
	db *sql.DB
}

// NewSuggestionRefresher crea el adaptador sobre el pool dado.
func NewSuggestionRefresher(db *sql.DB) *SuggestionRefresher {
	return &SuggestionRefresher{db: db}
}

var _ ports.SuggestionRefresher = (*SuggestionRefresher)(nil)

// RefreshTasteProfiles reconstruye user_taste_profiles de todos los
// usuarios en una transacción (PREF-02: el worker ya no recalcula las
// sugerencias, que se calculan por usuario al pedirlas).
func (r *SuggestionRefresher) RefreshTasteProfiles(ctx context.Context, minScore float64) (int64, error) {
	var profiles int64
	err := runInTx(ctx, r.db, func(q *sqlc.Queries) error {
		if err := q.DeleteTasteProfiles(ctx); err != nil {
			return fmt.Errorf("postgres: borrar perfiles acústicos: %w", err)
		}
		n, err := q.InsertTasteProfiles(ctx, sqlc.InsertTasteProfilesParams{MinScore: minScore})
		if err != nil {
			return fmt.Errorf("postgres: calcular perfiles acústicos: %w", err)
		}
		profiles = n
		return nil
	})
	return profiles, err
}

// RefreshUserSuggestions recalcula, en una transacción, el perfil acústico
// y las sugerencias de un usuario y registra el cálculo (zona y fecha).
// Registrar va primero: bloquea la fila del usuario y dos cálculos
// simultáneos suyos se hacen uno detrás del otro. Devuelve cuántas
// sugerencias quedaron.
func (r *SuggestionRefresher) RefreshUserSuggestions(ctx context.Context, arg ports.UserSuggestionRefresh) (int64, error) {
	var suggestions int64
	err := runInTx(ctx, r.db, func(q *sqlc.Queries) error {
		if err := q.UpsertSuggestionRefresh(ctx, sqlc.UpsertSuggestionRefreshParams{UserID: arg.UserID, Timezone: arg.Timezone, ComputedAt: arg.ComputedAt}); err != nil {
			return fmt.Errorf("postgres: registrar cálculo de sugerencias: %w", err)
		}
		n, err := q.InsertTasteProfiles(ctx, sqlc.InsertTasteProfilesParams{MinScore: arg.MinScore, UserID: &arg.UserID})
		if err != nil {
			return fmt.Errorf("postgres: calcular perfil acústico: %w", err)
		}
		if n == 0 {
			// Ya no le gusta nada con embedding: sin perfil.
			if err := q.DeleteTasteProfileForUser(ctx, arg.UserID); err != nil {
				return fmt.Errorf("postgres: borrar perfil acústico: %w", err)
			}
		}
		if err := q.DeleteSuggestionsForUser(ctx, arg.UserID); err != nil {
			return fmt.Errorf("postgres: borrar sugerencias: %w", err)
		}
		suggestions, err = q.InsertSuggestionsForUser(ctx, sqlc.InsertSuggestionsForUserParams{UserID: arg.UserID, MinScore: arg.MinScore, MaxPerUser: arg.MaxPerUser})
		if err != nil {
			return fmt.Errorf("postgres: calcular sugerencias: %w", err)
		}
		return nil
	})
	return suggestions, err
}
