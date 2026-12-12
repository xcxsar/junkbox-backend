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
