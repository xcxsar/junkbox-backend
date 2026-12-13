package services

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// --- dobles de prueba ---

// fakeCipher "cifra" como enc(aad|texto) y exige el mismo aad al abrir.
type fakeCipher struct{}

func (fakeCipher) Seal(plain, aad string) (string, error) {
	return "enc(" + aad + "|" + plain + ")", nil
}
func (fakeCipher) Open(v, aad string) (string, error) {
	plain, ok := strings.CutPrefix(v, "enc("+aad+"|")
	if !ok {
		return "", errors.New("aad distinto")
	}
	return strings.TrimSuffix(plain, ")"), nil
}

// fakeSpotifyStore guarda states y vinculaciones en memoria. También hace
// de SpotifyLinkTx (con un mutex en lugar del FOR UPDATE).
type fakeSpotifyStore struct {
	mu        sync.Mutex
	rowLock   sync.Mutex
	states    map[string]sqlc.InsertSpotifyOAuthStateParams
	links     map[uuid.UUID]sqlc.SpotifyLink
	pruneKeep int32
	upsertErr error
	// onGet, si está, transforma la n-ésima lectura de GetSpotifyLink
	// (desde 1), para simular escrituras concurrentes.
	onGet func(n int, l sqlc.SpotifyLink) sqlc.SpotifyLink
	gets  int
}

func newFakeSpotifyStore() *fakeSpotifyStore {
	return &fakeSpotifyStore{states: map[string]sqlc.InsertSpotifyOAuthStateParams{}, links: map[uuid.UUID]sqlc.SpotifyLink{}}
}

func (f *fakeSpotifyStore) PruneSpotifyOAuthStates(_ context.Context, arg sqlc.PruneSpotifyOAuthStatesParams) error {
	f.pruneKeep = arg.Keep
	return nil
}
func (f *fakeSpotifyStore) InsertSpotifyOAuthState(_ context.Context, arg sqlc.InsertSpotifyOAuthStateParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[arg.StateHash] = arg
	return nil
}
func (f *fakeSpotifyStore) ConsumeSpotifyOAuthState(_ context.Context, hash string) (sqlc.ConsumeSpotifyOAuthStateRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.states[hash]
	if !ok {
		return sqlc.ConsumeSpotifyOAuthStateRow{}, sql.ErrNoRows
	}
	delete(f.states, hash)
	return sqlc.ConsumeSpotifyOAuthStateRow{UserID: st.UserID, CodeVerifierEnc: st.CodeVerifierEnc, ExpiresAt: st.ExpiresAt}, nil
}
func (f *fakeSpotifyStore) UpsertSpotifyLink(_ context.Context, arg sqlc.UpsertSpotifyLinkParams) error {
	if f.upsertErr != nil {
		return f.upsertErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.links[arg.UserID] = sqlc.SpotifyLink{
		UserID: arg.UserID, SpotifyUserID: arg.SpotifyUserID, DisplayName: arg.DisplayName, Product: arg.Product,
		Scopes: arg.Scopes, AccessTokenEnc: arg.AccessTokenEnc, RefreshTokenEnc: arg.RefreshTokenEnc, ExpiresAt: arg.ExpiresAt,
	}
	return nil
}
func (f *fakeSpotifyStore) GetSpotifyLink(_ context.Context, id uuid.UUID) (sqlc.SpotifyLink, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.links[id]
	if !ok {
		return sqlc.SpotifyLink{}, sql.ErrNoRows
	}
	f.gets++
	if f.onGet != nil {
		l = f.onGet(f.gets, l)
	}
	return l, nil
}
func (f *fakeSpotifyStore) DeleteSpotifyLink(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.links, id)
	return nil
}
func (f *fakeSpotifyStore) UpdateSpotifyLinkTokens(_ context.Context, arg sqlc.UpdateSpotifyLinkTokensParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	l := f.links[arg.UserID]
	l.AccessTokenEnc, l.RefreshTokenEnc, l.ExpiresAt = arg.AccessTokenEnc, arg.RefreshTokenEnc, arg.ExpiresAt
	l.DisplayName, l.Product, l.Scopes = arg.DisplayName, arg.Product, arg.Scopes
	f.links[arg.UserID] = l
	return nil
}
func (f *fakeSpotifyStore) GetSpotifyLinkSummary(ctx context.Context, id uuid.UUID) (sql.NullString, error) {
	l, err := f.GetSpotifyLink(ctx, id)
	return l.DisplayName, err
}
func (f *fakeSpotifyStore) WithLockedLink(ctx context.Context, id uuid.UUID, fn func(sqlc.SpotifyLink, ports.SpotifyLinkWriter) error) error {
	f.rowLock.Lock()
	defer f.rowLock.Unlock()
	link, err := f.GetSpotifyLink(ctx, id)
	if err != nil {
		return err
	}
	return fn(link, f)
}

