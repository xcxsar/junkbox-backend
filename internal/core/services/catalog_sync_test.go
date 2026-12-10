package services

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// --- dobles de prueba de CAT-01 ---

// fakeResolveStore guarda el spotify_id resuelto en el artista de catalog
// (para que la relectura lo vea) y registra los intentos fallidos.
type fakeResolveStore struct {
	catalog *fakeCatalog
	songs   []string
	setErr  error
	set     []string
	retries []time.Duration
}

func (f *fakeResolveStore) ListArtistSongsForResolve(_ context.Context, arg sqlc.ListArtistSongsForResolveParams) ([]sql.NullString, error) {
	out := []sql.NullString{}
	for _, s := range f.songs[:min(len(f.songs), int(arg.MaxResults))] {
		out = append(out, sql.NullString{String: s, Valid: true})
	}
	return out, nil
}

func (f *fakeResolveStore) SetArtistSpotifyID(_ context.Context, arg sqlc.SetArtistSpotifyIDParams) (int64, error) {
	if f.setErr != nil {
		return 0, f.setErr
	}
	f.set = append(f.set, arg.SpotifyID.String)
	if f.catalog != nil && f.catalog.artist != nil {
		f.catalog.artist.SpotifyID = arg.SpotifyID
	}
	return 1, nil
}

func (f *fakeResolveStore) MarkArtistResolveFailed(_ context.Context, arg sqlc.MarkArtistResolveFailedParams) error {
	f.retries = append(f.retries, time.Duration(arg.RetryInSeconds*float64(time.Second)))
	return nil
}

// fakeSyncStore es la cola catalog_sync_jobs en memoria.
type fakeSyncStore struct {
	mu        sync.Mutex
	state     sqlc.GetArtistSyncStateRow
	active    int64
	userCount sqlc.CountUserCatalogSyncJobsSinceRow
	inserted  []sqlc.InsertCatalogSyncJobParams
	claims    []sqlc.ClaimNextCatalogSyncJobRow
	finished  []sqlc.FinishCatalogSyncJobParams
	requeued  int
}

func newFakeSyncStore() *fakeSyncStore {
	epoch := time.Unix(0, 0)
	return &fakeSyncStore{
		state:     sqlc.GetArtistSyncStateRow{LastDoneAt: epoch, LastFinishedAt: epoch},
		userCount: sqlc.CountUserCatalogSyncJobsSinceRow{Oldest: epoch},
	}
}

func (f *fakeSyncStore) InsertCatalogSyncJob(_ context.Context, arg sqlc.InsertCatalogSyncJobParams) (uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inserted = append(f.inserted, arg)
	return uuid.New(), nil
}
func (f *fakeSyncStore) GetArtistSyncState(context.Context, uuid.UUID) (sqlc.GetArtistSyncStateRow, error) {
	return f.state, nil
}
func (f *fakeSyncStore) CountActiveCatalogSyncJobs(context.Context) (int64, error) {
	return f.active, nil
}
func (f *fakeSyncStore) CountUserCatalogSyncJobsSince(context.Context, sqlc.CountUserCatalogSyncJobsSinceParams) (sqlc.CountUserCatalogSyncJobsSinceRow, error) {
	return f.userCount, nil
}
func (f *fakeSyncStore) ClaimNextCatalogSyncJob(context.Context) (sqlc.ClaimNextCatalogSyncJobRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.claims) == 0 {
		return sqlc.ClaimNextCatalogSyncJobRow{}, sql.ErrNoRows
	}
	j := f.claims[0]
	f.claims = f.claims[1:]
	return j, nil
}
func (f *fakeSyncStore) FinishCatalogSyncJob(_ context.Context, arg sqlc.FinishCatalogSyncJobParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.finished = append(f.finished, arg)
	return nil
}
func (f *fakeSyncStore) RequeueRunningCatalogSyncJobs(context.Context) (int64, error) {
	f.requeued++
	return 0, nil
}

// csvMuse es un artista del CSV sin spotify_id.
func csvMuse() *sqlc.GetArtistRow {
	return &sqlc.GetArtistRow{ID: uuid.New(), Name: "Muse"}
}

const museID = "12Chz98pHFMPJEknJQMWvI"

