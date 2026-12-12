package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// fakeSocial guarda seguimientos y Me gusta en memoria.
type fakeSocial struct {
	users   map[uuid.UUID]string // id → username
	follows map[[2]uuid.UUID]bool
	likes   map[[2]uuid.UUID]bool
	saves   map[[2]uuid.UUID]bool
	reviews map[uuid.UUID]bool
	saveErr error
	lastArg sqlc.GetPublicProfileParams
	// stats son las columnas de calificaciones que devuelve el perfil.
	stats sqlc.GetPublicProfileRow

	// Búsqueda de usuarios: lo que devuelve y con qué se llamó.
	searchRows  []sqlc.SearchUsersRow
	searchCalls []sqlc.SearchUsersParams
}

func newFakeSocial() *fakeSocial {
	return &fakeSocial{users: map[uuid.UUID]string{}, follows: map[[2]uuid.UUID]bool{}, likes: map[[2]uuid.UUID]bool{}, saves: map[[2]uuid.UUID]bool{}, reviews: map[uuid.UUID]bool{}}
}

func (f *fakeSocial) GetPublicProfile(_ context.Context, arg sqlc.GetPublicProfileParams) (sqlc.GetPublicProfileRow, error) {
	f.lastArg = arg
	for id, name := range f.users {
		if id == arg.ID || name == arg.Username {
			var followers int64
			for k := range f.follows {
				if k[1] == id {
					followers++
				}
			}
			row := f.stats
			row.ID, row.Username, row.FollowersCount, row.FollowedByMe = id, name, followers, f.follows[[2]uuid.UUID{arg.ViewerID, id}]
			return row, nil
		}
	}
	return sqlc.GetPublicProfileRow{}, sql.ErrNoRows
}

func (f *fakeSocial) FollowUser(_ context.Context, arg sqlc.FollowUserParams) error {
	f.follows[[2]uuid.UUID{arg.FollowerID, arg.FolloweeID}] = true
	return nil
}

func (f *fakeSocial) UnfollowUser(_ context.Context, arg sqlc.UnfollowUserParams) error {
	delete(f.follows, [2]uuid.UUID{arg.FollowerID, arg.FolloweeID})
	return nil
}

func (f *fakeSocial) ListFollowers(_ context.Context, arg sqlc.ListFollowersParams) ([]sqlc.ListFollowersRow, error) {
	var out []sqlc.ListFollowersRow
	for k := range f.follows {
		if k[1] == arg.UserID {
			out = append(out, sqlc.ListFollowersRow{ID: k[0], Username: f.users[k[0]]})
		}
	}
	return out, nil
}

func (f *fakeSocial) ListFollowing(_ context.Context, _ sqlc.ListFollowingParams) ([]sqlc.ListFollowingRow, error) {
	return nil, nil
}

func (f *fakeSocial) SearchUsers(_ context.Context, arg sqlc.SearchUsersParams) ([]sqlc.SearchUsersRow, error) {
	f.searchCalls = append(f.searchCalls, arg)
	return f.searchRows, nil
}

func (f *fakeSocial) LikeReview(_ context.Context, arg sqlc.LikeReviewParams) error {
	f.likes[[2]uuid.UUID{arg.ReviewID, arg.UserID}] = true
	return nil
}

func (f *fakeSocial) SaveReview(_ context.Context, arg sqlc.SaveReviewParams) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.saves[[2]uuid.UUID{arg.ReviewID, arg.UserID}] = true
	return nil
}

func (f *fakeSocial) UnsaveReview(_ context.Context, arg sqlc.UnsaveReviewParams) error {
	delete(f.saves, [2]uuid.UUID{arg.ReviewID, arg.UserID})
	return nil
}

func (f *fakeSocial) UnlikeReview(_ context.Context, arg sqlc.UnlikeReviewParams) error {
	delete(f.likes, [2]uuid.UUID{arg.ReviewID, arg.UserID})
	return nil
}

func (f *fakeSocial) GetReviewLikesCount(_ context.Context, id uuid.UUID) (int32, error) {
	if !f.reviews[id] {
		return 0, sql.ErrNoRows
	}
	var n int32
	for k := range f.likes {
		if k[0] == id {
			n++
		}
	}
	return n, nil
}

