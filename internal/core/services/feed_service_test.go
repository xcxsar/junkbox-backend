package services

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// fakeFeed devuelve rows tal cual (la BD ordena y filtra) y guarda los
// parámetros recibidos.
type fakeFeed struct {
	popular       []sqlc.ListPopularFeedRow
	following     []sqlc.ListFollowingFeedRow
	lastPopular   sqlc.ListPopularFeedParams
	lastFollowing sqlc.ListFollowingFeedParams
	saved         []sqlc.ListSavedReviewsRow
	lastSaved     sqlc.ListSavedReviewsParams
	// PROF-01: usuarios por username y reseñas por usuario.
	usernames map[string]uuid.UUID
	byUser    map[uuid.UUID][]sqlc.ListUserReviewsRow
	lastUser  sqlc.ListUserReviewsParams
	lastCount sqlc.CountUserReviewsParams
	// PROF-02.
	ratings         map[uuid.UUID][]sqlc.ListUserRatingsRow
	lastRatings     sqlc.ListUserRatingsParams
	lastRatingCount sqlc.CountUserRatingsParams
}

func (f *fakeFeed) ListUserRatings(_ context.Context, arg sqlc.ListUserRatingsParams) ([]sqlc.ListUserRatingsRow, error) {
	f.lastRatings = arg
	return f.ratings[arg.UserID], nil
}

func (f *fakeFeed) CountUserRatings(_ context.Context, arg sqlc.CountUserRatingsParams) (int64, error) {
	f.lastRatingCount = arg
	return int64(len(f.ratings[arg.UserID])), nil
}

func (f *fakeFeed) ResolveUserID(_ context.Context, arg sqlc.ResolveUserIDParams) (uuid.UUID, error) {
	for name, id := range f.usernames {
		if id == arg.ID || name == arg.Username {
			return id, nil
		}
	}
	return uuid.Nil, sql.ErrNoRows
}

func (f *fakeFeed) ListUserReviews(_ context.Context, arg sqlc.ListUserReviewsParams) ([]sqlc.ListUserReviewsRow, error) {
	f.lastUser = arg
	return f.byUser[arg.UserID], nil
}

func (f *fakeFeed) CountUserReviews(_ context.Context, arg sqlc.CountUserReviewsParams) (int64, error) {
	f.lastCount = arg
	return int64(len(f.byUser[arg.UserID])) + 10, nil
}

func (f *fakeFeed) ListSavedReviews(_ context.Context, arg sqlc.ListSavedReviewsParams) ([]sqlc.ListSavedReviewsRow, error) {
	f.lastSaved = arg
	return f.saved, nil
}

func (f *fakeFeed) ListPopularFeed(_ context.Context, arg sqlc.ListPopularFeedParams) ([]sqlc.ListPopularFeedRow, error) {
	f.lastPopular = arg
	return f.popular, nil
}

func (f *fakeFeed) ListFollowingFeed(_ context.Context, arg sqlc.ListFollowingFeedParams) ([]sqlc.ListFollowingFeedRow, error) {
	f.lastFollowing = arg
	return f.following, nil
}

func feedRow(createdAt time.Time, score int32, songID int32) sqlc.ListPopularFeedRow {
	r := sqlc.ListPopularFeedRow{ID: uuid.New(), UserID: uuid.New(), Content: "Muy buena.", CreatedAt: createdAt, AuthorUsername: "autor"}
	r.SongID.Int32, r.SongID.Valid = songID, true
	r.PopularityScore.Int32, r.PopularityScore.Valid = score, true
	return r
}

