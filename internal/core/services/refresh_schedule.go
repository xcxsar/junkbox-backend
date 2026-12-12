package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// Calendario de renovación de "Hecho para tus oídos" y de las sugerencias
// (PREF-02), alineado a la medianoche de la zona del usuario:
//   - daily: cada medianoche;
//   - every_3_days: la medianoche de los días fijos de un ciclo de 3, el
//     mismo para todos (días cuyo número desde 1970-01-01 es múltiplo de 3);
//   - weekly: cada lunes a las 00:00;
//   - never: nunca.
//
// La primera selección puede durar menos que el intervalo: calculada el
// domingo con weekly, se renueva el lunes.

// nextRefresh devuelve la primera renovación posterior a computedAt, o nil
// con never. Una frecuencia desconocida se trata como la de por defecto.
func nextRefresh(frequency string, computedAt time.Time, loc *time.Location) *time.Time {
	local := computedAt.In(loc)
	y, m, d := local.Date()
	days := 0
	switch frequency {
	case domain.FrequencyNever:
		return nil
	case domain.FrequencyDaily:
		days = 1
	case domain.FrequencyEvery3Days:
		// Día civil sin zona, para contar días sin que el DST mueva nada.
		n := int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
		days = 3 - n%3
	default: // weekly
		days = (int(time.Monday) - int(local.Weekday()) + 7) % 7
		if days == 0 {
			days = 7
		}
	}
	// time.Date normaliza el día. Si la medianoche no existe por un cambio
	// de horario (p. ej. America/Santiago), puede devolver una hora del día
	// anterior: se avanza hasta el primer instante del día que toca.
	next := time.Date(y, m, d+days, 0, 0, 0, 0, loc)
	wy, wm, wd := time.Date(y, m, d+days, 12, 0, 0, 0, loc).Date()
	for i := 0; i < 3; i++ {
		if ny, nm, nd := next.In(loc).Date(); ny == wy && nm == wm && nd == wd {
			break
		}
		next = next.Add(time.Hour)
	}
	return &next
}

// refreshDue indica si una selección calculada en computedAt (en la zona
// loc) ya debe renovarse en now.
func refreshDue(frequency string, computedAt time.Time, loc *time.Location, now time.Time) bool {
	next := nextRefresh(frequency, computedAt, loc)
	return next != nil && !now.Before(*next)
}

// FrequencyReader lee la frecuencia de recomendaciones del usuario
// (PREF-01). Lo implementa *sqlc.Queries.
type FrequencyReader interface {
	GetUserPreferences(ctx context.Context, userID uuid.UUID) (sqlc.UserPreference, error)
}

// recommendationFrequency devuelve la frecuencia guardada o la de por
// defecto si el usuario nunca guardó preferencias.
func recommendationFrequency(ctx context.Context, prefs FrequencyReader, userID uuid.UUID) (string, error) {
	row, err := prefs.GetUserPreferences(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DefaultUserPreferences.RecommendationFrequency, nil
	}
	if err != nil {
		return "", fmt.Errorf("preferencias: leer frecuencia: %w", err)
	}
	return row.RecommendationFrequency, nil
}

// storedLocation carga la zona guardada con una selección. Si ya no es
// válida (no debería pasar), usa fallback.
func storedLocation(tz string, fallback *time.Location) *time.Location {
	if loc, err := loadTimezone(tz); err == nil {
		return loc
	}
	return fallback
}