// --- resolución del spotify_id (tarea 1) ---

func newTestResolver() (*ArtistResolver, *fakeMetadata, *fakeResolveStore, *fakeImporter) {
	meta := newFakeMetadata()
	store := &fakeResolveStore{}
	imp := &fakeImporter{}
	return NewArtistResolver(meta, store, imp), meta, store, imp
}

func TestResolveArtistPorSuCancionMasPopular(t *testing.T) {
	r, meta, store, imp := newTestResolver()
	store.songs = []string{"feat", "propia", "otra"}
	// La más popular es de otro artista (colaboración); la segunda sí es
	// suya, con otra grafía.
	meta.tracks["feat"] = domain.ImportedTrack{SpotifyID: "relinked", Artist: domain.ImportedArtist{SpotifyID: "otro", Name: "Otro Artista"}}
	meta.tracks["propia"] = domain.ImportedTrack{SpotifyID: "relinked", Name: "Uprising", Artist: domain.ImportedArtist{SpotifyID: museID, Name: "  MÚSE "}}

	id, err := r.Resolve(context.Background(), *csvMuse())
	if err != nil || id != museID {
		t.Fatalf("Resolve = %q, %v", id, err)
	}
	if len(store.set) != 1 || store.set[0] != museID || len(store.retries) != 0 {
		t.Errorf("debe guardar el spotify_id sin marcar fallos: %+v", store)
	}
	if meta.trackCalls["otra"] != 0 {
		t.Error("no debe seguir probando tras encontrarlo")
	}
	if len(imp.imported) != 1 || imp.imported[0].SpotifyID != "propia" {
		t.Errorf("la canción usada se enlaza bajo su track_id del CSV: %+v", imp.imported)
	}
}

func TestResolveArtistSinCoincidenciaEsperaSieteDias(t *testing.T) {
	r, meta, store, _ := newTestResolver()
	store.songs = []string{"a", "b", "c", "d"}
	for _, id := range store.songs {
		meta.tracks[id] = domain.ImportedTrack{Artist: domain.ImportedArtist{SpotifyID: "otro", Name: "Otro"}}
	}
	if _, err := r.Resolve(context.Background(), *csvMuse()); !errors.Is(err, domain.ErrArtistNotOnSpotify) {
		t.Fatalf("sin coincidencia: %v", err)
	}
	if meta.trackCalls["d"] != 0 {
		t.Error("solo se prueban 3 canciones")
	}
	if len(store.retries) != 1 || store.retries[0] != resolveNoMatchRetry {
		t.Errorf("debe reintentar en 7 días: %v", store.retries)
	}

	// Sin canciones con track_id, igual.
	store.songs, store.retries = nil, nil
	if _, err := r.Resolve(context.Background(), *csvMuse()); !errors.Is(err, domain.ErrArtistNotOnSpotify) || len(store.retries) != 1 {
		t.Errorf("sin canciones: %v %v", err, store.retries)
	}
}

func TestResolveArtistCancionInexistenteSigueConLaSiguiente(t *testing.T) {
	r, meta, store, _ := newTestResolver()
	store.songs = []string{"borrada", "propia"}
	meta.tracks["propia"] = domain.ImportedTrack{Artist: domain.ImportedArtist{SpotifyID: museID, Name: "Muse"}}
	if id, err := r.Resolve(context.Background(), *csvMuse()); err != nil || id != museID {
		t.Fatalf("Resolve = %q, %v", id, err)
	}
}

func TestResolveArtistErroresDeSpotify(t *testing.T) {
	r, meta, store, _ := newTestResolver()
	store.songs = []string{"a"}
	artist := *csvMuse()
	artist.SpotifyResolveAttempts = 2

	meta.err = errors.New("500")
	if _, err := r.Resolve(context.Background(), artist); err == nil || errors.Is(err, domain.ErrArtistNotOnSpotify) {
		t.Fatalf("error del proveedor: %v", err)
	}
	if len(store.retries) != 1 || store.retries[0] != 2*time.Minute {
		t.Errorf("backoff 30s·2^2: %v", store.retries)
	}

	meta.err = rateLimitErr{wait: time.Second}
	store.retries = nil
	if _, err := r.Resolve(context.Background(), artist); err == nil || len(store.retries) != 0 {
		t.Errorf("un 429 no cuenta como intento: %v %v", err, store.retries)
	}
}