// testScopes son los permisos que exige fakeUserAuth y los que concede por
// defecto en ExchangeCode.
const testScopes = "streaming user-read-email user-read-private"

// fakeUserAuth simula Spotify.
type fakeUserAuth struct {
	granted      string // permisos que concede ExchangeCode
	verifier     string // el que recibió ExchangeCode
	refreshCalls atomic.Int32
	refresh      func(refreshToken string) (domain.SpotifyTokens, error)
	account      domain.SpotifyAccount
	accountErr   error
}

func (f *fakeUserAuth) AuthorizeURL(state, challenge string) string {
	return "https://accounts.example/authorize?" + url.Values{"state": {state}, "code_challenge": {challenge}}.Encode()
}
func (f *fakeUserAuth) RequiredScopes() []string { return strings.Fields(testScopes) }
func (f *fakeUserAuth) ExchangeCode(_ context.Context, code, verifier string) (domain.SpotifyTokens, error) {
	f.verifier = verifier
	if code != "good-code" {
		return domain.SpotifyTokens{}, errors.New("invalid_grant")
	}
	return domain.SpotifyTokens{AccessToken: "acc-1", RefreshToken: "ref-1", ExpiresIn: time.Hour, Scope: f.granted}, nil
}
func (f *fakeUserAuth) RefreshToken(_ context.Context, rt string) (domain.SpotifyTokens, error) {
	f.refreshCalls.Add(1)
	return f.refresh(rt)
}
func (f *fakeUserAuth) CurrentUser(context.Context, string) (domain.SpotifyAccount, error) {
	return f.account, f.accountErr
}

var spotifyTestUser = uuid.MustParse("c1000000-0000-0000-0000-000000000001")

func newTestSpotifyService(t *testing.T) (*SpotifyLinkService, *fakeSpotifyStore, *fakeUserAuth, *time.Time) {
	t.Helper()
	store := newFakeSpotifyStore()
	oauth := &fakeUserAuth{granted: testScopes, account: domain.SpotifyAccount{ID: "spoti", DisplayName: strp("Lily"), Product: strp("premium")}}
	svc := NewSpotifyLinkService(store, store, oauth, fakeCipher{})
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	return svc, store, oauth, &now
}

// startState arranca la vinculación y devuelve el state de la URL.
func startState(t *testing.T, svc *SpotifyLinkService) (state, challenge string) {
	t.Helper()
	raw, err := svc.StartLink(context.Background(), spotifyTestUser)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	return u.Query().Get("state"), u.Query().Get("code_challenge")
}

// linkWith deja al usuario vinculado con un token que vence en expiresIn.
func linkWith(store *fakeSpotifyStore, expiresAt time.Time) {
	c := fakeCipher{}
	acc, _ := c.Seal("acc-old", tokenAAD(spotifyTestUser, "access"))
	ref, _ := c.Seal("ref-old", tokenAAD(spotifyTestUser, "refresh"))
	store.links[spotifyTestUser] = sqlc.SpotifyLink{
		UserID: spotifyTestUser, SpotifyUserID: "spoti", Scopes: testScopes,
		DisplayName: sql.NullString{String: "Viejo", Valid: true}, Product: sql.NullString{String: "free", Valid: true},
		AccessTokenEnc: acc, RefreshTokenEnc: ref, ExpiresAt: expiresAt,
	}
}

// --- StartLink y CompleteLink ---

