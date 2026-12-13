package services

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

const (
	// DefaultFeedTimezone es la zona con la que se define "el día" del feed
	// "popular" si el cliente no envía tz.
	DefaultFeedTimezone = "America/Mazatlan"
	// summaryConcurrency es cuántos objetivos se resumen a la vez por página:
	// cada uno puede esperar a Spotify (con su propio presupuesto).
	summaryConcurrency = 8
)

// FeedService arma los feeds de reseñas de Inicio (HOME-04).
type FeedService struct {
	store     ports.FeedStore
	summaries ports.TargetSummarizer // nil: reseñas sin target.summary
	defaultTZ string
}

// NewFeedService crea el servicio. defaultTZ vacío usa DefaultFeedTimezone;
// debe ser una zona IANA válida (la valida config).
func NewFeedService(store ports.FeedStore, summaries ports.TargetSummarizer, defaultTZ string) *FeedService {
	if defaultTZ == "" {
		defaultTZ = DefaultFeedTimezone
	}
	return &FeedService{store: store, summaries: summaries, defaultTZ: defaultTZ}
}

// Feed devuelve una página del feed tab ("popular" o "following") para
// viewerID. tz solo aplica a "popular" (vacío usa la zona por defecto).
// cursor es el next_cursor de la página anterior (vacío: primera página) y
// limit = 0 usa DefaultPageLimit.
func (s *FeedService) Feed(ctx context.Context, viewerID uuid.UUID, tab, tz, cursor string, limit int) (*domain.FeedPage, error) {
	limit, err := pageLimit(limit)
	if err != nil {
		return nil, err
	}
	switch tab {
	case domain.FeedTabPopular:
		return s.popular(ctx, viewerID, tz, cursor, limit)
	case domain.FeedTabFollowing:
		return s.following(ctx, viewerID, cursor, limit)
	default:
		return nil, domain.NewValidationError("tab debe ser popular o following")
	}
}

func (s *FeedService) popular(ctx context.Context, viewerID uuid.UUID, tz, rawCursor string, limit int) (*domain.FeedPage, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		tz = s.defaultTZ
	}
	loc, err := loadTimezone(tz)
	if err != nil {
		return nil, err
	}
	scope := "feed:" + domain.FeedTabPopular
	cur, err := decodeCursor(rawCursor, scope)
	if err != nil {
		return nil, err
	}
	// El día local se calcula en Postgres; el cursor solo es válido con la
	// misma zona con la que se generó.
	if cur != nil && cur.TZ != tz {
		return nil, domain.NewValidationError("el cursor se generó con otra zona horaria (tz)")
	}

	arg := sqlc.ListPopularFeedParams{ViewerID: viewerID, Tz: tz, MaxResults: int32(limit + 1)}
	if cur != nil {
		arg.CursorID, arg.CursorCreatedAt = cur.args()
		arg.CursorDay = sql.NullString{String: cur.Day, Valid: true}
		arg.CursorScore = sql.NullInt32{Int32: cur.Score, Valid: true}
	}
	rows, err := s.store.ListPopularFeed(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("feed: listar populares: %w", err)
	}
	page := make([]sqlc.ListReviewsByTargetRow, len(rows))
	for i, r := range rows {
		page[i] = sqlc.ListReviewsByTargetRow(r)
	}

	out := &domain.FeedPage{Tab: domain.FeedTabPopular, Timezone: tz, Limit: limit}
	page, last := trimPage(page, limit)
	if last != nil {
		out.NextCursor = keysetCursor{
			Scope:     scope,
			TZ:        tz,
			Day:       last.CreatedAt.In(loc).Format(time.DateOnly),
			Score:     last.PopularityScore.Int32,
			CreatedAt: last.CreatedAt,
			ID:        last.ID,
		}.encode()
	}
	if out.Reviews, err = s.reviews(ctx, page); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *FeedService) following(ctx context.Context, viewerID uuid.UUID, rawCursor string, limit int) (*domain.FeedPage, error) {
	scope := "feed:" + domain.FeedTabFollowing
	cur, err := decodeCursor(rawCursor, scope)
	if err != nil {
		return nil, err
	}
	arg := sqlc.ListFollowingFeedParams{ViewerID: viewerID, MaxResults: int32(limit + 1)}
	arg.CursorID, arg.CursorCreatedAt = cur.args()
	rows, err := s.store.ListFollowingFeed(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("feed: listar seguidos: %w", err)
	}
	page := make([]sqlc.ListReviewsByTargetRow, len(rows))
	for i, r := range rows {
		page[i] = sqlc.ListReviewsByTargetRow(r)
	}

	out := &domain.FeedPage{Tab: domain.FeedTabFollowing, Limit: limit}
	page, last := trimPage(page, limit)
	if last != nil {
		out.NextCursor = keysetCursor{Scope: scope, CreatedAt: last.CreatedAt, ID: last.ID}.encode()
	}
	if out.Reviews, err = s.reviews(ctx, page); err != nil {
		return nil, err
	}
	return out, nil
}