func TestResolveArtistRespetaElProximoIntentoYElIDYaTomado(t *testing.T) {
	r, meta, store, _ := newTestResolver()
	store.songs = []string{"a"}
	meta.tracks["a"] = domain.ImportedTrack{Artist: domain.ImportedArtist{SpotifyID: museID, Name: "Muse"}}

	artist := *csvMuse()
	artist.SpotifyResolveNextAt = sql.NullTime{Time: time.Now().Add(time.Hour), Valid: true}
	if _, err := r.Resolve(context.Background(), artist); !errors.Is(err, domain.ErrArtistNotOnSpotify) || meta.trackCalls["a"] != 0 {
		t.Fatalf("antes del próximo intento no llama a Spotify: %v", err)
	}

	store.setErr = uniqueViolation{}
	if _, err := r.Resolve(context.Background(), *csvMuse()); !errors.Is(err, domain.ErrArtistNotOnSpotify) {
		t.Fatalf("ID de otro artista: %v", err)
	}
	if len(store.retries) != 1 || store.retries[0] != resolveNoMatchRetry {
		t.Errorf("ID ya tomado: reintenta en 7 días: %v", store.retries)
	}

	withID := *hokeArtist()
	if id, err := r.Resolve(context.Background(), withID); err != nil || id != artistA {
		t.Errorf("con spotify_id no hace nada: %q %v", id, err)
	}
}

func TestNormalizeName(t *testing.T) {
	for in, want := range map[string]string{"Beyoncé": "beyonce", "  Sigur   Rós ": "sigur ros", "ZOÉ": "zoe", "AC/DC": "ac/dc"} {
		if got := normalizeName(in); got != want {
			t.Errorf("normalizeName(%q) = %q, esperaba %q", in, got, want)
		}
	}
}

// --- MusicService: detalle, disparo automático y POST /sync ---

type syncFixture struct {
	*musicFixture
	jobs    *fakeSyncStore
	resolve *fakeResolveStore
	now     time.Time
}

func newSyncFixture(artist *sqlc.GetArtistRow) *syncFixture {
	f := &syncFixture{musicFixture: newMusicFixture(true), jobs: newFakeSyncStore(), now: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	f.catalog.artist = artist
	f.resolve = &fakeResolveStore{catalog: f.catalog}
	f.svc.SetCatalogSync(NewArtistResolver(f.metadata, f.resolve, f.importer), f.jobs)
	f.svc.now = func() time.Time { return f.now }
	return f
}

func TestGetArtistDelCSVSeResuelveYSeEncola(t *testing.T) {
	f := newSyncFixture(csvMuse())
	f.resolve.songs = []string{"uprising"}
	f.metadata.tracks["uprising"] = domain.ImportedTrack{Artist: domain.ImportedArtist{SpotifyID: museID, Name: "Muse"}}
	img := "https://i.scdn.co/muse.jpg"
	f.metadata.artists[museID] = domain.ImportedArtist{SpotifyID: museID, Name: "Muse", ImageURL: &img}

	artist, err := f.svc.GetArtist(context.Background(), f.catalog.artist.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	if artist.SpotifyID == nil || *artist.SpotifyID != museID {
		t.Fatalf("el artista debe quedar con su spotify_id: %+v", artist)
	}
	if artist.ImageURL == nil || *artist.ImageURL != img {
		t.Errorf("con el spotify_id ya resuelto, la foto se completa en la misma petición: %+v", artist.ImageURL)
	}
	if len(f.jobs.inserted) != 1 || f.jobs.inserted[0].Source != "auto" || f.jobs.inserted[0].RequestedBy != nil {
		t.Errorf("debe encolar una sincronización automática: %+v", f.jobs.inserted)
	}
	if artist.Discography == nil || artist.Discography.Status != domain.DiscographySyncing || artist.Discography.SyncedAt != nil {
		t.Errorf("discography: %+v", artist.Discography)
	}
}

func TestGetArtistDisparoAutomatico(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(f *syncFixture)
		enqueue bool
		status  string
	}{
		{"nunca sincronizado", func(*syncFixture) {}, true, domain.DiscographySyncing},
		{"fresco", func(f *syncFixture) {
			f.jobs.state.LastDoneAt, f.jobs.state.LastStatus = f.now.Add(-24*time.Hour), "done"
		}, false, domain.DiscographyDone},
		{"vencido", func(f *syncFixture) {
			f.jobs.state.LastDoneAt, f.jobs.state.LastStatus = f.now.Add(-8*24*time.Hour), "done"
		}, true, domain.DiscographySyncing},
		{"en curso", func(f *syncFixture) { f.jobs.state.ActiveStatus = "running" }, false, domain.DiscographySyncing},
		{"falló hace poco", func(f *syncFixture) {
			f.jobs.state.LastStatus, f.jobs.state.LastFinishedAt = "failed", f.now.Add(-10*time.Minute)
		}, false, domain.DiscographyFailed},
		{"falló hace más de una hora", func(f *syncFixture) {
			f.jobs.state.LastStatus, f.jobs.state.LastFinishedAt = "failed", f.now.Add(-2*time.Hour)
		}, true, domain.DiscographySyncing},
		{"cola automática llena", func(f *syncFixture) { f.jobs.active = SyncAutoQueueLimit }, false, domain.DiscographyIdle},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSyncFixture(hokeArtist())
			c.setup(f)
			artist, err := f.svc.GetArtist(context.Background(), f.catalog.artist.ID.String())
			if err != nil {
				t.Fatal(err)
			}
			if got := len(f.jobs.inserted) == 1; got != c.enqueue {
				t.Errorf("encolada = %v, esperaba %v", got, c.enqueue)
			}
			if artist.Discography.Status != c.status {
				t.Errorf("status = %q, esperaba %q", artist.Discography.Status, c.status)
			}
		})
	}
}