func TestSpotifyStartYCompleteLink(t *testing.T) {
	svc, store, oauth, now := newTestSpotifyService(t)
	ctx := context.Background()

	state, challenge := startState(t, svc)
	if len(state) < 40 || store.pruneKeep != maxSpotifyStates-1 {
		t.Fatalf("state %q, keep %d", state, store.pruneKeep)
	}
	stored, ok := store.states[hashToken(state)]
	if !ok || stored.UserID != spotifyTestUser || !stored.ExpiresAt.Equal(now.Add(spotifyStateTTL)) {
		t.Fatalf("debe guardarse el hash del state con su vencimiento: %+v", store.states)
	}
	if strings.Contains(stored.CodeVerifierEnc, state) || !strings.HasPrefix(stored.CodeVerifierEnc, "enc("+hashToken(state)+"|") {
		t.Errorf("el verifier se cifra ligado al hash del state: %q", stored.CodeVerifierEnc)
	}

	if err := svc.CompleteLink(ctx, CallbackInput{State: state, Code: "good-code"}); err != nil {
		t.Fatalf("CompleteLink: %v", err)
	}
	sum := sha256.Sum256([]byte(oauth.verifier))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
		t.Error("el verifier canjeado no corresponde al code_challenge de la URL")
	}
	link := store.links[spotifyTestUser]
	if link.SpotifyUserID != "spoti" || link.Product.String != "premium" || link.DisplayName.String != "Lily" ||
		link.AccessTokenEnc != "enc("+tokenAAD(spotifyTestUser, "access")+"|acc-1)" ||
		link.RefreshTokenEnc != "enc("+tokenAAD(spotifyTestUser, "refresh")+"|ref-1)" ||
		!link.ExpiresAt.Equal(now.Add(time.Hour)) || link.Scopes != testScopes {
		t.Fatalf("vinculación guardada: %+v", link)
	}

	// El state es de un solo uso.
	if err := svc.CompleteLink(ctx, CallbackInput{State: state, Code: "good-code"}); !errors.Is(err, domain.ErrSpotifyStateInvalid) {
		t.Errorf("reusar el state: %v", err)
	}
}

func TestSpotifyCompleteLinkErrores(t *testing.T) {
	ctx := context.Background()

	t.Run("state desconocido o vacío", func(t *testing.T) {
		svc, _, _, _ := newTestSpotifyService(t)
		for _, st := range []string{"", "inventado"} {
			if err := svc.CompleteLink(ctx, CallbackInput{State: st, Code: "good-code"}); !errors.Is(err, domain.ErrSpotifyStateInvalid) {
				t.Errorf("%q: %v", st, err)
			}
		}
	})
	t.Run("state vencido", func(t *testing.T) {
		svc, store, _, now := newTestSpotifyService(t)
		state, _ := startState(t, svc)
		*now = now.Add(spotifyStateTTL)
		if err := svc.CompleteLink(ctx, CallbackInput{State: state, Code: "good-code"}); !errors.Is(err, domain.ErrSpotifyStateInvalid) {
			t.Errorf("vencido: %v", err)
		}
		if len(store.states) != 0 || len(store.links) != 0 {
			t.Error("un state vencido se consume y no vincula nada")
		}
	})
	t.Run("el usuario cancela", func(t *testing.T) {
		svc, store, _, _ := newTestSpotifyService(t)
		state, _ := startState(t, svc)
		if err := svc.CompleteLink(ctx, CallbackInput{State: state, Error: "access_denied"}); !errors.Is(err, domain.ErrSpotifyAuthDenied) {
			t.Errorf("access_denied: %v", err)
		}
		if len(store.states) != 0 {
			t.Error("el state se consume aunque el usuario cancele")
		}
	})
	t.Run("código inválido", func(t *testing.T) {
		svc, store, _, _ := newTestSpotifyService(t)
		state, _ := startState(t, svc)
		err := svc.CompleteLink(ctx, CallbackInput{State: state, Code: "bad"})
		if err == nil || errors.Is(err, domain.ErrSpotifyStateInvalid) || len(store.links) != 0 {
			t.Errorf("código inválido: %v", err)
		}
	})
	t.Run("cuenta de otro usuario", func(t *testing.T) {
		svc, store, _, _ := newTestSpotifyService(t)
		store.upsertErr = uniqueViolation{}
		state, _ := startState(t, svc)
		if err := svc.CompleteLink(ctx, CallbackInput{State: state, Code: "good-code"}); !errors.Is(err, domain.ErrSpotifyAccountTaken) {
			t.Errorf("unique_violation: %v", err)
		}
	})
	t.Run("cuenta no autorizada en la app", func(t *testing.T) {
		svc, store, oauth, _ := newTestSpotifyService(t)
		oauth.accountErr = domain.ErrSpotifyUserNotAllowed
		state, _ := startState(t, svc)
		if err := svc.CompleteLink(ctx, CallbackInput{State: state, Code: "good-code"}); !errors.Is(err, domain.ErrSpotifyUserNotAllowed) || len(store.links) != 0 {
			t.Errorf("403 en /v1/me: %v", err)
		}
	})
	t.Run("cuenta Free se guarda", func(t *testing.T) {
		svc, store, oauth, _ := newTestSpotifyService(t)
		oauth.account.Product = strp("free")
		state, _ := startState(t, svc)
		if err := svc.CompleteLink(ctx, CallbackInput{State: state, Code: "good-code"}); err != nil || store.links[spotifyTestUser].Product.String != "free" {
			t.Errorf("Free: %v %+v", err, store.links)
		}
	})
}

