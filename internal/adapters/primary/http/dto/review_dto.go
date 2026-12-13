package dto

// RatingRequest es el cuerpo de POST /api/v1/ratings. Score es puntero para
// distinguir un score ausente de uno enviado.
type RatingRequest struct {
	TargetType string   `json:"target_type"`
	TargetID   string   `json:"target_id"`
	Score      *float64 `json:"score"`
}

// CreateReviewRequest es el cuerpo de POST /api/v1/reviews.
// SnippetStartMs y SnippetDurationMs son el fragmento (REV-03): van juntos
// o ninguno (null equivale a omitirlos), solo en reseñas de canciones.
type CreateReviewRequest struct {
	TargetType        string  `json:"target_type"`
	TargetID          string  `json:"target_id"`
	Title             *string `json:"title,omitempty"`
	Content           string  `json:"content"`
	SnippetStartMs    *int32  `json:"snippet_start_ms,omitempty"`
	SnippetDurationMs *int32  `json:"snippet_duration_ms,omitempty"`
}

// UpdateReviewRequest es el cuerpo de PUT /api/v1/reviews/{id}. Reemplaza
// título, contenido y fragmento: omitir title deja la reseña sin título, y
// omitir el fragmento lo quita.
type UpdateReviewRequest struct {
	Title             *string `json:"title,omitempty"`
	Content           string  `json:"content"`
	SnippetStartMs    *int32  `json:"snippet_start_ms,omitempty"`
	SnippetDurationMs *int32  `json:"snippet_duration_ms,omitempty"`
}

// CreateCommentRequest es el cuerpo de POST /api/v1/reviews/{id}/comments.
// ParentID (UUID) convierte el comentario en una respuesta.
type CreateCommentRequest struct {
	Content  string  `json:"content"`
	ParentID *string `json:"parent_id,omitempty"`
}

// UpdateCommentRequest es el cuerpo de PUT /api/v1/comments/{id}.
type UpdateCommentRequest struct {
	Content string `json:"content"`
}