func TestFeedPopularPaginaConCursor(t *testing.T) {
	// 23:30 del 16 en Mazatlán (UTC-7) es el 17 en UTC: el día del cursor
	// debe salir de la zona pedida.
	late := time.Date(2026, 11, 17, 6, 30, 0, 0, time.UTC)
	store := &fakeFeed{popular: []sqlc.ListPopularFeedRow{feedRow(late, 5, 1), feedRow(late.Add(-time.Hour), 3, 2), feedRow(late.Add(-2*time.Hour), 1, 3)}}
	summaries := &fakeSummarizer{}
	svc := NewFeedService(store, summaries, "")
	viewer := uuid.New()

	page, err := svc.Feed(context.Background(), viewer, domain.FeedTabPopular, "", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if store.lastPopular.Tz != DefaultFeedTimezone || store.lastPopular.MaxResults != 3 || store.lastPopular.ViewerID != viewer || store.lastPopular.CursorID != nil {
		t.Fatalf("parámetros de la primera página: %+v", store.lastPopular)
	}
	if len(page.Reviews) != 2 || page.NextCursor == nil || page.Timezone != DefaultFeedTimezone {
		t.Fatalf("página inesperada: %+v", page)
	}
	if page.Reviews[0].Target.Summary == nil || len(summaries.calls) != 2 {
		t.Fatalf("cada reseña debía traer su resumen: %d llamadas", len(summaries.calls))
	}

	if _, err := svc.Feed(context.Background(), viewer, domain.FeedTabPopular, "", *page.NextCursor, 2); err != nil {
		t.Fatal(err)
	}
	arg := store.lastPopular
	second := store.popular[1]
	if arg.CursorID == nil || *arg.CursorID != second.ID || !arg.CursorCreatedAt.Time.Equal(second.CreatedAt) || arg.CursorScore.Int32 != 3 {
		t.Fatalf("el cursor debía apuntar a la última reseña entregada: %+v", arg)
	}
	if arg.CursorDay.String != "2026-11-16" {
		t.Fatalf("día del cursor = %q, esperaba el día local 2026-11-16", arg.CursorDay.String)
	}
}

func TestFeedUltimaPaginaSinCursor(t *testing.T) {
	store := &fakeFeed{popular: []sqlc.ListPopularFeedRow{feedRow(time.Now(), 0, 1)}}
	page, err := NewFeedService(store, nil, "").Feed(context.Background(), uuid.New(), domain.FeedTabPopular, "UTC", "", 5)
	if err != nil {
		t.Fatal(err)
	}
	if page.NextCursor != nil || len(page.Reviews) != 1 || page.Reviews[0].Target.Summary != nil {
		t.Fatalf("página inesperada: %+v", page)
	}
}

func TestFeedResumeCadaObjetivoUnaVez(t *testing.T) {
	now := time.Now()
	store := &fakeFeed{popular: []sqlc.ListPopularFeedRow{feedRow(now, 2, 7), feedRow(now, 1, 7), feedRow(now, 0, 8)}}
	summaries := &fakeSummarizer{}
	if _, err := NewFeedService(store, summaries, "").Feed(context.Background(), uuid.New(), domain.FeedTabPopular, "", "", 0); err != nil {
		t.Fatal(err)
	}
	if len(summaries.calls) != 2 {
		t.Fatalf("dos objetivos distintos, hubo %d resúmenes", len(summaries.calls))
	}
}

func TestFeedFollowing(t *testing.T) {
	r := sqlc.ListFollowingFeedRow(feedRow(time.Now(), 0, 1))
	r.FollowingAuthor = true
	store := &fakeFeed{following: []sqlc.ListFollowingFeedRow{r, sqlc.ListFollowingFeedRow(feedRow(time.Now().Add(-time.Minute), 0, 2))}}
	svc := NewFeedService(store, nil, "")

	page, err := svc.Feed(context.Background(), uuid.New(), domain.FeedTabFollowing, "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Tab != domain.FeedTabFollowing || page.Timezone != "" || len(page.Reviews) != 1 || !page.Reviews[0].FollowingAuthor || page.NextCursor == nil {
		t.Fatalf("página inesperada: %+v", page)
	}
	if _, err := svc.Feed(context.Background(), uuid.New(), domain.FeedTabFollowing, "", *page.NextCursor, 1); err != nil {
		t.Fatal(err)
	}
	if store.lastFollowing.CursorID == nil || *store.lastFollowing.CursorID != r.ID {
		t.Fatalf("cursor inesperado: %+v", store.lastFollowing)
	}
}

func TestFeedValidaciones(t *testing.T) {
	store := &fakeFeed{popular: []sqlc.ListPopularFeedRow{feedRow(time.Now(), 0, 1), feedRow(time.Now(), 0, 2)}}
	svc := NewFeedService(store, nil, "")
	ctx := context.Background()
	first, err := svc.Feed(ctx, uuid.New(), domain.FeedTabPopular, "America/Mexico_City", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][4]string{ // tab, tz, cursor, descripción
		"tab vacío":              {"", "", ""},
		"tab desconocido":        {"trending", "", ""},
		"tz inválida":            {domain.FeedTabPopular, "Mars/Base", ""},
		"tz Local":               {domain.FeedTabPopular, "Local", ""},
		"cursor basura":          {domain.FeedTabPopular, "", "no-es-un-cursor"},
		"cursor de otra tz":      {domain.FeedTabPopular, "UTC", *first.NextCursor},
		"cursor de otra pestaña": {domain.FeedTabFollowing, "", *first.NextCursor},
	}
	for name, c := range cases {
		_, err := svc.Feed(ctx, uuid.New(), c[0], c[1], c[2], 0)
		var v *domain.ValidationError
		if !errors.As(err, &v) {
			t.Errorf("%s: esperaba ValidationError, obtuve %v", name, err)
		}
	}
	for _, limit := range []int{-1, MaxPageLimit + 1} {
		_, err := svc.Feed(ctx, uuid.New(), domain.FeedTabPopular, "", "", limit)
		var v *domain.ValidationError
		if !errors.As(err, &v) {
			t.Errorf("limit %d: esperaba ValidationError, obtuve %v", limit, err)
		}
	}
}

// --- guardados (REV-01) ---

func savedRow(savedAt time.Time, songID int32) sqlc.ListSavedReviewsRow {
	r := sqlc.ListSavedReviewsRow{ID: uuid.New(), UserID: uuid.New(), Content: "Muy buena.", CreatedAt: savedAt.Add(-48 * time.Hour), AuthorUsername: "autor", SavedByMe: true, LikedByMe: true, SavedAt: savedAt}
	r.SongID.Int32, r.SongID.Valid = songID, true
	return r
}

func TestSavedPaginaPorFechaDeGuardado(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	rows := []sqlc.ListSavedReviewsRow{savedRow(now, 1), savedRow(now.Add(-time.Hour), 2), savedRow(now.Add(-2*time.Hour), 3)}
	store := &fakeFeed{saved: rows}
	summaries := &fakeSummarizer{}
	svc := NewFeedService(store, summaries, "")
	viewer := uuid.New()

	page, err := svc.Saved(context.Background(), viewer, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if store.lastSaved.ViewerID != viewer || store.lastSaved.MaxResults != 3 || store.lastSaved.CursorID != nil {
		t.Fatalf("parámetros: %+v", store.lastSaved)
	}
	if len(page.Reviews) != 2 || page.NextCursor == nil || page.Limit != 2 {
		t.Fatalf("página: %+v", page)
	}
	r := page.Reviews[0]
	if !r.SavedByMe || !r.LikedByMe || r.SavedAt == nil || !r.SavedAt.Equal(now) || r.Target.Summary == nil {
		t.Errorf("reseña guardada: %+v", r)
	}

	// La segunda página parte del saved_at de la última entregada (no de la
	// fecha de la reseña).
	store.saved = rows[2:]
	page, err = svc.Saved(context.Background(), viewer, *page.NextCursor, 2)
	if err != nil {
		t.Fatal(err)
	}
	if *store.lastSaved.CursorID != rows[1].ID || !store.lastSaved.CursorCreatedAt.Time.Equal(rows[1].SavedAt) {
		t.Errorf("cursor: %+v", store.lastSaved)
	}
	if len(page.Reviews) != 1 || page.NextCursor != nil {
		t.Errorf("última página: %+v", page)
	}
}

func TestSavedValidaCursorYLimit(t *testing.T) {
	svc := NewFeedService(&fakeFeed{}, nil, "")
	ctx := context.Background()
	if _, err := svc.Saved(ctx, uuid.New(), "basura", 0); err == nil {
		t.Error("cursor mal formado")
	}
	feedCursor := keysetCursor{Scope: "feed:following", CreatedAt: time.Now(), ID: uuid.New()}.encode()
	if _, err := svc.Saved(ctx, uuid.New(), *feedCursor, 0); err == nil {
		t.Error("un cursor de otro listado debe rechazarse")
	}
	if _, err := svc.Saved(ctx, uuid.New(), "", MaxPageLimit+1); err == nil {
		t.Error("limit fuera de rango")
	}
	page, err := svc.Saved(ctx, uuid.New(), "", 0)
	if err != nil || page.Limit != DefaultPageLimit || page.Reviews == nil || len(page.Reviews) != 0 {
		t.Errorf("sin guardados: %+v %v", page, err)
	}
}

// PROF-01: reseñas de un usuario.
func TestUserReviews(t *testing.T) {
	author, viewer := uuid.New(), uuid.New()
	now := time.Now()
	row := func(at time.Time) sqlc.ListUserReviewsRow {
		r := sqlc.ListUserReviewsRow{ID: uuid.New(), UserID: author, Content: "Muy buena.", CreatedAt: at, AuthorUsername: "autor", LikedByMe: true}
		r.SongID.Int32, r.SongID.Valid = 7, true
		return r
	}
	store := &fakeFeed{
		usernames: map[string]uuid.UUID{"autor": author},
		byUser:    map[uuid.UUID][]sqlc.ListUserReviewsRow{author: {row(now), row(now.Add(-time.Hour)), row(now.Add(-2 * time.Hour))}},
	}
	summaries := &fakeSummarizer{}
	svc := NewFeedService(store, summaries, "")
	ctx := context.Background()

	// Por username, con limit 2: hay otra página.
	page, err := svc.UserReviews(ctx, viewer, "autor", "", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if page.UserID != author || page.Limit != 2 || page.Total != 13 || page.TargetType != nil || len(page.Reviews) != 2 || page.NextCursor == nil {
		t.Fatalf("página inesperada: %+v", page)
	}
	if store.lastUser.ViewerID != viewer || store.lastUser.MaxResults != 3 || store.lastUser.TargetType.Valid || store.lastCount.TargetType.Valid {
		t.Fatalf("parámetros: %+v / %+v", store.lastUser, store.lastCount)
	}
	if r := page.Reviews[0]; !r.LikedByMe || r.Target.Type != domain.TargetSong || r.Target.Summary == nil {
		t.Errorf("la reseña debía traer los campos sociales y el resumen: %+v", r)
	}

	// Segunda página por UUID: el cursor apunta a la última entregada.
	if _, err := svc.UserReviews(ctx, viewer, author.String(), "", *page.NextCursor, 2); err != nil {
		t.Fatal(err)
	}
	if second := store.byUser[author][1]; store.lastUser.CursorID == nil || *store.lastUser.CursorID != second.ID {
		t.Errorf("cursor: %+v", store.lastUser)
	}

	// Con filtro: se pasa a las dos consultas, sale en la respuesta y el
	// cursor de antes (sin filtro) ya no sirve.
	page, err = svc.UserReviews(ctx, viewer, "autor", domain.TargetAlbum, "", 0)
	if err != nil || page.TargetType == nil || *page.TargetType != "album" || page.Limit != DefaultPageLimit {
		t.Fatalf("con filtro: %+v, %v", page, err)
	}
	if store.lastUser.TargetType.String != "album" || store.lastCount.TargetType.String != "album" {
		t.Errorf("el filtro no llegó a las consultas: %+v / %+v", store.lastUser, store.lastCount)
	}
	first, _ := svc.UserReviews(ctx, viewer, "autor", "", "", 1)
	var verr *domain.ValidationError
	if _, err := svc.UserReviews(ctx, viewer, "autor", domain.TargetAlbum, *first.NextCursor, 1); !errors.As(err, &verr) {
		t.Errorf("cursor de otro filtro: %v, esperaba 400", err)
	}

	// Errores.
	other := uuid.New()
	store.usernames["otro"] = other
	if _, err := svc.UserReviews(ctx, viewer, "otro", "", *first.NextCursor, 1); !errors.As(err, &verr) {
		t.Errorf("cursor de otro usuario: %v", err)
	}
	if _, err := svc.UserReviews(ctx, viewer, "nadie", "", "", 0); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("usuario inexistente: %v", err)
	}
	for name, call := range map[string]func() error{
		"id inválido":     func() error { _, err := svc.UserReviews(ctx, viewer, "a b", "", "", 0); return err },
		"target_type":     func() error { _, err := svc.UserReviews(ctx, viewer, "autor", "track", "", 0); return err },
		"limit":           func() error { _, err := svc.UserReviews(ctx, viewer, "autor", "", "", 51); return err },
		"cursor corrupto": func() error { _, err := svc.UserReviews(ctx, viewer, "autor", "", "xyz", 0); return err },
	} {
		if err := call(); !errors.As(err, &verr) {
			t.Errorf("%s: %v, esperaba 400", name, err)
		}
	}

	// Sin reseñas: lista vacía, no null.
	empty, err := svc.UserReviews(ctx, viewer, "otro", "", "", 0)
	if err != nil || empty.Reviews == nil || len(empty.Reviews) != 0 || empty.NextCursor != nil {
		t.Errorf("sin reseñas: %+v, %v", empty, err)
	}
}

// PROF-02: historial de calificaciones de un usuario.
func TestUserRatings(t *testing.T) {
	user := uuid.New()
	album, review := uuid.New(), uuid.New()
	now := time.Now()
	songRow := sqlc.ListUserRatingsRow{ID: uuid.New(), Score: 4.5, CreatedAt: now.Add(-48 * time.Hour), UpdatedAt: now, ReviewID: &review}
	songRow.SongID.Int32, songRow.SongID.Valid = 7, true
	albumRow := sqlc.ListUserRatingsRow{ID: uuid.New(), Score: 3, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour), AlbumID: &album}
	store := &fakeFeed{
		usernames: map[string]uuid.UUID{"melomana": user},
		ratings:   map[uuid.UUID][]sqlc.ListUserRatingsRow{user: {songRow, albumRow}},
	}
	summaries := &fakeSummarizer{}
	svc := NewFeedService(store, summaries, "")
	ctx := context.Background()

	page, err := svc.UserRatings(ctx, "melomana", "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.UserID != user || page.Total != 2 || page.Limit != 1 || page.TargetType != nil || len(page.Ratings) != 1 || page.NextCursor == nil {
		t.Fatalf("página: %+v", page)
	}
	r := page.Ratings[0]
	if r.Score != 4.5 || r.ReviewID == nil || *r.ReviewID != review || r.Target.Type != domain.TargetSong || r.Target.ID != "7" || r.Target.Summary == nil {
		t.Errorf("calificación: %+v", r)
	}
	// El cursor es (updated_at, id) de la última entregada.
	if _, err := svc.UserRatings(ctx, user.String(), "", *page.NextCursor, 1); err != nil {
		t.Fatal(err)
	}
	if c := store.lastRatings; c.CursorID == nil || *c.CursorID != songRow.ID || !c.CursorUpdatedAt.Time.Equal(songRow.UpdatedAt) {
		t.Errorf("cursor: %+v", c)
	}
	// Con filtro; el cursor no sirve para otro filtro ni para las reseñas.
	filtered, err := svc.UserRatings(ctx, "melomana", domain.TargetAlbum, "", 0)
	if err != nil || filtered.TargetType == nil || *filtered.TargetType != "album" || store.lastRatings.TargetType.String != "album" || store.lastRatingCount.TargetType.String != "album" {
		t.Fatalf("filtro: %+v, %v", filtered, err)
	}
	var verr *domain.ValidationError
	if _, err := svc.UserRatings(ctx, "melomana", domain.TargetAlbum, *page.NextCursor, 1); !errors.As(err, &verr) {
		t.Errorf("cursor de otro filtro: %v", err)
	}
	store.byUser = map[uuid.UUID][]sqlc.ListUserReviewsRow{}
	if _, err := svc.UserReviews(ctx, uuid.New(), "melomana", "", *page.NextCursor, 1); !errors.As(err, &verr) {
		t.Errorf("cursor de calificaciones en reseñas: %v", err)
	}
	// Errores y lista vacía.
	if _, err := svc.UserRatings(ctx, "nadie", "", "", 0); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("inexistente: %v", err)
	}
	if _, err := svc.UserRatings(ctx, "melomana", "track", "", 0); !errors.As(err, &verr) {
		t.Errorf("target_type: %v", err)
	}
	store.usernames["vacio"] = uuid.New()
	empty, err := svc.UserRatings(ctx, "vacio", "", "", 0)
	if err != nil || empty.Ratings == nil || len(empty.Ratings) != 0 || empty.NextCursor != nil || empty.Total != 0 {
		t.Errorf("sin calificaciones: %+v, %v", empty, err)
	}
}