// SPOT-02: si Spotify no concede todos los permisos, la vinculación no se
// guarda (el handler responde reason=failed). El orden y los espacios de
// más no importan.
func TestSpotifyCompleteLinkPermisos(t *testing.T) {
	cases := []struct {
		name    string
		granted string
		ok      bool
	}{
		{"todos", testScopes, true},
		{"otro orden y espacios", "  user-read-private   streaming user-read-email ", true},
		{"permisos de más", testScopes + " user-modify-playback-state", true},
		{"falta user-read-email", "streaming user-read-private", false},
		{"sin permisos", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc, store, oauth, _ := newTestSpotifyService(t)
			oauth.granted = c.granted
			state, _ := startState(t, svc)
			err := svc.CompleteLink(context.Background(), CallbackInput{State: state, Code: "good-code"})
			_, linked := store.links[spotifyTestUser]
			if c.ok && (err != nil || !linked) {
				t.Fatalf("esperaba vincular: %v", err)
			}
			if !c.ok {
				if err == nil || linked {
					t.Fatalf("esperaba rechazo sin guardar: err=%v, guardada=%v", err, linked)
				}
				for _, sentinel := range []error{domain.ErrSpotifyStateInvalid, domain.ErrSpotifyAuthDenied, domain.ErrSpotifyAccountTaken, domain.ErrSpotifyUserNotAllowed} {
					if errors.Is(err, sentinel) {
						t.Errorf("debe ser un fallo genérico (reason=failed), no %v", sentinel)
					}
				}
			}
		})
	}
}

// --- Token ---

func TestSpotifyTokenVigenteNoRenueva(t *testing.T) {
	svc, store, oauth, now := newTestSpotifyService(t)
	linkWith(store, now.Add(30*time.Minute))

	tok, err := svc.Token(context.Background(), spotifyTestUser)
	if err != nil || tok.AccessToken != "acc-old" || tok.ExpiresIn != 1800 || oauth.refreshCalls.Load() != 0 {
		t.Fatalf("Token = %+v, %v (renovaciones: %d)", tok, err, oauth.refreshCalls.Load())
	}
}

func TestSpotifyTokenRenuevaCercaDelVencimiento(t *testing.T) {
	svc, store, oauth, now := newTestSpotifyService(t)
	linkWith(store, now.Add(4*time.Minute))
	oauth.refresh = func(rt string) (domain.SpotifyTokens, error) {
		if rt != "ref-old" {
			t.Errorf("refresh token enviado: %q", rt)
		}
		// Sin refresh_token ni scope: se conservan los anteriores.
		return domain.SpotifyTokens{AccessToken: "acc-new", ExpiresIn: time.Hour}, nil
	}

	tok, err := svc.Token(context.Background(), spotifyTestUser)
	if err != nil || tok.AccessToken != "acc-new" || tok.ExpiresIn != 3600 {
		t.Fatalf("Token = %+v, %v", tok, err)
	}
	link := store.links[spotifyTestUser]
	if link.RefreshTokenEnc != "enc("+tokenAAD(spotifyTestUser, "refresh")+"|ref-old)" || link.Scopes != testScopes || !link.ExpiresAt.Equal(now.Add(time.Hour)) {
		t.Errorf("debe conservar refresh y scopes y guardar el vencimiento: %+v", link)
	}
	if link.Product.String != "premium" || link.DisplayName.String != "Lily" {
		t.Errorf("la renovación actualiza producto y nombre: %+v", link)
	}
}

