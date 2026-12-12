package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// profileStore es un ProfileStore mínimo: guarda el último UpdateUserProfile
// recibido y responde con el usuario o con el error forzado.
type profileStore struct {
	user sqlc.User
	err  error // error forzado en UpdateUserProfile
	last *sqlc.UpdateUserProfileParams
}

func (s *profileStore) GetUserByID(context.Context, uuid.UUID) (sqlc.User, error) {
	return s.user, nil
}

func (s *profileStore) UpdateUserProfile(ctx context.Context, arg sqlc.UpdateUserProfileParams) (sqlc.UpdateUserProfileRow, error) {
	u, err := s.updateUserProfile(ctx, arg)
	return sqlc.UpdateUserProfileRow(u), err
}

func (s *profileStore) updateUserProfile(_ context.Context, arg sqlc.UpdateUserProfileParams) (sqlc.User, error) {
	s.last = &arg
	if s.err != nil {
		return sqlc.User{}, s.err
	}
	if arg.DisplayName.Valid {
		s.user.DisplayName = arg.DisplayName.String
	}
	if arg.Username.Valid {
		s.user.Username = arg.Username.String
	}
	if arg.SetAvatarUrl {
		s.user.AvatarUrl = arg.DefaultAvatarBase + s.user.Username
		if arg.AvatarUrl.Valid {
			s.user.AvatarUrl = arg.AvatarUrl.String
		}
	}
	return s.user, nil
}

type uniqueErr struct{}

func (uniqueErr) Error() string    { return "duplicate key" }
func (uniqueErr) SQLState() string { return "23505" }

var profileUser = sqlc.User{
	ID: uuid.New(), Username: "cesar", Email: "cesar@junkbox.local", DisplayName: "César",
	AvatarUrl: "https://x.mx/a.png",
}

func newProfileRouter(store *profileStore, cooldown time.Duration) http.Handler {
	account := &accountFakes{user: store.user}
	accountSvc := services.NewAccountEmailService(account, account, account, plainHasher{}, services.AccountEmailConfig{FrontendURL: frontendOrigin})
	return NewRouter(RouterOptions{
		Auth:    &AuthHandler{},
		Profile: NewProfileHandler(services.NewProfileService(store, cooldown), accountSvc),
		JWT:     staticJWT{userID: store.user.ID},
	})
}

func patch(h http.Handler, path, body, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPatchUsersMeDistingueAusenteYNull(t *testing.T) {
	store := &profileStore{user: profileUser}
	rec := patch(newProfileRouter(store, 0), "/api/v1/users/me", `{"username":"Cesar_B","avatar_url":null}`, "valid")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if store.last.DisplayName.Valid {
		t.Error("display_name ausente no debe cambiar")
	}
	if !store.last.SetAvatarUrl || store.last.AvatarUrl.Valid {
		t.Errorf("avatar_url null debe pedir el robot por defecto: %+v", store.last)
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["username"] != "cesar_b" || body["display_name"] != "César" || body["avatar_url"] != "https://api.dicebear.com/7.x/bottts/svg?seed=cesar_b" || body["email"] != profileUser.Email {
		t.Errorf("respuesta inesperada: %v", body)
	}
}

func TestPatchUsersMeRechazos(t *testing.T) {
	for name, body := range map[string]string{
		"display_name null":  `{"display_name":null}`,
		"display_name vacío": `{"display_name":"  "}`,
		"username null":      `{"username":null}`,
		"username no texto":  `{"username":5}`,
		"avatar no texto":    `{"avatar_url":true}`,
		"email no se edita":  `{"email":"x@y.mx"}`,
		"username reservado": `{"username":"suggestions"}`,
	} {
		store := &profileStore{user: profileUser}
		rec := patch(newProfileRouter(store, 0), "/api/v1/users/me", body, "valid")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, esperaba 400", name, rec.Code)
		}
		if store.last != nil {
			t.Errorf("%s: no debe tocar la BD", name)
		}
	}
}

func TestPatchUsersMeUsernameOcupado(t *testing.T) {
	rec := patch(newProfileRouter(&profileStore{user: profileUser, err: uniqueErr{}}, 0), "/api/v1/users/me", `{"username":"carlos"}`, "valid")
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusConflict || body["error"] != "el username ya está registrado" {
		t.Fatalf("status %d, body %v", rec.Code, body)
	}
}

func TestPatchUsersMeCooldown429(t *testing.T) {
	user := profileUser
	user.UsernameChangedAt = sql.NullTime{Time: time.Now().Add(-time.Hour), Valid: true}
	rec := patch(newProfileRouter(&profileStore{user: user, err: sql.ErrNoRows}, 2*time.Hour), "/api/v1/users/me", `{"username":"otro"}`, "valid")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d, esperaba 429: %s", rec.Code, rec.Body)
	}
	secs, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil || secs < 3500 || secs > 3601 {
		t.Errorf("Retry-After = %q, esperaba ~3600", rec.Header().Get("Retry-After"))
	}
}

func TestUsersMeRequiereBearer(t *testing.T) {
	h := newProfileRouter(&profileStore{user: profileUser}, 0)
	if rec := patch(h, "/api/v1/users/me", `{}`, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("PATCH sin Bearer: status %d", rec.Code)
	}
	if rec := post(h, "/api/v1/users/me/email", `{"email":"n@x.mx","password":"p"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("POST email sin Bearer: status %d", rec.Code)
	}
}

func TestChangeEmailEndpoints(t *testing.T) {
	h := newProfileRouter(&profileStore{user: profileUser}, 0)
	rec := post(h, "/api/v1/users/me/email", `{"email":" Nuevo@X.mx ","password":"Password123!"}`, "valid")
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusOK || !strings.Contains(body["message"], "nuevo@x.mx") {
		t.Fatalf("pedir cambio: status %d, body %v", rec.Code, body)
	}
	if rec := post(h, "/api/v1/users/me/email", `{"email":"n@x.mx"}`, "valid"); rec.Code != http.StatusBadRequest {
		t.Errorf("sin password: status %d, esperaba 400", rec.Code)
	}
	// La confirmación no exige Bearer: un token inválido responde 401 del
	// token, no del middleware.
	rec = post(h, "/api/v1/users/me/email/confirm", `{"token":"t"}`, "")
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusUnauthorized || body["error"] != "token inválido o expirado" {
		t.Errorf("confirmar: status %d, body %v", rec.Code, body)
	}
	if rec := post(h, "/api/v1/users/me/email/confirm", `{}`, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("confirmar sin token: status %d, esperaba 400", rec.Code)
	}
}
