package services

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

// scoreVotes es una fila del reparto: un puntaje y cuántos votos tiene.
type scoreVotes struct {
	score float64
	votes int32
}

// detailRatings devuelve las estadísticas de calificación del detalle de un
// objetivo con su reparto por media estrella (RATE-01). count y average se
// calculan con las mismas filas que el reparto, así que siempre cuadran,
// aunque llegue un voto entre la lectura del objetivo y esta.
func (s *MusicService) detailRatings(ctx context.Context, target domain.Target) (*domain.RatingStats, error) {
	var rows []scoreVotes
	switch target.Type {
	case domain.TargetSong:
		got, err := s.catalog.GetSongRatingDistribution(ctx, sql.NullInt32{Int32: target.SongID, Valid: true})
		if err != nil {
			return nil, fmt.Errorf("music: reparto de votos de la canción: %w", err)
		}
		for _, r := range got {
			rows = append(rows, scoreVotes{r.Score, r.Votes})
		}
	case domain.TargetAlbum:
		got, err := s.catalog.GetAlbumRatingDistribution(ctx, uuidPtr(target.AlbumID))
		if err != nil {
			return nil, fmt.Errorf("music: reparto de votos del álbum: %w", err)
		}
		for _, r := range got {
			rows = append(rows, scoreVotes{r.Score, r.Votes})
		}
	case domain.TargetArtist:
		got, err := s.catalog.GetArtistRatingDistribution(ctx, uuidPtr(target.ArtistID))
		if err != nil {
			return nil, fmt.Errorf("music: reparto de votos del artista: %w", err)
		}
		for _, r := range got {
			rows = append(rows, scoreVotes{r.Score, r.Votes})
		}
	default:
		return nil, fmt.Errorf("music: tipo de objetivo desconocido %q", target.Type)
	}
	return ratingsFromDistribution(rows), nil
}

// ratingsFromDistribution arma count, average y las 10 claves del reparto
// (con 0 las que no tienen votos). average se redondea a 2 decimales igual
// que avg_rating en la base (round de NUMERIC: mitades hacia arriba), con
// aritmética entera para no arrastrar errores de coma flotante.
func ratingsFromDistribution(rows []scoreVotes) *domain.RatingStats {
	dist := make(map[string]int32, len(domain.RatingScores))
	for _, score := range domain.RatingScores {
		dist[scoreKey(score)] = 0
	}
	var count, halves int64 // halves: suma de los puntajes en medias estrellas
	for _, r := range rows {
		dist[scoreKey(r.score)] += r.votes
		count += int64(r.votes)
		halves += int64(r.score*2) * int64(r.votes)
	}
	stats := &domain.RatingStats{Count: int32(count), Distribution: dist}
	stats.Average = roundedAverage(halves, count)
	return stats
}

// roundedAverage es el promedio de count votos que suman halves medias
// estrellas, redondeado a 2 decimales (la mitad hacia arriba) con
// aritmética entera. Es nil si no hay votos.
func roundedAverage(halves, count int64) *float64 {
	if count <= 0 {
		return nil
	}
	// average·100 = halves·100 / (2·count)
	num, den := halves*100, 2*count
	cents := (2*num + den) / (2 * den)
	avg := float64(cents) / 100
	return &avg
}

// scoreKey es la clave del reparto: "0.5", "1", "1.5" … "5".
func scoreKey(score float64) string {
	return strconv.FormatFloat(score, 'f', -1, 64)
}

func uuidPtr(id uuid.UUID) *uuid.UUID { return &id }