func TestSpotifyTokenRotacionYFalloDeMe(t *testing.T) {
	svc, store, oauth, now := newTestSpotifyService(t)
	linkWith(store, now.Add(-time.Minute))
	oauth.accountErr = errors.New("caído")
	oauth.refresh = func(string) (domain.SpotifyTokens, error) {
		return domain.SpotifyTokens{AccessToken: "acc-new", RefreshToken: "ref-new", ExpiresIn: time.Hour, Scope: "streaming x"}, nil
	}
	if _, err := svc.Token(context.Background(), spotifyTestUser); err != nil {
		t.Fatalf("un fallo de /v1/me no debe impedir el token: %v", err)
	}
	link := store.links[spotifyTestUser]
	if !strings.HasSuffix(link.RefreshTokenEnc, "|ref-new)") || link.Scopes != "streaming x" || link.Product.String != "free" {
		t.Errorf("rotación sin /v1/me: %+v", link)
	}
}

func TestSpotifyTokenRevocadoBorraLaVinculacion(t *testing.T) {
	svc, store, oauth, now := newTestSpotifyService(t)
	linkWith(store, now.Add(time.Minute))
	oauth.refresh = func(string) (domain.SpotifyTokens, error) {
		return domain.SpotifyTokens{}, domain.ErrSpotifyGrantRevoked
	}

	if _, err := svc.Token(context.Background(), spotifyTestUser); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("revocado: %v", err)
	}
	if _, ok := store.links[spotifyTestUser]; ok {
		t.Error("la vinculación revocada debe borrarse")
	}
}

// SPOT-02: a una vinculación hecha antes de añadir un permiso se la borra
// y Token responde ErrNotFound, sin llamar a Spotify, vigente o no.
func TestSpotifyTokenSinPermisosBorraLaVinculacion(t *testing.T) {
	for _, expiresIn := range []time.Duration{30 * time.Minute, time.Minute} {
		svc, store, oauth, now := newTestSpotifyService(t)
		linkWith(store, now.Add(expiresIn))
		l := store.links[spotifyTestUser]
		l.Scopes = "streaming user-read-private user-modify-playback-state user-read-playback-state"
		store.links[spotifyTestUser] = l

		if _, err := svc.Token(context.Background(), spotifyTestUser); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("vence en %s: err = %v, esperaba ErrNotFound", expiresIn, err)
		}
		if _, ok := store.links[spotifyTestUser]; ok {
			t.Errorf("vence en %s: la vinculación sin permisos debe borrarse", expiresIn)
		}
		if oauth.refreshCalls.Load() != 0 {
			t.Errorf("vence en %s: no debe renovar una vinculación que se va a borrar", expiresIn)
		}
	}
}

// Si al bloquear la fila un callback ya la reemplazó por una vinculación
// con todos los permisos, no se borra y se entrega su token.
func TestSpotifyTokenSinPermisosReemplazadaEntretanto(t *testing.T) {
	svc, store, _, now := newTestSpotifyService(t)
	linkWith(store, now.Add(30*time.Minute))
	old := store.links[spotifyTestUser]
	old.Scopes = "streaming"
	store.links[spotifyTestUser] = old
	// El store devuelve la vieja en la primera lectura y la nueva en las
	// siguientes, como si el callback hubiera escrito entre medias.
	store.onGet = func(n int, l sqlc.SpotifyLink) sqlc.SpotifyLink {
		if n == 1 {
			return l
		}
		l.Scopes = testScopes
		return l
	}

	tok, err := svc.Token(context.Background(), spotifyTestUser)
	if err != nil || tok.AccessToken != "acc-old" {
		t.Fatalf("Token = %+v, %v; esperaba el token de la vinculación nueva", tok, err)
	}
	if _, ok := store.links[spotifyTestUser]; !ok {
		t.Error("no debe borrarse la vinculación que el callback acaba de guardar")
	}
}