func TestGetArtistSinSyncConfiguradaNoTraeDiscography(t *testing.T) {
	f := newMusicFixture(true)
	f.catalog.artist = hokeArtist()
	artist, err := f.svc.GetArtist(context.Background(), f.catalog.artist.ID.String())
	if err != nil || artist.Discography != nil {
		t.Fatalf("sin cola: %+v %v", artist, err)
	}
}

func TestRequestArtistSync(t *testing.T) {
	user := uuid.New()
	ctx := context.Background()

	t.Run("encola", func(t *testing.T) {
		f := newSyncFixture(hokeArtist())
		status, err := f.svc.RequestArtistSync(ctx, f.catalog.artist.ID.String(), user)
		if err != nil || status != domain.SyncQueued {
			t.Fatalf("%q %v", status, err)
		}
		if j := f.jobs.inserted; len(j) != 1 || j[0].Source != "manual" || *j[0].RequestedBy != user {
			t.Errorf("job: %+v", j)
		}
	})
	t.Run("estados sin encolar", func(t *testing.T) {
		for active, want := range map[string]string{"running": domain.SyncRunning, "queued": domain.SyncQueued} {
			f := newSyncFixture(hokeArtist())
			f.jobs.state.ActiveStatus = active
			if status, err := f.svc.RequestArtistSync(ctx, f.catalog.artist.ID.String(), user); err != nil || status != want || len(f.jobs.inserted) != 0 {
				t.Errorf("%s: %q %v", active, status, err)
			}
		}
		f := newSyncFixture(hokeArtist())
		f.jobs.state.LastDoneAt = f.now.Add(-time.Hour)
		if status, _ := f.svc.RequestArtistSync(ctx, f.catalog.artist.ID.String(), user); status != domain.SyncFresh || len(f.jobs.inserted) != 0 {
			t.Errorf("fresco: %q", status)
		}
	})
	t.Run("un fallo reciente no impide el manual", func(t *testing.T) {
		f := newSyncFixture(hokeArtist())
		f.jobs.state.LastStatus, f.jobs.state.LastFinishedAt = "failed", f.now.Add(-time.Minute)
		if status, err := f.svc.RequestArtistSync(ctx, f.catalog.artist.ID.String(), user); err != nil || status != domain.SyncQueued {
			t.Errorf("%q %v", status, err)
		}
	})
	t.Run("límite diario del usuario", func(t *testing.T) {
		f := newSyncFixture(hokeArtist())
		f.jobs.userCount = sqlc.CountUserCatalogSyncJobsSinceRow{Total: SyncUserDailyLimit, Oldest: f.now.Add(-20 * time.Hour)}
		_, err := f.svc.RequestArtistSync(ctx, f.catalog.artist.ID.String(), user)
		var rl *domain.RateLimitError
		if !errors.As(err, &rl) || !rl.RetryAt.Equal(f.now.Add(4*time.Hour)) {
			t.Fatalf("límite: %v", err)
		}
	})
	t.Run("cola llena", func(t *testing.T) {
		f := newSyncFixture(hokeArtist())
		f.jobs.active = SyncQueueLimit
		var full *domain.SyncQueueFullError
		if _, err := f.svc.RequestArtistSync(ctx, f.catalog.artist.ID.String(), user); !errors.As(err, &full) {
			t.Fatalf("cola llena: %v", err)
		}
	})
	t.Run("artista del CSV sin identificar", func(t *testing.T) {
		f := newSyncFixture(csvMuse())
		if _, err := f.svc.RequestArtistSync(ctx, f.catalog.artist.ID.String(), user); !errors.Is(err, domain.ErrArtistNotOnSpotify) {
			t.Fatalf("409: %v", err)
		}
	})
	t.Run("inexistente y sin Spotify", func(t *testing.T) {
		f := newSyncFixture(nil)
		if _, err := f.svc.RequestArtistSync(ctx, uuid.NewString(), user); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("404: %v", err)
		}
		g := newMusicFixture(false)
		if _, err := g.svc.RequestArtistSync(ctx, uuid.NewString(), user); !errors.Is(err, domain.ErrCatalogSyncUnavailable) {
			t.Errorf("503: %v", err)
		}
	})
}

