package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// prefsStore es un PreferencesStore en memoria para un solo usuario.
type prefsStore struct{ row *sqlc.UserPreference }

func (s *prefsStore) GetUserPreferences(context.Context, uuid.UUID) (sqlc.UserPreference, error) {
	if s.row == nil {
		return sqlc.UserPreference{}, sql.ErrNoRows
	}
	return *s.row, nil
}

func (s *prefsStore) UpsertUserPreferences(_ context.Context, arg sqlc.UpsertUserPreferencesParams) (sqlc.UserPreference, error) {
	s.row = &sqlc.UserPreference{UserID: arg.UserID, RecommendationFrequency: arg.RecommendationFrequency.String}
	return *s.row, nil
}

func newPreferencesRouter(store *prefsStore) http.Handler {
	return NewRouter(RouterOptions{
		Auth:        &AuthHandler{},
		Preferences: NewPreferencesHandler(services.NewPreferencesService(store)),
		JWT:         staticJWT{userID: uuid.New()},
	})
}

func getWithBearer(h http.Handler, path, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPreferencesHTTP(t *testing.T) {
	const path = "/api/v1/users/me/preferences"
	store := &prefsStore{}
	h := newPreferencesRouter(store)

	if rec := getWithBearer(h, path, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET sin Bearer: status %d", rec.Code)
	}
	if rec := patch(h, path, `{}`, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("PATCH sin Bearer: status %d", rec.Code)
	}

	rec := getWithBearer(h, path, "valid")
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"recommendation_frequency\":\"weekly\"}\n" {
		t.Fatalf("GET por defecto: %d %s", rec.Code, rec.Body)
	}

	rec = patch(h, path, `{"recommendation_frequency":"every_3_days"}`, "valid")
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusOK || body["recommendation_frequency"] != "every_3_days" || len(body) != 1 {
		t.Fatalf("PATCH: %d %v", rec.Code, body)
	}

	for name, b := range map[string]string{
		"null":           `{"recommendation_frequency":null}`,
		"no texto":       `{"recommendation_frequency":3}`,
		"valor inválido": `{"recommendation_frequency":"monthly"}`,
		"campo extra":    `{"theme":"dark"}`,
	} {
		if rec := patch(h, path, b, "valid"); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, esperaba 400", name, rec.Code)
		}
	}
	if store.row.RecommendationFrequency != "every_3_days" {
		t.Errorf("un PATCH rechazado no debe cambiar nada: %+v", store.row)
	}
}
