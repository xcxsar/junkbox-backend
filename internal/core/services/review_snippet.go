package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

// Fragmento de la reseña (REV-03): el autor elige el inicio y la duración
// dentro de la canción reseñada. Los límites repiten los CHECK de reviews
// (20261213000030_review_snippets.sql).
const (
	MinSnippetDurationMs = 5000
	MaxSnippetDurationMs = 30000
)

// reviewSnippet es el fragmento ya validado en su forma. Valid es false si
// la reseña no lleva fragmento.
type reviewSnippet struct {
	StartMs    int32
	DurationMs int32
	Valid      bool
}

func (s reviewSnippet) args() (start, duration sql.NullInt32) {
	return sql.NullInt32{Int32: s.StartMs, Valid: s.Valid}, sql.NullInt32{Int32: s.DurationMs, Valid: s.Valid}
}

// snippetShape valida lo que no depende de la canción: que los dos campos
// vayan juntos, la duración y el inicio.
func snippetShape(in ReviewInput) (reviewSnippet, error) {
	switch {
	case in.SnippetStartMs == nil && in.SnippetDurationMs == nil:
		return reviewSnippet{}, nil
	case in.SnippetStartMs == nil || in.SnippetDurationMs == nil:
		return reviewSnippet{}, domain.NewValidationError("snippet_start_ms y snippet_duration_ms deben enviarse juntos")
	}
	start, duration := *in.SnippetStartMs, *in.SnippetDurationMs
	if duration < MinSnippetDurationMs || duration > MaxSnippetDurationMs {
		return reviewSnippet{}, domain.NewValidationError(fmt.Sprintf("el fragmento debe durar entre %d y %d segundos", MinSnippetDurationMs/1000, MaxSnippetDurationMs/1000))
	}
	if start < 0 {
		return reviewSnippet{}, domain.NewValidationError("snippet_start_ms no puede ser negativo")
	}
	return reviewSnippet{StartMs: start, DurationMs: duration, Valid: true}, nil
}

var errSnippetSongOnly = domain.NewValidationError("el fragmento solo se puede agregar a reseñas de canciones")

// snippetFitsSong comprueba que el fragmento termine antes del final de la
// canción (duration_ms).
func snippetFitsSong(s reviewSnippet, songDuration sql.NullInt32) error {
	if !songDuration.Valid || songDuration.Int32 <= 0 {
		return domain.NewValidationError("no se conoce la duración de la canción; no se puede agregar un fragmento")
	}
	if int64(s.StartMs)+int64(s.DurationMs) > int64(songDuration.Int32) {
		return domain.NewValidationError("el fragmento termina después del final de la canción")
	}
	return nil
}

// checkSnippetForSong valida el fragmento contra la canción de una reseña
// nueva.
func (s *ReviewService) checkSnippetForSong(ctx context.Context, snippet reviewSnippet, songID int32) error {
	if !snippet.Valid {
		return nil
	}
	duration, err := s.reviews.GetSongDuration(ctx, songID)
	if err != nil {
		return notFoundOr(err, "reviews: leer la duración de la canción")
	}
	return snippetFitsSong(snippet, duration)
}

// checkSnippetForReview valida el fragmento contra la canción de una reseña
// existente (al editarla).
func (s *ReviewService) checkSnippetForReview(ctx context.Context, snippet reviewSnippet, reviewID uuid.UUID) error {
	if !snippet.Valid {
		return nil
	}
	row, err := s.reviews.GetReviewSong(ctx, reviewID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("reviews: leer la canción de la reseña: %w", err)
	}
	if !row.SongID.Valid {
		return errSnippetSongOnly
	}
	return snippetFitsSong(snippet, row.DurationMs)
}
