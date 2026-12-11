package postgres

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// REV-02 contra PostgreSQL, con los servicios reales: la reseña propia por
// objetivo (canción, álbum y artista), sin confundirla con la de otro
// usuario ni con la de otro objetivo, y el 409 con el id de la existente.
func TestMiResenaContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	music := services.NewMusicService(q, NewCatalogImporter(db), nil, nil, 0, services.SearchEnrichment{})
	svc := services.NewReviewService(q, music, nil)

	suffix := uuid.NewString()[:8]
	artist := domain.ImportedArtist{SpotifyID: "r02-artist-" + suffix, Name: "Prueba REV-02 " + suffix}
	album := domain.ImportedAlbum{SpotifyID: "r02-album-" + suffix, Title: "Álbum REV-02", Artist: artist, AlbumType: "album", TotalTracks: 1}
	songs, err := NewCatalogImporter(db).ImportTracks(ctx, []domain.ImportedTrack{{SpotifyID: "r02-track-" + suffix, Name: "Canción REV-02", Artist: artist, Album: album}})
	if err != nil {
		t.Fatal(err)
	}
	songID := strconv.Itoa(int(songs[0].ID))
	t.Cleanup(func() {
		exec(t, db, `DELETE FROM song_metadata WHERE id = $1`, songs[0].ID)
		exec(t, db, `DELETE FROM albums WHERE spotify_id = $1`, album.SpotifyID)
		exec(t, db, `DELETE FROM artists WHERE spotify_id = $1`, artist.SpotifyID)
	})
	var albumID, artistID uuid.UUID
	if err := db.QueryRowContext(ctx, `SELECT album_id, artist_id FROM song_metadata WHERE id = $1`, songs[0].ID).Scan(&albumID, &artistID); err != nil {
		t.Fatal(err)
	}
	albumRef, artistRef := albumID.String(), artistID.String()
	me := newProfileTestUser(t, db).ID
	other := newProfileTestUser(t, db).ID

	targets := map[string]string{domain.TargetSong: songID, domain.TargetAlbum: albumRef, domain.TargetArtist: artistRef}
	for typ, id := range targets {
		if _, err := svc.GetMine(ctx, me, typ, id); !errors.Is(err, domain.ErrReviewNotFoundForTarget) {
			t.Fatalf("%s sin reseñas: %v", typ, err)
		}
	}

	// El otro usuario reseña la canción; yo, el álbum.
	if _, err := svc.Create(ctx, other, domain.TargetSong, songID, services.ReviewInput{Content: "La del otro usuario"}); err != nil {
		t.Fatal(err)
	}
	mine, err := svc.Create(ctx, me, domain.TargetAlbum, albumRef, services.ReviewInput{Content: "Mi reseña del álbum"})
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.GetMine(ctx, me, domain.TargetAlbum, albumRef)
	if err != nil || got.ID != mine.ID || got.Author.ID != me {
		t.Fatalf("mi reseña del álbum: %+v, %v", got, err)
	}
	if _, err := svc.GetMine(ctx, me, domain.TargetSong, songID); !errors.Is(err, domain.ErrReviewNotFoundForTarget) {
		t.Errorf("la de otro usuario no es la mía: %v", err)
	}
	if _, err := svc.GetMine(ctx, me, domain.TargetArtist, artistRef); !errors.Is(err, domain.ErrReviewNotFoundForTarget) {
		t.Errorf("la del álbum no es la del artista: %v", err)
	}
	if _, err := svc.GetMine(ctx, me, domain.TargetSong, "2147483000"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("objetivo inexistente: %v", err)
	}

	// Segunda reseña del mismo objetivo: 409 con el id de la existente.
	_, err = svc.Create(ctx, me, domain.TargetAlbum, albumRef, services.ReviewInput{Content: "Otra reseña del álbum"})
	var exists *domain.ReviewExistsError
	if !errors.As(err, &exists) || exists.ReviewID != mine.ID || !errors.Is(err, domain.ErrReviewAlreadyExists) {
		t.Fatalf("409: %v", err)
	}

	exec(t, db, `DELETE FROM reviews WHERE user_id IN ($1, $2)`, me, other)
}
