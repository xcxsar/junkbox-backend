package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

func TestRatingsFromDistribution(t *testing.T) {
	cases := []struct {
		name  string
		rows  []scoreVotes
		count int32
		avg   *float64
	}{
		{"sin votos", nil, 0, nil},
		{"un voto", []scoreVotes{{4.5, 1}}, 1, avgp(4.5)},
		// 4.5 + 5 + 5 = 14.5 / 3 = 4.8333… → 4.83
		{"periódico", []scoreVotes{{4.5, 1}, {5, 2}}, 3, avgp(4.83)},
		// 5 + 5 + 4.5 + 4 = 18.5 / 4 = 4.625 → 4.63 (mitad hacia arriba,
		// como round(numeric) de avg_rating)
		{"mitad exacta", []scoreVotes{{5, 2}, {4.5, 1}, {4, 1}}, 4, avgp(4.63)},
		// 0.5 + 1 = 1.5 / 2 = 0.75
		{"medias estrellas bajas", []scoreVotes{{0.5, 1}, {1, 1}}, 2, avgp(0.75)},
		// 1 + 1 + 2 = 4 / 3 = 1.3333… → 1.33
		{"hacia abajo", []scoreVotes{{1, 2}, {2, 1}}, 3, avgp(1.33)},
		{"muchos votos", []scoreVotes{{5, 1_000_000}, {0.5, 1_000_000}}, 2_000_000, avgp(2.75)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ratingsFromDistribution(c.rows)
			checkRatings(t, c.name, got, c.count, c.avg)
			if len(got.Distribution) != 10 {
				t.Fatalf("debe traer las 10 claves: %v", got.Distribution)
			}
			var sum int32
			for _, n := range got.Distribution {
				sum += n
			}
			if sum != got.Count {
				t.Errorf("count (%d) debe ser la suma del reparto (%d)", got.Count, sum)
			}
			for _, r := range c.rows {
				if got.Distribution[scoreKey(r.score)] != r.votes {
					t.Errorf("clave %s: %d, esperaba %d", scoreKey(r.score), got.Distribution[scoreKey(r.score)], r.votes)
				}
			}
		})
	}
}

func TestRatingsDistributionJSON(t *testing.T) {
	got := ratingsFromDistribution([]scoreVotes{{5, 3}, {4.5, 1}, {0.5, 2}})
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	// 5·3 + 4.5 + 0.5·2 = 20.5 / 6 = 3.4166… → 3.42
	want := `{"count":6,"average":3.42,"distribution":{"0.5":2,"1":0,"1.5":0,"2":0,"2.5":0,"3":0,"3.5":0,"4":0,"4.5":1,"5":3}}`
	if string(b) != want {
		t.Errorf("JSON:\n%s\nesperaba\n%s", b, want)
	}
	// Fuera del detalle no hay reparto: el campo se omite.
	b, _ = json.Marshal(ratingStats(2, avgp(4)))
	if string(b) != `{"count":2,"average":4}` {
		t.Errorf("sin reparto: %s", b)
	}
}