func TestSpotifyTokenSpotifyCaido(t *testing.T) {
	down := &domain.SpotifyUnavailableError{RetryAfter: 3 * time.Second, Err: errors.New("503")}

	svc, store, oauth, now := newTestSpotifyService(t)
	oauth.refresh = func(string) (domain.SpotifyTokens, error) { return domain.SpotifyTokens{}, down }

	// Al token aún le quedan 2 minutos: se entrega el actual.
	linkWith(store, now.Add(2*time.Minute))
	tok, err := svc.Token(context.Background(), spotifyTestUser)
	if err != nil || tok.AccessToken != "acc-old" || tok.ExpiresIn != 120 {
		t.Fatalf("con token vigente: %+v, %v", tok, err)
	}

	// Ya vencido: 503.
	linkWith(store, now.Add(10*time.Second))
	var unavail *domain.SpotifyUnavailableError
	if _, err := svc.Token(context.Background(), spotifyTestUser); !errors.As(err, &unavail) || unavail.RetryAfter != 3*time.Second {
		t.Fatalf("con token vencido: %v", err)
	}
	if _, ok := store.links[spotifyTestUser]; !ok {
		t.Error("un fallo temporal no debe borrar la vinculación")
	}
}

func TestSpotifyTokenSinVinculacion(t *testing.T) {
	svc, _, _, _ := newTestSpotifyService(t)
	if _, err := svc.Token(context.Background(), spotifyTestUser); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("sin vincular: %v", err)
	}
}

func TestSpotifyTokenRenovacionesSimultaneas(t *testing.T) {
	svc, store, oauth, now := newTestSpotifyService(t)
	linkWith(store, now.Add(time.Minute))
	release := make(chan struct{})
	oauth.refresh = func(string) (domain.SpotifyTokens, error) {
		<-release
		return domain.SpotifyTokens{AccessToken: "acc-new", RefreshToken: "ref-new", ExpiresIn: time.Hour}, nil
	}

	const n = 10
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tok, err := svc.Token(context.Background(), spotifyTestUser)
			if err == nil && tok.AccessToken != "acc-new" {
				err = errors.New("token " + tok.AccessToken)
			}
			errs <- err
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if got := oauth.refreshCalls.Load(); got != 1 {
		t.Errorf("renovaciones a Spotify: %d, esperaba 1", got)
	}
}

func TestSpotifyTokenLimiteDePeticiones(t *testing.T) {
	svc, store, _, now := newTestSpotifyService(t)
	linkWith(store, now.Add(time.Hour))
	ctx := context.Background()
	for i := range spotifyTokenBurst {
		if _, err := svc.Token(ctx, spotifyTestUser); err != nil {
			t.Fatalf("petición %d: %v", i+1, err)
		}
	}
	_, err := svc.Token(ctx, spotifyTestUser)
	var rl *domain.RateLimitError
	if !errors.As(err, &rl) || !rl.RetryAt.Equal(now.Add(2*time.Second)) {
		t.Fatalf("la petición 31 debe limitarse 2 s: %v", err)
	}
	// Otro usuario tiene su propio cupo.
	if _, err := svc.Token(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("otro usuario: %v", err)
	}
	*now = now.Add(2 * time.Second)
	if _, err := svc.Token(ctx, spotifyTestUser); err != nil {
		t.Errorf("tras esperar debe haber cupo: %v", err)
	}
}

func TestSpotifyUnlinkYPerfil(t *testing.T) {
	svc, store, _, now := newTestSpotifyService(t)
	ctx := context.Background()

	if p, err := SpotifyProfileFor(ctx, store, spotifyTestUser); err != nil || p != nil {
		t.Fatalf("sin vincular: %+v, %v", p, err)
	}
	if p, err := SpotifyProfileFor(ctx, nil, spotifyTestUser); err != nil || p != nil {
		t.Fatalf("sin store: %+v, %v", p, err)
	}
	linkWith(store, now.Add(time.Hour))
	p, err := SpotifyProfileFor(ctx, store, spotifyTestUser)
	if err != nil || *p.DisplayName != "Viejo" {
		t.Fatalf("vinculado: %+v, %v", p, err)
	}
	// product se guarda pero no se expone (Development Mode no lo da).
	if b, _ := json.Marshal(p); string(b) != `{"display_name":"Viejo"}` {
		t.Errorf("forma de UserProfile.spotify: %s", b)
	}

	for range 2 { // idempotente
		if err := svc.Unlink(ctx, spotifyTestUser); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := store.links[spotifyTestUser]; ok {
		t.Error("Unlink debe borrar la vinculación")
	}
}