// Saved devuelve una página de las reseñas guardadas por viewerID (REV-01),
// del guardado más reciente al más antiguo, con cursor keyset (se pueden
// añadir y quitar guardados mientras se recorre). Cada reseña lleva
// saved_at y saved_by_me = true. limit = 0 usa DefaultPageLimit.
func (s *FeedService) Saved(ctx context.Context, viewerID uuid.UUID, rawCursor string, limit int) (*domain.SavedReviewsPage, error) {
	limit, err := pageLimit(limit)
	if err != nil {
		return nil, err
	}
	const scope = "saved-reviews"
	cur, err := decodeCursor(rawCursor, scope)
	if err != nil {
		return nil, err
	}
	arg := sqlc.ListSavedReviewsParams{ViewerID: viewerID, MaxResults: int32(limit + 1)}
	arg.CursorID, arg.CursorCreatedAt = cur.args()
	rows, err := s.store.ListSavedReviews(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("feed: listar guardados: %w", err)
	}

	out := &domain.SavedReviewsPage{Limit: limit}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		out.NextCursor = keysetCursor{Scope: scope, CreatedAt: last.SavedAt, ID: last.ID}.encode()
	}
	page := make([]sqlc.ListReviewsByTargetRow, len(rows))
	for i, r := range rows {
		page[i] = sqlc.ListReviewsByTargetRow{
			ID: r.ID, UserID: r.UserID, SongID: r.SongID, AlbumID: r.AlbumID, ArtistID: r.ArtistID,
			Title: r.Title, Content: r.Content, LikesCount: r.LikesCount, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			AuthorUsername: r.AuthorUsername, AuthorDisplayName: r.AuthorDisplayName, AuthorAvatarUrl: r.AuthorAvatarUrl,
			RatingScore: r.RatingScore, CommentsCount: r.CommentsCount, PopularityScore: r.PopularityScore,
			SnippetStartMs: r.SnippetStartMs, SnippetDurationMs: r.SnippetDurationMs,
			LikedByMe: r.LikedByMe, SavedByMe: r.SavedByMe, FollowingAuthor: r.FollowingAuthor,
		}
	}
	if out.Reviews, err = s.reviews(ctx, page); err != nil {
		return nil, err
	}
	for i := range out.Reviews {
		savedAt := rows[i].SavedAt
		out.Reviews[i].SavedAt = &savedAt
	}
	return out, nil
}

