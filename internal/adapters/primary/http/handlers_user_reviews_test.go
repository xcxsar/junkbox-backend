package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// userReviewsStore tiene un solo usuario, "autor", con una reseña.
type userReviewsStore struct{ author uuid.UUID }

func (userReviewsStore) ListPopularFeed(context.Context, sqlc.ListPopularFeedParams) ([]sqlc.ListPopularFeedRow, error) {
	return nil, nil
}
func (userReviewsStore) ListFollowingFeed(context.Context, sqlc.ListFollowingFeedParams) ([]sqlc.ListFollowingFeedRow, error) {
	return nil, nil
}
func (userReviewsStore) ListSavedReviews(context.Context, sqlc.ListSavedReviewsParams) ([]sqlc.ListSavedReviewsRow, error) {
	return nil, nil
}
func (s userReviewsStore) ResolveUserID(_ context.Context, arg sqlc.ResolveUserIDParams) (uuid.UUID, error) {
	if arg.Username == "autor" || arg.ID == s.author {
		return s.author, nil
	}
	return uuid.Nil, sql.ErrNoRows
}
func (s userReviewsStore) ListUserReviews(context.Context, sqlc.ListUserReviewsParams) ([]sqlc.ListUserReviewsRow, error) {
	r := sqlc.ListUserReviewsRow{ID: uuid.New(), UserID: s.author, Content: "Muy buena.", CreatedAt: time.Now(), AuthorUsername: "autor"}
	r.SongID.Int32, r.SongID.Valid = 7, true
	return []sqlc.ListUserReviewsRow{r}, nil
}
func (userReviewsStore) CountUserReviews(context.Context, sqlc.CountUserReviewsParams) (int64, error) {
	return 1, nil
}
func (userReviewsStore) ListUserRatings(context.Context, sqlc.ListUserRatingsParams) ([]sqlc.ListUserRatingsRow, error) {
	album := uuid.New()
	return []sqlc.ListUserRatingsRow{{ID: uuid.New(), Score: 4, CreatedAt: time.Now(), UpdatedAt: time.Now(), AlbumID: &album}}, nil
}
func (userReviewsStore) CountUserRatings(context.Context, sqlc.CountUserRatingsParams) (int64, error) {
	return 1, nil
}

func getUserReviews(h http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer valid")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// PROF-01: GET /users/{id}/reviews.
func TestUserReviewsHTTP(t *testing.T) {
	author := uuid.New()
	feed := services.NewFeedService(userReviewsStore{author: author}, nil, "")
	h := NewRouter(RouterOptions{Auth: &AuthHandler{}, Social: NewSocialHandler(feed, nil, nil, nil), JWT: staticJWT{userID: uuid.New()}})

	for _, path := range []string{"/api/v1/users/autor/reviews", "/api/v1/users/" + author.String() + "/reviews?target_type=song&limit=5"} {
		rec := getUserReviews(h, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		var body map[string]json.RawMessage
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		for _, k := range []string{"user_id", "target_type", "limit", "total", "next_cursor", "reviews"} {
			if _, ok := body[k]; !ok {
				t.Errorf("%s: falta %q en %s", path, k, rec.Body)
			}
		}
		var reviews []map[string]any
		_ = json.Unmarshal(body["reviews"], &reviews)
		if len(reviews) != 1 || reviews[0]["liked_by_me"] != false || reviews[0]["target"] == nil {
			t.Errorf("%s: reseñas %s", path, body["reviews"])
		}
	}

	for path, code := range map[string]int{
		"/api/v1/users/nadie/reviews":                  http.StatusNotFound,
		"/api/v1/users/autor/reviews?limit=0":          http.StatusBadRequest,
		"/api/v1/users/autor/reviews?limit=abc":        http.StatusBadRequest,
		"/api/v1/users/autor/reviews?limit=51":         http.StatusBadRequest,
		"/api/v1/users/autor/reviews?cursor=xyz":       http.StatusBadRequest,
		"/api/v1/users/autor/reviews?target_type=film": http.StatusBadRequest,
		"/api/v1/users/a%20b/reviews":                  http.StatusBadRequest,
	} {
		if rec := getUserReviews(h, path); rec.Code != code {
			t.Errorf("%s: %d, esperaba %d (%s)", path, rec.Code, code, rec.Body)
		}
	}
}

// PROF-02: GET /users/{id}/ratings.
func TestUserRatingsHTTP(t *testing.T) {
	author := uuid.New()
	feed := services.NewFeedService(userReviewsStore{author: author}, nil, "")
	h := NewRouter(RouterOptions{Auth: &AuthHandler{}, Social: NewSocialHandler(feed, nil, nil, nil), JWT: staticJWT{userID: uuid.New()}})

	rec := getUserReviews(h, "/api/v1/users/autor/ratings?target_type=album")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var body struct {
		UserID     string           `json:"user_id"`
		TargetType *string          `json:"target_type"`
		Total      int              `json:"total"`
		NextCursor *string          `json:"next_cursor"`
		Ratings    []map[string]any `json:"ratings"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.UserID != author.String() || body.TargetType == nil || body.Total != 1 || len(body.Ratings) != 1 {
		t.Fatalf("respuesta: %s", rec.Body)
	}
	got := body.Ratings[0]
	for _, k := range []string{"id", "score", "created_at", "updated_at", "review_id", "target"} {
		if _, ok := got[k]; !ok {
			t.Errorf("falta %q: %s", k, rec.Body)
		}
	}
	if got["score"] != float64(4) || got["review_id"] != nil || got["target"].(map[string]any)["type"] != "album" {
		t.Errorf("calificación: %v", got)
	}

	for path, code := range map[string]int{
		"/api/v1/users/nadie/ratings":               http.StatusNotFound,
		"/api/v1/users/autor/ratings?limit=0":       http.StatusBadRequest,
		"/api/v1/users/autor/ratings?cursor=xyz":    http.StatusBadRequest,
		"/api/v1/users/autor/ratings?target_type=x": http.StatusBadRequest,
	} {
		if rec := getUserReviews(h, path); rec.Code != code {
			t.Errorf("%s: %d, esperaba %d", path, rec.Code, code)
		}
	}
}
