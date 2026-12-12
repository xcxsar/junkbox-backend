package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// fakeAvatars guarda la última foto por usuario, como user_avatars.
type fakeAvatars struct {
	users   map[uuid.UUID]sqlc.User
	byID    map[uuid.UUID]sqlc.GetAvatarRow
	current map[uuid.UUID]uuid.UUID
}

func newFakeAvatars(u sqlc.User) *fakeAvatars {
	return &fakeAvatars{users: map[uuid.UUID]sqlc.User{u.ID: u}, byID: map[uuid.UUID]sqlc.GetAvatarRow{}, current: map[uuid.UUID]uuid.UUID{}}
}

func (f *fakeAvatars) ReplaceAvatar(_ context.Context, arg sqlc.ReplaceUserAvatarParams, url string) (sqlc.User, error) {
	u, ok := f.users[arg.UserID]
	if !ok {
		return sqlc.User{}, domain.ErrNotFound
	}
	if old, ok := f.current[arg.UserID]; ok {
		delete(f.byID, old)
	}
	f.byID[arg.ID] = sqlc.GetAvatarRow{ContentType: arg.ContentType, Data: arg.Data}
	f.current[arg.UserID] = arg.ID
	u.AvatarUrl = url
	f.users[u.ID] = u
	return u, nil
}

func (f *fakeAvatars) GetAvatar(_ context.Context, id uuid.UUID) (sqlc.GetAvatarRow, error) {
	row, ok := f.byID[id]
	if !ok {
		return sqlc.GetAvatarRow{}, sql.ErrNoRows
	}
	return row, nil
}

func TestAvatarUploadYServir(t *testing.T) {
	f := newFakeAvatars(seedUser)
	svc := NewAvatarService(f, f, "https://api.junkbox.mx", nil)
	ctx := context.Background()
	jpg := encodeJPEG(t, halves(600, 600))

	first, err := svc.Upload(ctx, seedUser.ID, jpg, nil)
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	prefix := "https://api.junkbox.mx/api/v1/avatars/"
	if !strings.HasPrefix(first.AvatarURL, prefix) || !strings.HasSuffix(first.AvatarURL, ".jpg") || first.Username != seedUser.Username {
		t.Fatalf("perfil inesperado: %+v", first)
	}
	id := uuid.MustParse(strings.TrimSuffix(strings.TrimPrefix(first.AvatarURL, prefix), ".jpg"))
	got, err := svc.Get(ctx, id, "jpg")
	if err != nil || got.ContentType != contentTypeJPEG || len(got.Data) == 0 {
		t.Fatalf("Get: %+v, %v", got, err)
	}
	if _, err := svc.Get(ctx, id, "png"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("extensión equivocada: %v, esperaba ErrNotFound", err)
	}

	// Una nueva reemplaza a la anterior y cambia de URL.
	second, err := svc.Upload(ctx, seedUser.ID, jpg, nil)
	if err != nil || second.AvatarURL == first.AvatarURL {
		t.Fatalf("segunda subida: %+v, %v", second, err)
	}
	if _, err := svc.Get(ctx, id, "jpg"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("la anterior debía borrarse: %v", err)
	}
}

func TestAvatarUploadErrores(t *testing.T) {
	ctx := context.Background()
	jpg := encodeJPEG(t, halves(64, 64))

	f := newFakeAvatars(seedUser)
	if _, err := NewAvatarService(f, f, "", nil).Upload(ctx, seedUser.ID, jpg, nil); !errors.Is(err, domain.ErrAvatarUploadDisabled) {
		t.Errorf("sin PUBLIC_BASE_URL: %v", err)
	}
	svc := NewAvatarService(f, f, "http://localhost:8080", nil)
	var verr *domain.ValidationError
	if _, err := svc.Upload(ctx, seedUser.ID, []byte("hola"), nil); !errors.As(err, &verr) {
		t.Errorf("formato: %v", err)
	}
	if _, err := svc.Upload(ctx, uuid.New(), jpg, nil); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("usuario eliminado: %v", err)
	}
}

// Ráfaga de 5: la sexta subida seguida responde RateLimitError.
func TestAvatarUploadLimite(t *testing.T) {
	f := newFakeAvatars(seedUser)
	svc := NewAvatarService(f, f, "http://localhost:8080", nil)
	jpg := encodeJPEG(t, halves(16, 16))
	for i := range avatarUploadBurst {
		if _, err := svc.Upload(context.Background(), seedUser.ID, jpg, nil); err != nil {
			t.Fatalf("subida %d: %v", i+1, err)
		}
	}
	var rl *domain.RateLimitError
	if _, err := svc.Upload(context.Background(), seedUser.ID, jpg, nil); !errors.As(err, &rl) || !strings.Contains(rl.Msg, "minutos") {
		t.Fatalf("esperaba RateLimitError: %v", err)
	}
}