// UserReviews devuelve una página de las reseñas de un usuario (UUID o
// username), de la publicada más recientemente a la más antigua (PROF-01),
// con los campos sociales de viewerID. targetType ("" = todas, o song,
// album, artist) filtra por tipo de objetivo; el cursor va ligado al usuario
// y al filtro. Usuario inexistente → domain.ErrNotFound. limit = 0 usa
// DefaultPageLimit.
func (s *FeedService) UserReviews(ctx context.Context, viewerID uuid.UUID, user, targetType, rawCursor string, limit int) (*domain.UserReviewsPage, error) {
	q, err := s.userListQuery(ctx, "user-reviews", user, targetType, rawCursor, limit)
	if err != nil {
		return nil, err
	}
	limit, userID, filter, scope, cur := q.limit, q.userID, q.filter, q.scope, q.cursor

	arg := sqlc.ListUserReviewsParams{ViewerID: viewerID, UserID: userID, TargetType: filter, MaxResults: int32(limit + 1)}
	arg.CursorID, arg.CursorCreatedAt = cur.args()
	rows, err := s.store.ListUserReviews(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("feed: listar reseñas del usuario: %w", err)
	}
	total, err := s.store.CountUserReviews(ctx, sqlc.CountUserReviewsParams{UserID: userID, TargetType: filter})
	if err != nil {
		return nil, fmt.Errorf("feed: contar reseñas del usuario: %w", err)
	}
	page := make([]sqlc.ListReviewsByTargetRow, len(rows))
	for i, r := range rows {
		page[i] = sqlc.ListReviewsByTargetRow(r)
	}

	out := &domain.UserReviewsPage{UserID: userID, Limit: limit, Total: total}
	if targetType != "" {
		out.TargetType = &targetType
	}
	page, last := trimPage(page, limit)
	if last != nil {
		out.NextCursor = keysetCursor{Scope: scope, CreatedAt: last.CreatedAt, ID: last.ID}.encode()
	}
	if out.Reviews, err = s.reviews(ctx, page); err != nil {
		return nil, err
	}
	return out, nil
}

// userListQuery son los parámetros validados de un listado por usuario
// (PROF-01 y PROF-02).
type userListQuery struct {
	limit  int
	userID uuid.UUID
	filter sql.NullString
	scope  string
	cursor *keysetCursor
}

// userListQuery valida limit y target_type, resuelve el usuario (UUID o
// username; domain.ErrNotFound si no existe) y decodifica el cursor, que va
// ligado a kind, al usuario y al filtro.
func (s *FeedService) userListQuery(ctx context.Context, kind, user, targetType, rawCursor string, limit int) (*userListQuery, error) {
	limit, err := pageLimit(limit)
	if err != nil {
		return nil, err
	}
	switch targetType {
	case "", domain.TargetSong, domain.TargetAlbum, domain.TargetArtist:
	default:
		return nil, domain.NewValidationError("target_type debe ser song, album o artist")
	}
	id, username, err := parseUserRef(user)
	if err != nil {
		return nil, err
	}
	userID, err := s.store.ResolveUserID(ctx, sqlc.ResolveUserIDParams{ID: id, Username: username})
	if err != nil {
		return nil, notFoundOr(err, "feed: resolver usuario")
	}
	scope := kind + ":" + userID.String() + ":" + targetType
	cur, err := decodeCursor(rawCursor, scope)
	if err != nil {
		return nil, err
	}
	return &userListQuery{
		limit: limit, userID: userID, scope: scope, cursor: cur,
		filter: sql.NullString{String: targetType, Valid: targetType != ""},
	}, nil
}

