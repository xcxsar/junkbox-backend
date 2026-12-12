package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// fakeProfileStore imita UpdateUserProfile: aplica solo los campos
// enviados, respeta el cooldown del username y simula el UNIQUE.
type fakeProfileStore struct {
	users map[uuid.UUID]sqlc.User
	calls int
}

func newFakeProfileStore(seed ...sqlc.User) *fakeProfileStore {
	f := &fakeProfileStore{users: map[uuid.UUID]sqlc.User{}}
	for _, u := range seed {
		f.users[u.ID] = u
	}
	return f
}

func (f *fakeProfileStore) GetUserByID(_ context.Context, id uuid.UUID) (sqlc.User, error) {
	u, ok := f.users[id]
	if !ok {
		return sqlc.User{}, sql.ErrNoRows
	}
	return u, nil
}

func (f *fakeProfileStore) UpdateUserProfile(ctx context.Context, arg sqlc.UpdateUserProfileParams) (sqlc.UpdateUserProfileRow, error) {
	u, err := f.updateUserProfile(ctx, arg)
	return sqlc.UpdateUserProfileRow(u), err
}

func (f *fakeProfileStore) updateUserProfile(_ context.Context, arg sqlc.UpdateUserProfileParams) (sqlc.User, error) {
	f.calls++
	u, ok := f.users[arg.ID]
	if !ok {
		return sqlc.User{}, sql.ErrNoRows
	}
	changesUsername := arg.Username.Valid && arg.Username.String != u.Username
	if changesUsername {
		cooldown := time.Duration(arg.CooldownSeconds * float64(time.Second))
		if u.UsernameChangedAt.Valid && u.UsernameChangedAt.Time.After(time.Now().Add(-cooldown)) {
			return sqlc.User{}, sql.ErrNoRows
		}
		for _, other := range f.users {
			if other.ID != u.ID && other.Username == arg.Username.String {
				return sqlc.User{}, uniqueViolation{}
			}
		}
		u.Username = arg.Username.String
		u.UsernameChangedAt = sql.NullTime{Time: time.Now(), Valid: true}
	}
	if arg.DisplayName.Valid {
		u.DisplayName = arg.DisplayName.String
	}
	if arg.SetAvatarUrl {
		// Como el COALESCE de la consulta: NULL vuelve al robot del
		// username resultante.
		u.AvatarUrl = arg.DefaultAvatarBase + u.Username
		if arg.AvatarUrl.Valid {
			u.AvatarUrl = arg.AvatarUrl.String
		}
	}
	f.users[u.ID] = u
	return u, nil
}

var otherUser = sqlc.User{ID: uuid.New(), Username: "carlos_andrade", Email: "carlos@junkbox.local", DisplayName: "Carlos"}

func newProfileEnv(cooldown time.Duration) (*ProfileService, *fakeProfileStore) {
	store := newFakeProfileStore(seedUser, otherUser)
	return NewProfileService(store, cooldown), store
}

func TestProfileUpdateCambiaSoloLoEnviado(t *testing.T) {
	svc, store := newProfileEnv(DefaultUsernameChangeCooldown)
	profile, err := svc.Update(context.Background(), seedUser.ID, ProfileUpdate{DisplayName: ptr("  César B.  ")})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if profile.DisplayName != "César B." || profile.Username != seedUser.Username || profile.Email != seedUser.Email {
		t.Errorf("perfil inesperado: %+v", profile)
	}
	if store.users[seedUser.ID].UsernameChangedAt.Valid {
		t.Error("sin username no debe marcarse username_changed_at")
	}
}

func TestProfileUpdateAvatar(t *testing.T) {
	svc, store := newProfileEnv(0)
	const url = "https://api.dicebear.com/7.x/bottts/svg?seed=nuevo"
	profile, err := svc.Update(context.Background(), seedUser.ID, ProfileUpdate{SetAvatarURL: true, AvatarURL: ptr(url)})
	if err != nil || profile.AvatarURL != url {
		t.Fatalf("avatar no aplicado: %+v, %v", profile, err)
	}
	// USER-03: quitar la foto vuelve al robot por defecto.
	const robot = "https://api.dicebear.com/7.x/bottts/svg?seed=cesar_beltran"
	for name, avatar := range map[string]*string{"null": nil, "vacío": ptr("  ")} {
		profile, err = svc.Update(context.Background(), seedUser.ID, ProfileUpdate{SetAvatarURL: true, AvatarURL: avatar})
		if err != nil || profile.AvatarURL != robot || store.users[seedUser.ID].AvatarUrl != robot {
			t.Fatalf("%s debe volver al robot: %+v, %v", name, profile, err)
		}
	}
}

// TestProfileUpdateAvatarPorDefectoConUsernameNuevo: si en el mismo cambio
// se pide otro username, el robot usa el nuevo.
func TestProfileUpdateAvatarPorDefectoConUsernameNuevo(t *testing.T) {
	svc, _ := newProfileEnv(0)
	profile, err := svc.Update(context.Background(), seedUser.ID, ProfileUpdate{Username: ptr("cesar_nuevo"), SetAvatarURL: true})
	if err != nil || profile.AvatarURL != "https://api.dicebear.com/7.x/bottts/svg?seed=cesar_nuevo" {
		t.Fatalf("avatar_url = %q, %v", profile.AvatarURL, err)
	}
}

