package ports

import (
	"context"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// RecommendationStore son las queries del feed de Inicio. Si el usuario no
// tiene semilla, GetRecommendationSeed devuelve sql.ErrNoRows; si no tiene
// selección guardada (PREF-02), GetHomeSelection también.
type RecommendationStore interface {
	GetRecommendationSeed(ctx context.Context, userID uuid.UUID) (sqlc.GetRecommendationSeedRow, error)
	RecommendSimilarTracks(ctx context.Context, arg sqlc.RecommendSimilarTracksParams) ([]sqlc.RecommendSimilarTracksRow, error)
	ListPopularTracks(ctx context.Context, arg sqlc.ListPopularTracksParams) ([]sqlc.ListPopularTracksRow, error)
	GetHomeSelection(ctx context.Context, userID uuid.UUID) (sqlc.HomeSelection, error)
	UpsertHomeSelection(ctx context.Context, arg sqlc.UpsertHomeSelectionParams) error
	ListHomeTracksByIDs(ctx context.Context, arg sqlc.ListHomeTracksByIDsParams) ([]sqlc.ListHomeTracksByIDsRow, error)
	GetHomeSeed(ctx context.Context, id int32) (sqlc.GetHomeSeedRow, error)
	GetUserPreferences(ctx context.Context, userID uuid.UUID) (sqlc.UserPreference, error)
}