// --- embeddings diferidos ---

func TestVerOCalificarUnaCancionDiferidaLaEncola(t *testing.T) {
	f := newMusicFixture(true)
	row := sqlc.GetTrackRow{ID: 7, TrackID: sql.NullString{String: "diferida", Valid: true}, AlbumID: func() *uuid.UUID { id := uuid.New(); return &id }()}
	f.catalog.track = &row
	f.catalog.deferredSongs = map[int32]sqlc.UndeferSongEmbeddingRow{7: {TrackID: row.TrackID, EmbeddingAttempts: 0}}

	if _, err := f.svc.GetTrack(context.Background(), "7"); err != nil {
		t.Fatal(err)
	}
	if len(f.catalog.undeferred) != 1 || len(f.queue.jobs) != 1 || f.queue.jobs[0].TrackID != "diferida" {
		t.Fatalf("ver la canción: %v %+v", f.catalog.undeferred, f.queue.jobs)
	}

	// Una canción con embedding (o ya pendiente) no se toca.
	row.HasEmbedding = true
	f.catalog.deferredSongs = map[int32]sqlc.UndeferSongEmbeddingRow{7: {}}
	if _, err := f.svc.ResolveTarget(context.Background(), domain.TargetSong, "7"); err != nil || len(f.catalog.undeferred) != 1 {
		t.Fatalf("con embedding: %v %v", err, f.catalog.undeferred)
	}
	row.HasEmbedding = false
	if _, err := f.svc.ResolveTarget(context.Background(), domain.TargetSong, "7"); err != nil || len(f.catalog.undeferred) != 2 {
		t.Fatalf("calificar la canción diferida: %v %v", err, f.catalog.undeferred)
	}
}

// --- worker ---

// syncProvider simula Spotify para el worker: errores por álbum y una
// secuencia de errores para ArtistAlbums.
type syncProvider struct {
	mu          sync.Mutex
	albums      []domain.ImportedAlbum
	albumsErrs  []error // se consumen en orden; luego responde albums
	tracks      map[string][]domain.ImportedTrack
	albumErr    map[string]error
	albumsCalls int
	albumCalls  map[string]int
}

