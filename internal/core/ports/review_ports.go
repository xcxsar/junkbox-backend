package ports

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// TargetResolver resuelve el objetivo de una calificación o reseña (tipo e
// id local o de Spotify) a su id local. Lo implementa MusicService.
type TargetResolver interface {
	ResolveTarget(ctx context.Context, targetType, id string) (domain.Target, error)
}

// TargetSummarizer devuelve el resumen de un objetivo para mostrarlo junto
// a sus reseñas: *domain.Track, *domain.Album o *domain.Artist. Si el
// objetivo no existe devuelve domain.ErrNotFound. Lo implementa
// MusicService.
type TargetSummarizer interface {
	SummarizeTarget(ctx context.Context, target domain.Target) (any, error)
}

// RatingStore son las queries de calificaciones.
type RatingStore interface {
	UpsertSongRating(ctx context.Context, arg sqlc.UpsertSongRatingParams) (sqlc.UpsertSongRatingRow, error)
	UpsertAlbumRating(ctx context.Context, arg sqlc.UpsertAlbumRatingParams) (sqlc.UpsertAlbumRatingRow, error)
	UpsertArtistRating(ctx context.Context, arg sqlc.UpsertArtistRatingParams) (sqlc.UpsertArtistRatingRow, error)
	GetUserRating(ctx context.Context, arg sqlc.GetUserRatingParams) (sqlc.Rating, error)
	GetRatingByID(ctx context.Context, id uuid.UUID) (sqlc.Rating, error)
	DeleteRating(ctx context.Context, id uuid.UUID) (int64, error)
}

// ReviewStore son las queries de reseñas.
type ReviewStore interface {
	CreateReview(ctx context.Context, arg sqlc.CreateReviewParams) (uuid.UUID, error)
	GetReviewByID(ctx context.Context, arg sqlc.GetReviewByIDParams) (sqlc.GetReviewByIDRow, error)
	GetReviewOwner(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	// GetUserReviewIDByTarget: la reseña del usuario sobre un objetivo
	// (REV-02). sql.ErrNoRows si no la hay.
	GetUserReviewIDByTarget(ctx context.Context, arg sqlc.GetUserReviewIDByTargetParams) (uuid.UUID, error)
	ListReviewsByTarget(ctx context.Context, arg sqlc.ListReviewsByTargetParams) ([]sqlc.ListReviewsByTargetRow, error)
	CountReviewsByTarget(ctx context.Context, arg sqlc.CountReviewsByTargetParams) (int64, error)
	UpdateReview(ctx context.Context, arg sqlc.UpdateReviewParams) (int64, error)
	DeleteReview(ctx context.Context, id uuid.UUID) (int64, error)
	// GetSongDuration y GetReviewSong validan el fragmento (REV-03) al
	// publicar y al editar. sql.ErrNoRows si no existen.
	GetSongDuration(ctx context.Context, id int32) (sql.NullInt32, error)
	GetReviewSong(ctx context.Context, id uuid.UUID) (sqlc.GetReviewSongRow, error)
}
