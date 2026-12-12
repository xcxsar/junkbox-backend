package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// deletionFakes cubre lo que usa AuthService.DeleteAccount: el usuario, los
// intentos fallidos y la transacción de borrado.
type deletionFakes struct {
	user     *sqlc.User
	attempts int32
	deleted  bool
}

func (f *deletionFakes) GetUserByID(context.Context, uuid.UUID) (sqlc.User, error) {
	if f.user == nil {
		return sqlc.User{}, sql.ErrNoRows
	}
	return *f.user, nil
}
func (f *deletionFakes) GetUserByEmail(context.Context, string) (sqlc.User, error) {
	return sqlc.User{}, sql.ErrNoRows
}
func (f *deletionFakes) GetUserByUsername(context.Context, string) (sqlc.User, error) {
	return sqlc.User{}, sql.ErrNoRows
}
func (f *deletionFakes) ExistsUserByEmailOrUsername(context.Context, sqlc.ExistsUserByEmailOrUsernameParams) (bool, error) {
	return false, nil
}
func (f *deletionFakes) ChangePassword(context.Context, uuid.UUID, string, func(sqlc.User) (domain.Email, error)) (time.Time, error) {
	return time.Time{}, errors.New("no se usa")
}
func (f *deletionFakes) CountRecentPasswordAttempts(context.Context, uuid.UUID) (sqlc.CountRecentPasswordAttemptsRow, error) {
	return sqlc.CountRecentPasswordAttemptsRow{Attempts: f.attempts, Oldest: time.Now()}, nil
}
func (f *deletionFakes) InsertPasswordAttempt(context.Context, uuid.UUID) error {
	f.attempts++
	return nil
}
func (f *deletionFakes) DeleteAccount(_ context.Context, _ uuid.UUID, notify func(sqlc.User, bool) (domain.Email, error)) error {
	f.deleted = true
	_, err := notify(*f.user, false)
	return err
}

type prefixHasher struct{}

func (prefixHasher) Hash(p []byte) (string, error) { return "hash:" + string(p), nil }
func (prefixHasher) Compare(h string, p []byte) error {
	if h != "hash:"+string(p) {
		return errors.New("no coincide")
	}
	return nil
}

func newDeletionRouter(f *deletionFakes) http.Handler {
	svc := services.NewAuthService(f, nil, nil, nil, prefixHasher{}, nil, time.Hour, "")
	svc.SetPasswordChange(f, f)
	svc.SetAccountDeletion(f)
	return NewRouter(RouterOptions{Auth: NewAuthHandler(svc, nil), JWT: staticJWT{userID: uuid.New()}})
}

func deleteMe(h http.Handler, body, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/users/me", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorOf(rec *httptest.ResponseRecorder) string {
	var resp map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return resp["error"]
}

// USER-05: DELETE /users/me.
func TestDeleteAccountHTTP(t *testing.T) {
	user := sqlc.User{ID: uuid.New(), Username: "cesar", DisplayName: "César", Email: "cesar@junkbox.local", HashedPassword: "hash:Password123!"}

	f := &deletionFakes{user: &user}
	h := newDeletionRouter(f)
	if rec := deleteMe(h, `{"password":"Password123!"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin Bearer: status %d, esperaba 401", rec.Code)
	}
	for name, body := range map[string]string{
		"sin password":      `{}`,
		"password vacío":    `{"password":""}`,
		"sin cuerpo":        ``,
		"campo extra":       `{"password":"x","all":true}`,
		"cuerpo malformado": `{`,
	} {
		if rec := deleteMe(h, body, "valid"); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, esperaba 400", name, rec.Code)
		}
	}

	// Contraseña incorrecta: 403 (no 401) y no borra.
	rec := deleteMe(h, `{"password":"Otra123!"}`, "valid")
	if rec.Code != http.StatusForbidden || errorOf(rec) != "contraseña incorrecta" || f.deleted {
		t.Fatalf("contraseña incorrecta: status %d, body %s, borrado %v", rec.Code, rec.Body, f.deleted)
	}

	// Correcta: 204 sin cuerpo.
	rec = deleteMe(h, `{"password":"Password123!"}`, "valid")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 || !f.deleted {
		t.Fatalf("correcta: status %d, body %q, borrado %v", rec.Code, rec.Body, f.deleted)
	}

	// Límite de intentos: 429 con Retry-After.
	limited := &deletionFakes{user: &user, attempts: 5}
	rec = deleteMe(newDeletionRouter(limited), `{"password":"Password123!"}`, "valid")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || limited.deleted {
		t.Fatalf("límite: status %d, Retry-After %q, borrado %v", rec.Code, rec.Header().Get("Retry-After"), limited.deleted)
	}

	// Cuenta ya eliminada con un token vigente: 401.
	if rec := deleteMe(newDeletionRouter(&deletionFakes{}), `{"password":"Password123!"}`, "valid"); rec.Code != http.StatusUnauthorized {
		t.Errorf("cuenta ya eliminada: status %d, esperaba 401", rec.Code)
	}
}

// Una escritura que pasó el middleware justo antes del borrado falla por la
// FK hacia users: es una sesión que ya no existe (401), no un error interno.
func TestDeletedUserFKEs401(t *testing.T) {
	for constraint, want := range map[string]int{
		"ratings_user_id_fkey":     http.StatusUnauthorized,
		"follows_follower_id_fkey": http.StatusUnauthorized,
		"ratings_song_id_fkey":     http.StatusInternalServerError,
	} {
		rec := httptest.NewRecorder()
		writeServiceError(rec, fmt.Errorf("calificar: %w", &pq.Error{Code: "23503", Constraint: constraint}))
		if rec.Code != want {
			t.Errorf("%s: status %d, esperaba %d", constraint, rec.Code, want)
		}
	}
}
