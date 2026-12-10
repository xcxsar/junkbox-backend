package postgres

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// newSyncTestArtist crea un artista del CSV (sin spotify_id) y lo borra al
// terminar, con sus canciones y sincronizaciones.
func newSyncTestArtist(t *testing.T, db *sql.DB, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	exec(t, db, `INSERT INTO artists (id, name) VALUES ($1, $2)`, id, name)
	t.Cleanup(func() {
		exec(t, db, `DELETE FROM song_metadata WHERE artist_id = $1`, id)
		exec(t, db, `DELETE FROM albums WHERE artist_id = $1`, id)
		exec(t, db, `DELETE FROM artists WHERE id = $1`, id)
	})
	return id
}

// CAT-01: cola de sincronizaciones (una activa por artista, manuales
// primero, estado, recuperación tras reinicio) contra PostgreSQL.
func TestCatalogSyncJobsContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	suffix := uuid.NewString()[:8]
	a := newSyncTestArtist(t, db, "Prueba CAT-01 A "+suffix)
	b := newSyncTestArtist(t, db, "Prueba CAT-01 B "+suffix)
	user := newProfileTestUser(t, db)
	if n, _ := q.CountActiveCatalogSyncJobs(ctx); n != 0 {
		t.Skipf("la base tiene %d sincronizaciones activas; la prueba necesita la cola vacía", n)
	}

	st, err := q.GetArtistSyncState(ctx, a)
	if err != nil || st.ActiveStatus != "" || st.LastStatus != "" || st.LastDoneAt.Unix() != 0 || st.LastFinishedAt.Unix() != 0 {
		t.Fatalf("estado inicial: %+v, %v", st, err)
	}

	// a: automática primero; b: manual después. La manual se toma antes.
	if _, err := q.InsertCatalogSyncJob(ctx, sqlc.InsertCatalogSyncJobParams{ArtistID: a, Source: "auto"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.InsertCatalogSyncJob(ctx, sqlc.InsertCatalogSyncJobParams{ArtistID: a, Source: "manual", RequestedBy: &user.ID}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("una segunda activa del mismo artista no se inserta: %v", err)
	}
	if _, err := q.InsertCatalogSyncJob(ctx, sqlc.InsertCatalogSyncJobParams{ArtistID: b, Source: "manual", RequestedBy: &user.ID}); err != nil {
		t.Fatal(err)
	}
	if n, _ := q.CountActiveCatalogSyncJobs(ctx); n != 2 {
		t.Errorf("activas: %d", n)
	}
	mine, err := q.CountUserCatalogSyncJobsSince(ctx, sqlc.CountUserCatalogSyncJobsSinceParams{UserID: user.ID, Since: time.Now().Add(-24 * time.Hour)})
	if err != nil || mine.Total != 1 || time.Since(mine.Oldest) > time.Minute {
		t.Errorf("del usuario (solo manuales): %+v, %v", mine, err)
	}

	first, err := q.ClaimNextCatalogSyncJob(ctx)
	if err != nil || first.ArtistID != b {
		t.Fatalf("la manual va primero: %+v, %v", first, err)
	}
	if st, _ := q.GetArtistSyncState(ctx, b); st.ActiveStatus != "running" {
		t.Errorf("tomada: %+v", st)
	}
	// Reinicio: la que estaba en curso vuelve a la cola.
	if n, err := q.RequeueRunningCatalogSyncJobs(ctx); err != nil || n != 1 {
		t.Fatalf("requeue: %d, %v", n, err)
	}
	first, _ = q.ClaimNextCatalogSyncJob(ctx)
	if err := q.FinishCatalogSyncJob(ctx, sqlc.FinishCatalogSyncJobParams{ID: first.ID, Status: "done"}); err != nil {
		t.Fatal(err)
	}
	second, err := q.ClaimNextCatalogSyncJob(ctx)
	if err != nil || second.ArtistID != a {
		t.Fatalf("después la automática: %+v, %v", second, err)
	}
	if err := q.FinishCatalogSyncJob(ctx, sqlc.FinishCatalogSyncJobParams{ID: second.ID, Status: "failed", LastError: sql.NullString{String: "500", Valid: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.ClaimNextCatalogSyncJob(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("cola vacía: %v", err)
	}

	st, _ = q.GetArtistSyncState(ctx, b)
	if st.ActiveStatus != "" || st.LastStatus != "done" || time.Since(st.LastDoneAt) > time.Minute {
		t.Errorf("b terminada: %+v", st)
	}
	st, _ = q.GetArtistSyncState(ctx, a)
	if st.LastStatus != "failed" || st.LastDoneAt.Unix() != 0 || time.Since(st.LastFinishedAt) > time.Minute {
		t.Errorf("a fallida: %+v", st)
	}
	// Terminada, se puede volver a encolar.
	if _, err := q.InsertCatalogSyncJob(ctx, sqlc.InsertCatalogSyncJobParams{ArtistID: a, Source: "auto"}); err != nil {
		t.Errorf("reencolar: %v", err)
	}
	if n, err := q.PurgeOldCatalogSyncJobs(ctx); err != nil || n != 0 {
		t.Errorf("la purga no toca lo reciente: %d, %v", n, err)
	}
	exec(t, db, `DELETE FROM catalog_sync_jobs WHERE artist_id IN ($1, $2)`, a, b)
}

// CAT-01: resolución del spotify_id y embeddings diferidos.
func TestResolucionYEmbeddingsDiferidosContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	suffix := uuid.NewString()[:8]
	artistID := newSyncTestArtist(t, db, "Prueba CAT-01 R "+suffix)
	exec(t, db, `INSERT INTO song_metadata (track_id, track_name, artist_name, artist_id, popularity) VALUES
		($1, 'Poco popular', 'R', $4, 10), ($2, 'Popular', 'R', $4, 90), ($3, 'Sin popularidad', 'R', $4, NULL)`,
		"t-low-"+suffix, "t-high-"+suffix, "t-null-"+suffix, artistID)

	songs, err := q.ListArtistSongsForResolve(ctx, sqlc.ListArtistSongsForResolveParams{ArtistID: artistID, MaxResults: 3})
	if err != nil || len(songs) != 3 || songs[0].String != "t-high-"+suffix || songs[2].String != "t-null-"+suffix {
		t.Fatalf("orden por popularidad: %v, %v", songs, err)
	}

	if err := q.MarkArtistResolveFailed(ctx, sqlc.MarkArtistResolveFailedParams{ID: artistID, RetryInSeconds: 60}); err != nil {
		t.Fatal(err)
	}
	row, _ := q.GetArtist(ctx, sqlc.GetArtistParams{ID: artistID})
	if row.SpotifyResolveAttempts != 1 || !row.SpotifyResolveNextAt.Valid {
		t.Fatalf("intento fallido: %+v", row)
	}
	spotifyID := sql.NullString{String: "sp-" + suffix, Valid: true}
	if n, err := q.SetArtistSpotifyID(ctx, sqlc.SetArtistSpotifyIDParams{ID: artistID, SpotifyID: spotifyID}); err != nil || n != 1 {
		t.Fatalf("asignar: %d, %v", n, err)
	}
	row, _ = q.GetArtist(ctx, sqlc.GetArtistParams{ID: artistID})
	if row.SpotifyID != spotifyID || row.SpotifyResolveAttempts != 0 || row.SpotifyResolveNextAt.Valid {
		t.Errorf("tras resolver: %+v", row)
	}
	if n, _ := q.SetArtistSpotifyID(ctx, sqlc.SetArtistSpotifyIDParams{ID: artistID, SpotifyID: sql.NullString{String: "otro", Valid: true}}); n != 0 {
		t.Error("no pisa un spotify_id existente")
	}
	other := newSyncTestArtist(t, db, "Prueba CAT-01 R2 "+suffix)
	if _, err := q.SetArtistSpotifyID(ctx, sqlc.SetArtistSpotifyIDParams{ID: other, SpotifyID: spotifyID}); !isUniqueViolation(err) {
		t.Errorf("el ID de otro artista: %v", err)
	}

	// Embeddings diferidos con el importador.
	imp := NewCatalogImporter(db)
	artist := domain.ImportedArtist{SpotifyID: spotifyID.String, Name: "Prueba CAT-01 R " + suffix}
	album := domain.ImportedAlbum{SpotifyID: "al-" + suffix, Title: "Álbum", Artist: artist, AlbumType: "album", TotalTracks: 2}
	nueva := domain.ImportedTrack{SpotifyID: "t-new-" + suffix, Name: "Nueva", Artist: artist, Album: album}
	existente := domain.ImportedTrack{SpotifyID: "t-high-" + suffix, Name: "Popular", Artist: artist, Album: album}
	got, err := imp.ImportTracksDeferred(ctx, []domain.ImportedTrack{nueva, existente})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].PendingEmbedding || got[1].PendingEmbedding {
		t.Errorf("diferidas: %+v", got)
	}
	var albumLinked bool
	_ = db.QueryRowContext(ctx, `SELECT album_id IS NOT NULL FROM song_metadata WHERE track_id = $1`, existente.SpotifyID).Scan(&albumLinked)
	if !albumLinked {
		t.Error("la canción del CSV con el mismo track_id queda enlazada a su álbum")
	}

	und, err := q.UndeferSongEmbedding(ctx, got[0].ID)
	if err != nil || und.TrackID.String != nueva.SpotifyID {
		t.Fatalf("pasar a pendiente: %+v, %v", und, err)
	}
	if _, err := q.UndeferSongEmbedding(ctx, got[0].ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("ya pendiente: %v", err)
	}
	// Una importación normal (búsqueda) de una canción diferida la deja
	// pendiente.
	got2, err := imp.ImportTracksDeferred(ctx, []domain.ImportedTrack{{SpotifyID: "t-new2-" + suffix, Name: "Otra", Artist: artist, Album: album}})
	if err != nil || got2[0].PendingEmbedding {
		t.Fatalf("otra diferida: %+v, %v", got2, err)
	}
	got3, err := imp.ImportTracks(ctx, []domain.ImportedTrack{{SpotifyID: "t-new2-" + suffix, Name: "Otra", Artist: artist, Album: album}})
	if err != nil || !got3[0].PendingEmbedding {
		t.Errorf("la búsqueda la pasa a pendiente: %+v, %v", got3, err)
	}
	exec(t, db, `DELETE FROM song_metadata WHERE album_id IN (SELECT id FROM albums WHERE spotify_id = $1)`, album.SpotifyID)
	exec(t, db, `DELETE FROM albums WHERE spotify_id = $1`, album.SpotifyID)
}