func TestFollowPorUsernameEsIdempotente(t *testing.T) {
	store := newFakeSocial()
	me, other := uuid.New(), uuid.New()
	store.users[me], store.users[other] = "yo_mismo", "cesar_beltran"
	svc := NewSocialService(store)

	for range 2 {
		profile, err := svc.Follow(context.Background(), me, "cesar_beltran")
		if err != nil {
			t.Fatal(err)
		}
		if !profile.FollowedByMe || profile.FollowersCount != 1 || profile.IsMe {
			t.Fatalf("perfil tras seguir: %+v", profile)
		}
	}
	page, err := svc.Followers(context.Background(), me, other.String(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Users) != 1 || page.Users[0].ID != me || page.NextCursor != nil {
		t.Fatalf("seguidores: %+v", page)
	}
	profile, err := svc.Unfollow(context.Background(), me, other.String())
	if err != nil {
		t.Fatal(err)
	}
	if profile.FollowedByMe || profile.FollowersCount != 0 {
		t.Fatalf("perfil tras dejar de seguir: %+v", profile)
	}
}

func TestFollowValidaciones(t *testing.T) {
	store := newFakeSocial()
	me := uuid.New()
	store.users[me] = "yo_mismo"
	svc := NewSocialService(store)

	var v *domain.ValidationError
	if _, err := svc.Follow(context.Background(), me, me.String()); !errors.As(err, &v) {
		t.Errorf("seguirse a sí mismo: esperaba ValidationError, obtuve %v", err)
	}
	if _, err := svc.Follow(context.Background(), me, "No Válido!"); !errors.As(err, &v) {
		t.Errorf("id inválido: esperaba ValidationError, obtuve %v", err)
	}
	if _, err := svc.Follow(context.Background(), me, "nadie"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("usuario inexistente: esperaba ErrNotFound, obtuve %v", err)
	}
	if p, err := svc.Profile(context.Background(), me, "yo_mismo"); err != nil || !p.IsMe || store.lastArg.Username != "yo_mismo" {
		t.Errorf("perfil propio: %+v %v", p, err)
	}
}

func TestLikeEsIdempotenteYDevuelveElConteo(t *testing.T) {
	store := newFakeSocial()
	review, me := uuid.New(), uuid.New()
	store.reviews[review] = true
	svc := NewSocialService(store)

	for range 2 {
		res, err := svc.Like(context.Background(), me, review)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Liked || res.LikesCount != 1 {
			t.Fatalf("like: %+v", res)
		}
	}
	res, err := svc.Unlike(context.Background(), me, review)
	if err != nil || res.Liked || res.LikesCount != 0 {
		t.Fatalf("unlike: %+v %v", res, err)
	}
	if _, err := svc.Like(context.Background(), me, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("reseña inexistente: esperaba ErrNotFound, obtuve %v", err)
	}
}

// --- guardados (REV-01) ---

func TestSaveEsIdempotenteYPrivado(t *testing.T) {
	store := newFakeSocial()
	review, me := uuid.New(), uuid.New()
	store.reviews[review] = true
	svc := NewSocialService(store)
	ctx := context.Background()

	for range 2 {
		res, err := svc.Save(ctx, me, review)
		if err != nil || !res.Saved || res.ReviewID != review {
			t.Fatalf("save: %+v %v", res, err)
		}
	}
	if len(store.saves) != 1 {
		t.Fatalf("guardados: %v", store.saves)
	}
	if b, _ := json.Marshal(domain.SaveResult{ReviewID: review, Saved: true}); strings.Contains(string(b), "count") {
		t.Errorf("la respuesta no lleva contador: %s", b)
	}
	for range 2 {
		res, err := svc.Unsave(ctx, me, review)
		if err != nil || res.Saved {
			t.Fatalf("unsave: %+v %v", res, err)
		}
	}
	if len(store.saves) != 0 {
		t.Fatalf("debe quitarse: %v", store.saves)
	}
	if _, err := svc.Save(ctx, me, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("reseña inexistente: %v", err)
	}
	// Borrada entre la comprobación y el INSERT (violación de FK).
	store.saveErr = fkViolation{}
	if _, err := svc.Save(ctx, me, review); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("carrera con el borrado: %v", err)
	}
}

// fkViolation imita a *pgconn.PgError con SQLSTATE 23503.
type fkViolation struct{}

func (fkViolation) Error() string    { return "foreign key violation" }
func (fkViolation) SQLState() string { return "23503" }

// --- búsqueda de usuarios (SEARCH-04) ---