func (p *syncProvider) ArtistAlbums(context.Context, string, int) ([]domain.ImportedAlbum, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.albumsCalls++
	if len(p.albumsErrs) > 0 {
		err := p.albumsErrs[0]
		p.albumsErrs = p.albumsErrs[1:]
		return nil, err
	}
	return p.albums, nil
}
func (p *syncProvider) AlbumWithTracks(_ context.Context, id string) (domain.ImportedAlbum, []domain.ImportedTrack, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.albumCalls[id]++
	if err := p.albumErr[id]; err != nil {
		return domain.ImportedAlbum{}, nil, err
	}
	t, ok := p.tracks[id]
	if !ok {
		return domain.ImportedAlbum{}, nil, domain.ErrNotFound
	}
	return domain.ImportedAlbum{SpotifyID: id}, t, nil
}
func (p *syncProvider) SearchTracks(context.Context, string, int) ([]domain.ImportedTrack, error) {
	return nil, nil
}
func (p *syncProvider) SearchArtists(context.Context, string, int) ([]domain.ImportedArtist, error) {
	return nil, nil
}
func (p *syncProvider) SearchAlbums(context.Context, string, int) ([]domain.ImportedAlbum, error) {
	return nil, nil
}

type workerFixtureCAT struct {
	jobs     *fakeSyncStore
	catalog  *fakeCatalog
	importer *fakeImporter
	provider *syncProvider
	meta     *fakeMetadata
	enrich   *fakeEnrichStore
	worker   *DiscographySyncWorker
	slept    []time.Duration
}

func newWorkerFixtureCAT(artist *sqlc.GetArtistRow) *workerFixtureCAT {
	f := &workerFixtureCAT{
		jobs: newFakeSyncStore(), catalog: &fakeCatalog{artist: artist}, importer: &fakeImporter{},
		provider: &syncProvider{tracks: map[string][]domain.ImportedTrack{}, albumErr: map[string]error{}, albumCalls: map[string]int{}},
		meta:     newFakeMetadata(), enrich: newFakeEnrichStore(),
	}
	resolve := &fakeResolveStore{catalog: f.catalog}
	f.worker = NewDiscographySyncWorker(f.jobs, f.catalog, f.importer, f.provider,
		NewCatalogEnricher(f.meta, f.enrich, f.importer, nil), NewArtistResolver(f.meta, resolve, f.importer),
		DiscographySyncWorkerConfig{MaxPause: time.Minute})
	f.worker.sleep = func(_ context.Context, d time.Duration) error {
		f.slept = append(f.slept, d)
		return nil
	}
	f.jobs.claims = []sqlc.ClaimNextCatalogSyncJobRow{{ID: uuid.New(), ArtistID: artist.ID}}
	return f
}

func fillRow(spotifyID string) sqlc.ListAlbumsToFillByArtistRow {
	return sqlc.ListAlbumsToFillByArtistRow{ID: uuid.New(), SpotifyID: sql.NullString{String: spotifyID, Valid: true}}
}

func TestWorkerSincronizaLaDiscografiaCompleta(t *testing.T) {
	artist := hokeArtist()
	artist.Enriched = false
	f := newWorkerFixtureCAT(artist)
	img := "https://i.scdn.co/hoke.jpg"
	f.meta.artists[artistA] = domain.ImportedArtist{SpotifyID: artistA, ImageURL: &img}
	f.provider.albums = []domain.ImportedAlbum{{SpotifyID: "al1"}, {SpotifyID: "al2"}, {SpotifyID: "gone"}}
	f.provider.tracks["al1"] = []domain.ImportedTrack{albumTrack("t1", "Uno", artistA), albumTrack("t2", "Dos", artistA)}
	f.provider.tracks["al2"] = []domain.ImportedTrack{albumTrack("t3", "Tres", artistA)}
	f.catalog.albumsToFill = []sqlc.ListAlbumsToFillByArtistRow{fillRow("al1"), fillRow("al2"), fillRow("gone")}

	processed, paused := f.worker.RunOnce(context.Background())
	if !processed || !paused.IsZero() {
		t.Fatalf("RunOnce = %v %v", processed, paused)
	}
	if len(f.jobs.finished) != 1 || f.jobs.finished[0].Status != "done" {
		t.Fatalf("job: %+v", f.jobs.finished)
	}
	if f.meta.artistCalls[artistA] != 1 {
		t.Error("debe pedir la foto del artista")
	}
	if f.catalog.lastFillArg.MaxResults != maxDiscographyAlbums {
		t.Errorf("debe completar todos los álbumes, no solo %d", f.catalog.lastFillArg.MaxResults)
	}
	if f.importer.deferred != 3 {
		t.Errorf("las canciones entran con el embedding diferido: %d", f.importer.deferred)
	}
	if len(f.catalog.albumTracksSynced) != 3 || len(f.catalog.albumsSynced) != 1 || len(f.catalog.tracksSynced) != 1 {
		t.Errorf("marcas: álbumes %d, artista %d/%d", len(f.catalog.albumTracksSynced), len(f.catalog.albumsSynced), len(f.catalog.tracksSynced))
	}

	if processed, _ := f.worker.RunOnce(context.Background()); processed {
		t.Error("con la cola vacía no procesa nada")
	}
}

