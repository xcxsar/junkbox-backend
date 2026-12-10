package postgres

import (
	"context"
	"database/sql"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// RATE-01: el reparto por media estrella del detalle, con el MusicService
// real sobre PostgreSQL. count y average del detalle deben coincidir con
// las columnas que mantiene el trigger (incluido el redondeo de 4.625) tras
// votar, cambiar un voto y borrarlo.
func TestRepartoDeVotosContraPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	q := sqlc.New(db)
	svc := services.NewMusicService(q, NewCatalogImporter(db), nil, nil, 0, services.SearchEnrichment{})

	suffix := uuid.NewString()[:8]
	artist := domain.ImportedArtist{SpotifyID: "r01-artist-" + suffix, Name: "Prueba RATE-01 " + suffix}
	album := domain.ImportedAlbum{SpotifyID: "r01-album-" + suffix, Title: "Álbum RATE-01", Artist: artist, AlbumType: "album", TotalTracks: 1}
	songs, err := NewCatalogImporter(db).ImportTracks(ctx, []domain.ImportedTrack{{SpotifyID: "r01-track-" + suffix, Name: "Canción RATE-01", Artist: artist, Album: album}})
	if err != nil {
		t.Fatal(err)
	}
	songID := songs[0].ID
	t.Cleanup(func() {
		exec(t, db, `DELETE FROM song_metadata WHERE id = $1`, songID)
		exec(t, db, `DELETE FROM albums WHERE spotify_id = $1`, album.SpotifyID)
		exec(t, db, `DELETE FROM artists WHERE spotify_id = $1`, artist.SpotifyID)
	})
	var albumID, artistID uuid.UUID
	if err := db.QueryRowContext(ctx, `SELECT album_id, artist_id FROM song_metadata WHERE id = $1`, songID).Scan(&albumID, &artistID); err != nil {
		t.Fatal(err)
	}
	users := make([]uuid.UUID, 5)
	for i := range users {
		users[i] = newProfileTestUser(t, db).ID
	}

	// checkSong compara el detalle con avg_rating/ratings_count y con el
	// reparto esperado.
	checkSong := func(what string, want map[string]int32) {
		t.Helper()
		detail, err := svc.GetTrack(ctx, strconv.Itoa(int(songID)))
		if err != nil {
			t.Fatalf("%s: GetTrack: %v", what, err)
		}
		var dbCount int32
		var dbAvg sql.NullFloat64
		_ = db.QueryRowContext(ctx, `SELECT ratings_count, avg_rating FROM song_metadata WHERE id = $1`, songID).Scan(&dbCount, &dbAvg)
		r := detail.Ratings
		if r.Count != dbCount || (r.Average == nil) != !dbAvg.Valid || (r.Average != nil && *r.Average != dbAvg.Float64) {
			t.Errorf("%s: detalle %s, trigger {%d %v}", what, formatRatings(r), dbCount, dbAvg)
		}
		if len(r.Distribution) != 10 {
			t.Fatalf("%s: reparto con %d claves", what, len(r.Distribution))
		}
		for _, score := range domain.RatingScores {
			key := strconv.FormatFloat(score, 'f', -1, 64)
			if r.Distribution[key] != want[key] {
				t.Errorf("%s: clave %s = %d, esperaba %d", what, key, r.Distribution[key], want[key])
			}
		}
	}

	checkSong("sin votos", map[string]int32{})

	vote := func(user uuid.UUID, score float64) uuid.UUID {
		t.Helper()
		row, err := q.UpsertSongRating(ctx, sqlc.UpsertSongRatingParams{UserID: user, SongID: songID, Score: score})
		if err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	first := vote(users[0], 5)
	vote(users[1], 5)
	vote(users[2], 4.5)
	vote(users[3], 4)
	checkSong("5, 5, 4.5, 4 (4.625 → 4.63)", map[string]int32{"5": 2, "4.5": 1, "4": 1})

	vote(users[0], 0.5) // cambia su voto
	vote(users[4], 1.5)
	checkSong("cambio de voto", map[string]int32{"5": 1, "4.5": 1, "4": 1, "0.5": 1, "1.5": 1})

	if _, err := q.DeleteRating(ctx, first); err != nil {
		t.Fatal(err)
	}
	checkSong("voto borrado", map[string]int32{"5": 1, "4.5": 1, "4": 1, "1.5": 1})

	// Álbum y artista: solo sus votos directos (los de la canción no cuentan).
	if _, err := q.UpsertAlbumRating(ctx, sqlc.UpsertAlbumRatingParams{UserID: users[0], AlbumID: albumID, Score: 3.5}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetAlbum(ctx, albumID.String())
	if err != nil || got.Ratings.Count != 1 || got.Ratings.Distribution["3.5"] != 1 || *got.Ratings.Average != 3.5 {
		t.Errorf("álbum: %+v, %v", got.Ratings, err)
	}
	if got.Tracks[0].Ratings.Distribution != nil || got.Tracks[0].Ratings.Count != 4 {
		t.Errorf("la pista del álbum trae count pero no reparto: %+v", got.Tracks[0].Ratings)
	}
	a, err := svc.GetArtist(ctx, artistID.String())
	if err != nil || a.Ratings.Count != 0 || a.Ratings.Average != nil || len(a.Ratings.Distribution) != 10 {
		t.Errorf("artista sin votos directos: %+v, %v", a.Ratings, err)
	}
	if _, err := q.UpsertArtistRating(ctx, sqlc.UpsertArtistRatingParams{UserID: users[1], ArtistID: artistID, Score: 2}); err != nil {
		t.Fatal(err)
	}
	a, _ = svc.GetArtist(ctx, artistID.String())
	if a.Ratings.Count != 1 || a.Ratings.Distribution["2"] != 1 {
		t.Errorf("artista: %+v", a.Ratings)
	}
}