func TestSearchUsersMapeaYPasaElViewer(t *testing.T) {
	store := newFakeSocial()
	me, other := uuid.New(), uuid.New()
	store.searchRows = []sqlc.SearchUsersRow{{
		ID: other, Username: "lily_g",
		DisplayName:  "Lily García",
		AvatarUrl:    "https://x.mx/l.png",
		FollowedByMe: true,
	}}

	res, err := NewSocialService(store).SearchUsers(context.Background(), me, "  garcia ", 0)
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	if len(store.searchCalls) != 1 || store.searchCalls[0] != (sqlc.SearchUsersParams{ViewerID: me, Query: "garcia", MaxResults: DefaultUserSearchLimit}) {
		t.Fatalf("consulta inesperada: %+v", store.searchCalls)
	}
	if res.Query != "garcia" || res.Count != 1 {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	u := res.Results[0]
	if u.ID != other || u.Username != "lily_g" || u.DisplayName != "Lily García" || u.AvatarURL != "https://x.mx/l.png" || !u.FollowedByMe {
		t.Fatalf("usuario mal mapeado: %+v", u)
	}
}

func TestSearchUsersSinResultadosDevuelveListaVacia(t *testing.T) {
	res, err := NewSocialService(newFakeSocial()).SearchUsers(context.Background(), uuid.New(), "nadie", 5)
	if err != nil {
		t.Fatalf("SearchUsers: %v", err)
	}
	if res.Count != 0 || res.Results == nil {
		t.Fatalf("debía ser una lista vacía (no null): %+v", res)
	}
}

func TestSearchUsersValidaciones(t *testing.T) {
	cases := []struct {
		name  string
		query string
		limit int
	}{
		{"q vacía", "   ", 0},
		{"q demasiado larga", strings.Repeat("a", maxUserQueryLen+1), 0},
		{"limit negativo", "lily", -1},
		{"limit excesivo", "lily", MaxUserSearchLimit + 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := newFakeSocial()
			_, err := NewSocialService(store).SearchUsers(context.Background(), uuid.New(), c.query, c.limit)
			var v *domain.ValidationError
			if !errors.As(err, &v) {
				t.Fatalf("err = %v, se esperaba ValidationError", err)
			}
			if len(store.searchCalls) != 0 {
				t.Fatal("no debía consultar la base")
			}
		})
	}
}

// PROF-03: totales y desglose de calificaciones en el perfil.
func TestProfileRatingStats(t *testing.T) {
	store := newFakeSocial()
	id := uuid.New()
	store.users[id] = "votante"
	// Canciones: 3 votos (5 + 4,5 + 2 = 11,5 → 23 medias), 1 de 5 estrellas.
	// Álbumes: 1 voto de 5. Artistas: ninguno.
	store.stats = sqlc.GetPublicProfileRow{
		SongRatings: 3, SongHalves: 23, SongFiveStar: 1,
		AlbumRatings: 1, AlbumHalves: 10, AlbumFiveStar: 1,
	}
	p, err := NewSocialService(store).Profile(context.Background(), uuid.New(), "votante")
	if err != nil {
		t.Fatal(err)
	}
	if p.RatingsCount != 4 || p.FiveStarCount != 2 || p.AverageScore == nil || *p.AverageScore != 4.13 {
		t.Errorf("totales: %+v (promedio %v), esperaba 4 votos, 2 de 5 y 4.13", p.RatingSummary, p.AverageScore)
	}
	if s := p.RatingsByType.Song; s.RatingsCount != 3 || *s.AverageScore != 3.83 || s.FiveStarCount != 1 {
		t.Errorf("canciones: %+v", s)
	}
	if a := p.RatingsByType.Artist; a.RatingsCount != 0 || a.AverageScore != nil || a.FiveStarCount != 0 {
		t.Errorf("artistas sin votos: %+v", a)
	}

	raw, _ := json.Marshal(p)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	byType, _ := body["ratings_by_type"].(map[string]any)
	artist, _ := byType["artist"].(map[string]any)
	if body["ratings_count"] != 4.0 || body["average_score"] != 4.13 || body["five_star_count"] != 2.0 ||
		len(byType) != 3 || artist["average_score"] != nil || artist["ratings_count"] != 0.0 {
		t.Errorf("JSON inesperado: %s", raw)
	}
	if _, ok := artist["average_score"]; !ok {
		t.Errorf("average_score debe ir como null, no omitirse: %s", raw)
	}
}

// Sin votos, average_score es null y los contadores son 0.
func TestProfileSinCalificaciones(t *testing.T) {
	store := newFakeSocial()
	id := uuid.New()
	store.users[id] = "nuevo"
	p, err := NewSocialService(store).Profile(context.Background(), uuid.New(), id.String())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	if !strings.Contains(string(raw), `"ratings_count":0,"average_score":null,"five_star_count":0`) {
		t.Errorf("JSON sin votos: %s", raw)
	}
}
