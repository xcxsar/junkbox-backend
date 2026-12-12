package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// FeedStore son las queries de los feeds de reseñas.
type FeedStore interface {
	ListPopularFeed(ctx context.Context, arg sqlc.ListPopularFeedParams) ([]sqlc.ListPopularFeedRow, error)
	ListFollowingFeed(ctx context.Context, arg sqlc.ListFollowingFeedParams) ([]sqlc.ListFollowingFeedRow, error)
	// ListSavedReviews es el listado de guardados del usuario (REV-01).
	ListSavedReviews(ctx context.Context, arg sqlc.ListSavedReviewsParams) ([]sqlc.ListSavedReviewsRow, error)
	// ResolveUserID, ListUserReviews y CountUserReviews sirven a las reseñas
	// de un usuario (PROF-01). ResolveUserID devuelve sql.ErrNoRows si no
	// existe.
	ResolveUserID(ctx context.Context, arg sqlc.ResolveUserIDParams) (uuid.UUID, error)
	ListUserReviews(ctx context.Context, arg sqlc.ListUserReviewsParams) ([]sqlc.ListUserReviewsRow, error)
	CountUserReviews(ctx context.Context, arg sqlc.CountUserReviewsParams) (int64, error)
	// ListUserRatings y CountUserRatings sirven al historial de
	// calificaciones de un usuario (PROF-02).
	ListUserRatings(ctx context.Context, arg sqlc.ListUserRatingsParams) ([]sqlc.ListUserRatingsRow, error)
	CountUserRatings(ctx context.Context, arg sqlc.CountUserRatingsParams) (int64, error)
}

// SocialStore son las queries de seguidores y Me gusta.
type SocialStore interface {
	GetPublicProfile(ctx context.Context, arg sqlc.GetPublicProfileParams) (sqlc.GetPublicProfileRow, error)
	FollowUser(ctx context.Context, arg sqlc.FollowUserParams) error
	UnfollowUser(ctx context.Context, arg sqlc.UnfollowUserParams) error
	ListFollowers(ctx context.Context, arg sqlc.ListFollowersParams) ([]sqlc.ListFollowersRow, error)
	ListFollowing(ctx context.Context, arg sqlc.ListFollowingParams) ([]sqlc.ListFollowingRow, error)
	SearchUsers(ctx context.Context, arg sqlc.SearchUsersParams) ([]sqlc.SearchUsersRow, error)
	LikeReview(ctx context.Context, arg sqlc.LikeReviewParams) error
	SaveReview(ctx context.Context, arg sqlc.SaveReviewParams) error
	UnsaveReview(ctx context.Context, arg sqlc.UnsaveReviewParams) error
	UnlikeReview(ctx context.Context, arg sqlc.UnlikeReviewParams) error
	GetReviewLikesCount(ctx context.Context, id uuid.UUID) (int32, error)
}

// CommentStore son las queries de lectura y escritura de comentarios.
type CommentStore interface {
	ReviewExists(ctx context.Context, id uuid.UUID) (bool, error)
	CreateComment(ctx context.Context, arg sqlc.CreateCommentParams) (uuid.UUID, error)
	GetComment(ctx context.Context, id uuid.UUID) (sqlc.GetCommentRow, error)
	ListRootComments(ctx context.Context, arg sqlc.ListRootCommentsParams) ([]sqlc.ListRootCommentsRow, error)
	ListReplies(ctx context.Context, arg sqlc.ListRepliesParams) ([]sqlc.ListRepliesRow, error)
	UpdateComment(ctx context.Context, arg sqlc.UpdateCommentParams) (int64, error)
}

// CommentRemover borra un comentario en una transacción: un raíz con
// respuestas queda como eliminado (soft = true) y el resto se borra; si era
// la última respuesta de un raíz ya eliminado, también borra el raíz. Si el
// comentario no existe devuelve domain.ErrNotFound.
type CommentRemover interface {
	RemoveComment(ctx context.Context, id uuid.UUID) (soft bool, err error)
}

// SuggestionStore son las lecturas de las sugerencias de usuarios.
// GetSuggestionRefresh devuelve sql.ErrNoRows si nunca se calcularon las
// del usuario.
type SuggestionStore interface {
	ListSuggestionsForUser(ctx context.Context, arg sqlc.ListSuggestionsForUserParams) ([]sqlc.ListSuggestionsForUserRow, error)
	ListPopularUsers(ctx context.Context, arg sqlc.ListPopularUsersParams) ([]sqlc.ListPopularUsersRow, error)
	ListArtistsByIDs(ctx context.Context, ids []uuid.UUID) ([]sqlc.ListArtistsByIDsRow, error)
	GetSuggestionRefresh(ctx context.Context, arg sqlc.GetSuggestionRefreshParams) (sqlc.GetSuggestionRefreshRow, error)
	GetUserPreferences(ctx context.Context, userID uuid.UUID) (sqlc.UserPreference, error)
}

// UserSuggestionRefresh son los datos de un cálculo de sugerencias de un
// usuario (PREF-02).
type UserSuggestionRefresh struct {
	UserID     uuid.UUID
	Timezone   string
	ComputedAt time.Time
	MinScore   float64
	MaxPerUser int32
}

// SuggestionRefresher recalcula las sugerencias (PREF-02):
// RefreshTasteProfiles reconstruye los perfiles acústicos de todos (worker)
// y devuelve cuántos quedaron; RefreshUserSuggestions recalcula el perfil y
// las sugerencias de un usuario y devuelve cuántas sugerencias quedaron.
type SuggestionRefresher interface {
	RefreshTasteProfiles(ctx context.Context, minScore float64) (int64, error)
	RefreshUserSuggestions(ctx context.Context, arg UserSuggestionRefresh) (int64, error)
}