// UserRatings devuelve una página del historial de calificaciones de un
// usuario (UUID o username), del último cambio de puntaje al más antiguo
// (PROF-02), con el resumen de cada objetivo y la reseña del usuario sobre
// él si la hay. targetType y el cursor funcionan como en UserReviews.
func (s *FeedService) UserRatings(ctx context.Context, user, targetType, rawCursor string, limit int) (*domain.UserRatingsPage, error) {
	q, err := s.userListQuery(ctx, "user-ratings", user, targetType, rawCursor, limit)
	if err != nil {
		return nil, err
	}
	arg := sqlc.ListUserRatingsParams{UserID: q.userID, TargetType: q.filter, MaxResults: int32(q.limit + 1)}
	arg.CursorID, arg.CursorUpdatedAt = q.cursor.args()
	rows, err := s.store.ListUserRatings(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("feed: listar calificaciones del usuario: %w", err)
	}
	total, err := s.store.CountUserRatings(ctx, sqlc.CountUserRatingsParams{UserID: q.userID, TargetType: q.filter})
	if err != nil {
		return nil, fmt.Errorf("feed: contar calificaciones del usuario: %w", err)
	}

	out := &domain.UserRatingsPage{UserID: q.userID, Limit: q.limit, Total: total, Ratings: make([]domain.UserRating, 0, len(rows))}
	if targetType != "" {
		out.TargetType = &targetType
	}
	if len(rows) > q.limit {
		rows = rows[:q.limit]
		last := rows[q.limit-1]
		out.NextCursor = keysetCursor{Scope: q.scope, CreatedAt: last.UpdatedAt, ID: last.ID}.encode()
	}
	targets := make([]domain.Target, len(rows))
	for i, r := range rows {
		targets[i] = targetFromColumns(r.SongID, r.AlbumID, r.ArtistID)
		out.Ratings = append(out.Ratings, domain.UserRating{
			ID: r.ID, Score: r.Score, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ReviewID: r.ReviewID,
			Target: targetRefFromColumns(r.SongID, r.AlbumID, r.ArtistID),
		})
	}
	summaries, err := summarizeTargets(ctx, s.summaries, targets)
	if err != nil {
		return nil, err
	}
	for i := range out.Ratings {
		out.Ratings[i].Target.Summary = summaries[targets[i]]
	}
	return out, nil
}

// trimPage recorta la fila de más que se pidió para saber si hay otra
// página. last es la última fila entregada si la hay (nil: no hay más).
func trimPage(rows []sqlc.ListReviewsByTargetRow, limit int) ([]sqlc.ListReviewsByTargetRow, *sqlc.ListReviewsByTargetRow) {
	if len(rows) <= limit {
		return rows, nil
	}
	rows = rows[:limit]
	return rows, &rows[limit-1]
}

// reviews convierte las filas y adjunta el resumen de cada objetivo. Los
// objetivos se resumen una vez cada uno y en paralelo (como máximo
// summaryConcurrency a la vez).
func (s *FeedService) reviews(ctx context.Context, rows []sqlc.ListReviewsByTargetRow) ([]domain.Review, error) {
	out := make([]domain.Review, len(rows))
	targets := make([]domain.Target, len(rows))
	for i, r := range rows {
		out[i] = reviewFromRow(r)
		targets[i] = targetFromColumns(r.SongID, r.AlbumID, r.ArtistID)
	}
	summaries, err := summarizeTargets(ctx, s.summaries, targets)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Target.Summary = summaries[targets[i]]
	}
	return out, nil
}

// summarizeTargets resume cada objetivo distinto una sola vez.
func summarizeTargets(ctx context.Context, summaries ports.TargetSummarizer, targets []domain.Target) (map[domain.Target]any, error) {
	result := map[domain.Target]any{}
	if summaries == nil {
		return result, nil
	}
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		firstErr error
		sem      = make(chan struct{}, summaryConcurrency)
	)
	seen := map[domain.Target]bool{}
	for _, t := range targets {
		if seen[t] {
			continue
		}
		seen[t] = true
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			summary, err := targetSummary(ctx, summaries, t)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			result[t] = summary
		}()
	}
	wg.Wait()
	return result, firstErr
}

// loadTimezone valida una zona IANA. "Local" depende del servidor y no se
// acepta.
func loadTimezone(tz string) (*time.Location, error) {
	invalid := domain.NewValidationError(fmt.Sprintf("tz inválida (%q): se espera una zona IANA, p. ej. America/Mexico_City", tz))
	if tz == "Local" || len(tz) > 64 {
		return nil, invalid
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, invalid
	}
	return loc, nil
}