// TestProfileUpdateUsernameConservaElRobot: cambiar el username no toca el
// avatar guardado.
func TestProfileUpdateUsernameConservaElRobot(t *testing.T) {
	svc, _ := newProfileEnv(0)
	profile, err := svc.Update(context.Background(), seedUser.ID, ProfileUpdate{Username: ptr("cesar_nuevo")})
	if err != nil || profile.AvatarURL != seedUser.AvatarUrl {
		t.Fatalf("el avatar debe conservarse: %q, %v", profile.AvatarURL, err)
	}
}

func TestProfileUpdateSinCamposDevuelveElPerfil(t *testing.T) {
	svc, _ := newProfileEnv(0)
	profile, err := svc.Update(context.Background(), seedUser.ID, ProfileUpdate{})
	if err != nil || profile.Username != seedUser.Username {
		t.Fatalf("Update vacío: %+v, %v", profile, err)
	}
}

func TestProfileUpdateValidaciones(t *testing.T) {
	cases := map[string]ProfileUpdate{
		"display_name vacío":         {DisplayName: ptr("")},
		"display_name solo espacios": {DisplayName: ptr("   ")},
		"display_name largo":         {DisplayName: ptr(strings.Repeat("a", 101))},
		"username corto":             {Username: ptr("ab")},
		"username con espacio":       {Username: ptr("mel omano")},
		"username reservado":         {Username: ptr("Search")},
		"avatar no http":             {SetAvatarURL: true, AvatarURL: ptr("javascript:alert(1)")},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			svc, store := newProfileEnv(0)
			_, err := svc.Update(context.Background(), seedUser.ID, in)
			var verr *domain.ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("esperaba ValidationError, obtuve %v", err)
			}
			if store.calls != 0 {
				t.Error("no debe consultarse la BD si la validación falla")
			}
		})
	}
}

func TestProfileUpdateUsername(t *testing.T) {
	svc, store := newProfileEnv(DefaultUsernameChangeCooldown)
	profile, err := svc.Update(context.Background(), seedUser.ID, ProfileUpdate{Username: ptr(" Cesar_Nuevo ")})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if profile.Username != "cesar_nuevo" {
		t.Errorf("username debe normalizarse a minúsculas: %q", profile.Username)
	}
	if !store.users[seedUser.ID].UsernameChangedAt.Valid {
		t.Error("debe marcarse username_changed_at")
	}
}

func TestProfileUpdateUsernameOcupado(t *testing.T) {
	svc, _ := newProfileEnv(0)
	_, err := svc.Update(context.Background(), seedUser.ID, ProfileUpdate{Username: ptr(otherUser.Username)})
	if !errors.Is(err, domain.ErrUsernameTaken) {
		t.Fatalf("esperaba ErrUsernameTaken, obtuve %v", err)
	}
}

func TestProfileUpdateUsernameCooldown(t *testing.T) {
	svc, store := newProfileEnv(DefaultUsernameChangeCooldown)
	ctx := context.Background()
	if _, err := svc.Update(ctx, seedUser.ID, ProfileUpdate{Username: ptr("cesar_uno")}); err != nil {
		t.Fatalf("primer cambio: %v", err)
	}
	_, err := svc.Update(ctx, seedUser.ID, ProfileUpdate{Username: ptr("cesar_dos"), DisplayName: ptr("Otro")})
	var rl *domain.RateLimitError
	if !errors.As(err, &rl) {
		t.Fatalf("esperaba RateLimitError, obtuve %v", err)
	}
	want := store.users[seedUser.ID].UsernameChangedAt.Time.Add(DefaultUsernameChangeCooldown)
	if !rl.RetryAt.Equal(want) || !strings.Contains(rl.Msg, "30 días") {
		t.Errorf("RetryAt = %v (esperaba %v), Msg = %q", rl.RetryAt, want, rl.Msg)
	}
	if u := store.users[seedUser.ID]; u.Username != "cesar_uno" || u.DisplayName != "César" {
		t.Errorf("un cambio rechazado no debe aplicar nada: %+v", u)
	}

	// Repetir el username actual no es un cambio: no cuenta para el límite.
	if _, err := svc.Update(ctx, seedUser.ID, ProfileUpdate{Username: ptr("cesar_uno"), DisplayName: ptr("Otro")}); err != nil {
		t.Fatalf("mismo username dentro del cooldown: %v", err)
	}
}

func TestProfileUpdateCooldownCeroNoLimita(t *testing.T) {
	svc, _ := newProfileEnv(0)
	for _, u := range []string{"cesar_uno", "cesar_dos", "cesar_tres"} {
		if _, err := svc.Update(context.Background(), seedUser.ID, ProfileUpdate{Username: ptr(u)}); err != nil {
			t.Fatalf("cambio a %s con cooldown 0: %v", u, err)
		}
	}
}

func TestProfileUpdateUsuarioBorrado(t *testing.T) {
	svc, _ := newProfileEnv(0)
	_, err := svc.Update(context.Background(), uuid.New(), ProfileUpdate{DisplayName: ptr("X")})
	if !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("esperaba ErrInvalidCredentials, obtuve %v", err)
	}
}