func TestWorkerUnAlbumQueFallaNoDetieneElResto(t *testing.T) {
	f := newWorkerFixtureCAT(hokeArtist())
	f.provider.tracks["al1"] = []domain.ImportedTrack{albumTrack("t1", "Uno", artistA)}
	f.provider.tracks["al3"] = []domain.ImportedTrack{albumTrack("t3", "Tres", artistA)}
	f.provider.albumErr["al2"] = errors.New("500")
	f.catalog.albumsToFill = []sqlc.ListAlbumsToFillByArtistRow{fillRow("al1"), fillRow("al2"), fillRow("al3")}

	f.worker.RunOnce(context.Background())
	if fin := f.jobs.finished; len(fin) != 1 || fin[0].Status != "failed" || !strings.Contains(fin[0].LastError.String, "1 de 3") {
		t.Fatalf("job: %+v", fin)
	}
	if len(f.catalog.albumTracksSynced) != 2 || len(f.catalog.tracksSynced) != 0 {
		t.Errorf("los otros álbumes se completan y el artista no se marca: %d %d", len(f.catalog.albumTracksSynced), len(f.catalog.tracksSynced))
	}
}

func TestWorkerLimiteDeSpotify(t *testing.T) {
	t.Run("espera corta y reintenta", func(t *testing.T) {
		f := newWorkerFixtureCAT(hokeArtist())
		f.provider.albumsErrs = []error{rateLimitErr{wait: 20 * time.Second}}
		f.worker.RunOnce(context.Background())
		if f.jobs.finished[0].Status != "done" || f.provider.albumsCalls != 2 || len(f.slept) != 1 || f.slept[0] != 20*time.Second {
			t.Fatalf("job %+v, llamadas %d, esperas %v", f.jobs.finished, f.provider.albumsCalls, f.slept)
		}
	})
	t.Run("espera larga: falla y pausa el worker", func(t *testing.T) {
		f := newWorkerFixtureCAT(hokeArtist())
		f.provider.albumsErrs = []error{rateLimitErr{wait: time.Hour}}
		start := time.Now()
		_, paused := f.worker.RunOnce(context.Background())
		if f.jobs.finished[0].Status != "failed" || len(f.slept) != 0 {
			t.Fatalf("job %+v, esperas %v", f.jobs.finished, f.slept)
		}
		if paused.Before(start.Add(59*time.Minute)) || paused.After(time.Now().Add(time.Hour)) {
			t.Errorf("pausa hasta %v", paused)
		}
	})
}

func TestWorkerArtistaDelCSVSinIdentificarFalla(t *testing.T) {
	f := newWorkerFixtureCAT(csvMuse())
	f.worker.RunOnce(context.Background())
	if fin := f.jobs.finished; len(fin) != 1 || fin[0].Status != "failed" || f.provider.albumsCalls != 0 {
		t.Fatalf("job: %+v", fin)
	}
}

func TestWorkerAlDetenerseDejaLaSincronizacionEnCurso(t *testing.T) {
	f := newWorkerFixtureCAT(hokeArtist())
	ctx, cancel := context.WithCancel(context.Background())
	f.provider.albumsErrs = []error{context.Canceled}
	cancel()
	f.worker.RunOnce(ctx)
	if len(f.jobs.finished) != 0 {
		t.Errorf("no debe cerrarla: vuelve a la cola al arrancar: %+v", f.jobs.finished)
	}
}
