package postgres

import (
	"context"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// ART-01: releases_count y tracks_count del detalle del artista cuentan sus
// lanzamientos y canciones en el catálogo, sin el tope de 50 de los
// listados, y no cuentan los de otro artista.
func TestContadoresDelArtistaContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	imp := NewCatalogImporter(db)
	svc := services.NewMusicService(q, imp, nil, nil, 0, services.SearchEnrichment{})

	suffix := uuid.NewString()[:8]
	artist := domain.ImportedArtist{SpotifyID: "a01-artist-" + suffix, Name: "Prueba ART-01 " + suffix}
	guest := domain.ImportedArtist{SpotifyID: "a01-guest-" + suffix, Name: "Invitado ART-01 " + suffix}
	var albums []domain.ImportedAlbum
	var tracks []domain.ImportedTrack
	for i := range 55 { // más que el tope de 50 de /albums
		al := domain.ImportedAlbum{SpotifyID: "a01-album-" + suffix + "-" + strconv.Itoa(i), Title: "Lanzamiento", Artist: artist, AlbumType: "single", TotalTracks: 1}
		albums = append(albums, al)
		tracks = append(tracks, domain.ImportedTrack{SpotifyID: "a01-track-" + suffix + "-" + strconv.Itoa(i), Name: "Canción", Artist: artist, Album: al})
	}
	// Una canción de otro artista en un lanzamiento suyo: no cuenta como
	// canción del artista.
	tracks = append(tracks, domain.ImportedTrack{SpotifyID: "a01-guest-track-" + suffix, Name: "Colaboración", Artist: guest, Album: albums[0]})
	if _, err := imp.ImportAlbums(ctx, albums); err != nil {
		t.Fatal(err)
	}
	if _, err := imp.ImportTracks(ctx, tracks); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		exec(t, db, `DELETE FROM song_metadata WHERE track_id LIKE $1`, "a01-%"+suffix+"%")
		exec(t, db, `DELETE FROM albums WHERE spotify_id LIKE $1`, "a01-album-"+suffix+"%")
		exec(t, db, `DELETE FROM artists WHERE spotify_id IN ($1, $2)`, artist.SpotifyID, guest.SpotifyID)
	})

	var artistID uuid.UUID
	if err := db.QueryRowContext(ctx, `SELECT id FROM artists WHERE spotify_id = $1`, artist.SpotifyID).Scan(&artistID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetArtist(ctx, artistID.String())
	if err != nil {
		t.Fatal(err)
	}
	if got.ReleasesCount == nil || *got.ReleasesCount != 55 || got.TracksCount == nil || *got.TracksCount != 55 {
		t.Errorf("contadores: lanzamientos %v, canciones %v; esperaba 55 y 55", got.ReleasesCount, got.TracksCount)
	}
	list, err := svc.ArtistAlbums(ctx, artistID.String(), 50)
	if err != nil || len(list) != 50 {
		t.Errorf("el listado sigue con tope de 50: %d, %v", len(list), err)
	}
}
