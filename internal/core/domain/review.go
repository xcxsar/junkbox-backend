package domain

import (
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// Errores de calificaciones y reseñas. Los handlers los traducen a HTTP.
var (
	// ErrForbidden: la calificación o reseña pertenece a otro usuario.
	ErrForbidden = errors.New("social: el recurso pertenece a otro usuario")
	// ErrReviewAlreadyExists: el usuario ya reseñó ese objetivo; se edita
	// con PUT /reviews/{id}.
	ErrReviewAlreadyExists = errors.New("social: ya existe una reseña del usuario para este objetivo")
	// ErrReviewNotFoundForTarget: el usuario no ha reseñado ese objetivo
	// (GET /reviews/my, REV-02). 404, con un mensaje distinto al de un
	// objetivo inexistente.
	ErrReviewNotFoundForTarget = errors.New("social: el usuario no ha reseñado este objetivo")
)

// ReviewExistsError es el 409 de publicar una segunda reseña sobre el mismo
// objetivo (REV-02): lleva el id de la que ya existe para editarla con
// PUT /reviews/{id}. errors.Is(err, ErrReviewAlreadyExists) sigue valiendo.
type ReviewExistsError struct {
	ReviewID uuid.UUID
}

func (e *ReviewExistsError) Error() string { return ErrReviewAlreadyExists.Error() }

func (e *ReviewExistsError) Is(target error) bool { return target == ErrReviewAlreadyExists }

// Tipos de objetivo que se pueden calificar y reseñar.
const (
	TargetSong   = "song"
	TargetAlbum  = "album"
	TargetArtist = "artist"
)

// Target es un objetivo del catálogo ya resuelto a su id local. Según Type,
// solo uno de SongID, AlbumID o ArtistID tiene valor.
type Target struct {
	Type     string
	SongID   int32
	AlbumID  uuid.UUID
	ArtistID uuid.UUID
}

// Ref devuelve la representación pública del objetivo.
func (t Target) Ref() TargetRef {
	switch t.Type {
	case TargetSong:
		return TargetRef{Type: t.Type, ID: strconv.Itoa(int(t.SongID))}
	case TargetAlbum:
		return TargetRef{Type: t.Type, ID: t.AlbumID.String()}
	default:
		return TargetRef{Type: t.Type, ID: t.ArtistID.String()}
	}
}

// TargetRef identifica un objetivo en las respuestas: id entero (canción) o
// UUID (álbum o artista), siempre el local. Summary solo se llena en las
// reseñas, para que el cliente pinte la tarjeta sin pedir el detalle:
// *Track, *Album (sin pistas) o *Artist según Type. Es un puntero para que
// TargetRef siga siendo comparable.
type TargetRef struct {
	Type    string `json:"type"`
	ID      string `json:"id"`
	Summary any    `json:"summary,omitempty"`
}

// RatingStats son las estadísticas de calificación de un objetivo del
// catálogo. Average es nil mientras no haya votos.
type RatingStats struct {
	Count   int32    `json:"count"`
	Average *float64 `json:"average"`
	// Distribution son los votos por media estrella (RATE-01), solo en el
	// detalle de canción, álbum y artista: siempre las 10 claves
	// ("0.5" … "5"), con 0 si no hay votos. Cómo agruparlas para mostrarlas
	// lo decide el frontend.
	Distribution map[string]int32 `json:"distribution,omitempty"`
}

// RatingScores son los puntajes posibles, de 0.5 a 5.0 en pasos de 0.5.
var RatingScores = []float64{0.5, 1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5}

// Rating es el voto de un usuario sobre un objetivo (0.5 a 5.0).
type Rating struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Target    TargetRef `json:"target"`
	Score     float64   `json:"score"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ReviewAuthor es el perfil público del autor de una reseña.
type ReviewAuthor struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
}

// Review es una reseña. RatingScore es el voto actual del autor sobre el
// mismo objetivo (nil si no calificó). CommentsCount cuenta los comentarios
// visibles (raíces y respuestas). LikedByMe, SavedByMe y FollowingAuthor
// son del usuario que pide. Cuántas veces se guardó no se expone: guardar es
// privado (REV-01). SnippetStartMs y SnippetDurationMs son el fragmento que
// eligió el autor (REV-03), solo en reseñas de canciones; los dos son nil si
// no hay fragmento.
type Review struct {
	ID                uuid.UUID    `json:"id"`
	Target            TargetRef    `json:"target"`
	Title             *string      `json:"title"`
	Content           string       `json:"content"`
	SnippetStartMs    *int32       `json:"snippet_start_ms"`
	SnippetDurationMs *int32       `json:"snippet_duration_ms"`
	RatingScore       *float64     `json:"rating_score"`
	LikesCount        int32        `json:"likes_count"`
	CommentsCount     int32        `json:"comments_count"`
	LikedByMe         bool         `json:"liked_by_me"`
	SavedByMe         bool         `json:"saved_by_me"`
	FollowingAuthor   bool         `json:"following_author"`
	Author            ReviewAuthor `json:"author"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
	// SavedAt es cuándo la guardó el usuario; solo en el listado de
	// guardados (REV-01).
	SavedAt *time.Time `json:"saved_at,omitempty"`
}

// ReviewPage es la respuesta de GET /reviews. Count es el número de reseñas
// de esta página y Total el de todas las del objetivo.
type ReviewPage struct {
	Target  TargetRef `json:"target"`
	Page    int       `json:"page"`
	Limit   int       `json:"limit"`
	Count   int       `json:"count"`
	Total   int64     `json:"total"`
	Reviews []Review  `json:"reviews"`
}