// El detalle de los tres objetivos trae el reparto, con count y average
// calculados de él (no de las columnas desnormalizadas).
func TestDetallesTraenElReparto(t *testing.T) {
	ctx := context.Background()
	votes := map[float64]int32{5: 2, 3.5: 1}
	check := func(t *testing.T, what string, got *domain.RatingStats) {
		t.Helper()
		checkRatings(t, what, got, 3, avgp(4.5))
		if got.Distribution["5"] != 2 || got.Distribution["3.5"] != 1 || got.Distribution["1"] != 0 || len(got.Distribution) != 10 {
			t.Errorf("%s: reparto %v", what, got.Distribution)
		}
	}

	f := newMusicFixture(false)
	f.catalog.distribution = votes
	// Las columnas desnormalizadas van una lectura por detrás (llegó un voto).
	f.catalog.track = &sqlc.GetTrackRow{ID: 7, RatingsCount: 2, AvgRating: avgp(5)}
	f.catalog.album = &sqlc.GetAlbumRow{ID: uuid.New(), RatingsCount: 2, AvgRating: avgp(5)}
	f.catalog.artist = &sqlc.GetArtistRow{ID: uuid.New(), Name: "Hoke", RatingsCount: 2, AvgRating: avgp(5)}

	track, err := f.svc.GetTrack(ctx, "7")
	if err != nil {
		t.Fatal(err)
	}
	check(t, "canción", track.Ratings)
	album, err := f.svc.GetAlbum(ctx, f.catalog.album.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	check(t, "álbum", album.Ratings)
	artist, err := f.svc.GetArtist(ctx, f.catalog.artist.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	check(t, "artista", artist.Ratings)

	// Las pistas del álbum (una lista) no traen reparto.
	f.catalog.albumTracks = []sqlc.ListTracksByAlbumRow{{ID: 1, RatingsCount: 1, AvgRating: avgp(5)}}
	album, _ = f.svc.GetAlbum(ctx, f.catalog.album.ID.String())
	if album.Tracks[0].Ratings.Distribution != nil {
		t.Errorf("las pistas del álbum no traen reparto: %+v", album.Tracks[0].Ratings)
	}
}

func TestDetalleSinVotosTraeCeros(t *testing.T) {
	f := newMusicFixture(false)
	f.catalog.track = &sqlc.GetTrackRow{ID: 7}
	got, err := f.svc.GetTrack(context.Background(), "7")
	if err != nil {
		t.Fatal(err)
	}
	checkRatings(t, "sin votos", got.Ratings, 0, nil)
	for _, score := range domain.RatingScores {
		if n, ok := got.Ratings.Distribution[scoreKey(score)]; !ok || n != 0 {
			t.Errorf("clave %s: %d %v", scoreKey(score), n, ok)
		}
	}
}

// Las listas y los resúmenes de las reseñas no consultan el reparto.
func TestListasYResumenesNoConsultanElReparto(t *testing.T) {
	ctx := context.Background()
	f := newMusicFixture(false)
	f.catalog.distribution = map[float64]int32{5: 1}
	f.catalog.tracks = []sqlc.SearchTracksTrigramRow{localTrack("Aimbot", 1.0)}
	f.catalog.track = &sqlc.GetTrackRow{ID: 7}
	f.catalog.album = &sqlc.GetAlbumRow{ID: uuid.New()}
	f.catalog.artist = &sqlc.GetArtistRow{ID: uuid.New(), Name: "Hoke"}
	f.catalog.artistTracks = []sqlc.ListTracksByArtistRow{{ID: 1}}
	f.catalog.artistAlbums = []sqlc.ListAlbumsByArtistRow{{ID: uuid.New()}}

	res, err := f.svc.Search(ctx, "Aimbot", "track", 0)
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Results.([]domain.Track)[0].Ratings; r == nil || r.Distribution != nil {
		t.Errorf("búsqueda: %+v", r)
	}
	if _, err := f.svc.ArtistTracks(ctx, f.catalog.artist.ID.String(), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ArtistAlbums(ctx, f.catalog.artist.ID.String(), 0); err != nil {
		t.Fatal(err)
	}
	for _, target := range []domain.Target{
		{Type: domain.TargetSong, SongID: 7},
		{Type: domain.TargetAlbum, AlbumID: f.catalog.album.ID},
		{Type: domain.TargetArtist, ArtistID: f.catalog.artist.ID},
	} {
		if _, err := f.svc.SummarizeTarget(ctx, target); err != nil {
			t.Fatal(err)
		}
	}
	if f.catalog.distributions != 0 {
		t.Errorf("se consultó el reparto %d veces fuera del detalle", f.catalog.distributions)
	}
}

func TestDetalleErrorDelRepartoSePropaga(t *testing.T) {
	f := newMusicFixture(false)
	f.catalog.track = &sqlc.GetTrackRow{ID: 7}
	f.catalog.distErr = errors.New("db caída")
	if _, err := f.svc.GetTrack(context.Background(), "7"); err == nil {
		t.Fatal("un error de la consulta del reparto debe propagarse")
	}
	f.catalog.distErr = nil
	f.catalog.track = nil
	if _, err := f.svc.GetTrack(context.Background(), "7"); !errors.Is(err, domain.ErrNotFound) || f.catalog.distributions != 1 {
		t.Errorf("canción inexistente: 404 sin consultar el reparto: %v (%d)", err, f.catalog.distributions)
	}
}

// --- ART-01: contadores del catálogo en el detalle del artista ---

func TestGetArtistTraeContadoresDelCatalogo(t *testing.T) {
	ctx := context.Background()
	f := newMusicFixture(false)
	f.catalog.artist = &sqlc.GetArtistRow{ID: uuid.New(), Name: "The Weeknd"}
	f.catalog.catalogCounts = sqlc.GetArtistCatalogCountsRow{ReleasesCount: 61, TracksCount: 400}

	artist, err := f.svc.GetArtist(ctx, f.catalog.artist.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	if artist.ReleasesCount == nil || *artist.ReleasesCount != 61 || artist.TracksCount == nil || *artist.TracksCount != 400 {
		t.Fatalf("contadores: %v %v", artist.ReleasesCount, artist.TracksCount)
	}
	b, _ := json.Marshal(artist)
	if !strings.Contains(string(b), `"releases_count":61,"tracks_count":400`) {
		t.Errorf("JSON: %s", b)
	}

	// Fuera del detalle (búsqueda, resumen de reseñas) no se cuentan ni salen.
	f.catalog.catalogCountsN = 0
	f.catalog.artists = []sqlc.SearchArtistsTrigramRow{{ID: f.catalog.artist.ID, Name: "The Weeknd", Score: 1}}
	res, err := f.svc.Search(ctx, "The Weeknd", "artist", 0)
	if err != nil {
		t.Fatal(err)
	}
	got := res.Results.([]domain.Artist)[0]
	summary, err := f.svc.SummarizeTarget(ctx, domain.Target{Type: domain.TargetArtist, ArtistID: f.catalog.artist.ID})
	if err != nil {
		t.Fatal(err)
	}
	if got.ReleasesCount != nil || summary.(*domain.Artist).ReleasesCount != nil || f.catalog.catalogCountsN != 0 {
		t.Errorf("fuera del detalle: búsqueda %v, resumen %v, consultas %d", got.ReleasesCount, summary.(*domain.Artist).ReleasesCount, f.catalog.catalogCountsN)
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), "releases_count") {
		t.Errorf("la búsqueda no debe traer contadores: %s", b)
	}

	// Un error al contar se propaga.
	f.catalog.catalogCountsErr = errors.New("db caída")
	if _, err := f.svc.GetArtist(ctx, f.catalog.artist.ID.String()); err == nil {
		t.Error("el error de la consulta debe propagarse")
	}
}
