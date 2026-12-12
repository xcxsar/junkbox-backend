package services

import (
	"testing"
	"time"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// PREF-02: la renovación cae en la medianoche local de cada frecuencia.
func TestNextRefresh(t *testing.T) {
	mzt := mustLoc(t, "America/Mazatlan")
	// Jueves 2026-12-10 23:30 en Mazatlán (06:30 UTC del viernes).
	thu := time.Date(2026, 12, 10, 23, 30, 0, 0, mzt)
	mon := time.Date(2026, 12, 14, 0, 0, 0, 0, mzt)
	cases := []struct {
		name string
		freq string
		at   time.Time
		want time.Time
	}{
		{"daily: medianoche siguiente", domain.FrequencyDaily, thu, time.Date(2026, 12, 11, 0, 0, 0, 0, mzt)},
		{"daily: justo a medianoche cuenta como el día que empieza", domain.FrequencyDaily, mon, time.Date(2026, 12, 15, 0, 0, 0, 0, mzt)},
		{"weekly: el lunes siguiente", domain.FrequencyWeekly, thu, mon},
		{"weekly: calculada el lunes, el lunes de la semana próxima", domain.FrequencyWeekly, mon.Add(10 * time.Hour), time.Date(2026, 12, 21, 0, 0, 0, 0, mzt)},
		{"weekly: domingo, al día siguiente", domain.FrequencyWeekly, time.Date(2026, 12, 13, 22, 0, 0, 0, mzt), mon},
		{"frecuencia desconocida = weekly", "monthly", thu, mon},
		// 2026-12-10 es el día 20797 desde 1970-01-01 (20797 % 3 = 1): el
		// siguiente múltiplo de 3 es 20799 = 2026-12-12.
		{"every_3_days: siguiente día del ciclo", domain.FrequencyEvery3Days, thu, time.Date(2026, 12, 12, 0, 0, 0, 0, mzt)},
		{"every_3_days: calculada un día del ciclo, 3 días después", domain.FrequencyEvery3Days, time.Date(2026, 12, 12, 9, 0, 0, 0, mzt), time.Date(2026, 12, 15, 0, 0, 0, 0, mzt)},
	}
	for _, c := range cases {
		got := nextRefresh(c.freq, c.at, mzt)
		if got == nil || !got.Equal(c.want) {
			t.Errorf("%s: %v, esperaba %v", c.name, got, c.want)
		}
	}
	if got := nextRefresh(domain.FrequencyNever, thu, mzt); got != nil {
		t.Errorf("never: %v, esperaba nil", got)
	}
}

// La zona decide el día: las 23:30 del jueves en Mazatlán ya son viernes en
// UTC, y every_3_days y daily lo reflejan.
func TestNextRefreshUsaLaZona(t *testing.T) {
	at := time.Date(2026, 12, 11, 6, 30, 0, 0, time.UTC) // jueves 23:30 en Mazatlán
	if got := nextRefresh(domain.FrequencyDaily, at, time.UTC); !got.Equal(time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("UTC: %v", got)
	}
	mzt := mustLoc(t, "America/Mazatlan")
	if got := nextRefresh(domain.FrequencyDaily, at, mzt); !got.Equal(time.Date(2026, 12, 11, 0, 0, 0, 0, mzt)) {
		t.Errorf("Mazatlán: %v", got)
	}
}

// Con cambio de horario la renovación sigue siendo a medianoche local, y si
// la medianoche no existe se corre a la primera hora válida.
func TestNextRefreshCambioDeHorario(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	// El DST de EE. UU. termina el domingo 2026-11-01: el sábado a las 22:00
	// el lunes siguiente sigue cayendo a las 00:00 locales.
	got := nextRefresh(domain.FrequencyWeekly, time.Date(2026, 10, 31, 22, 0, 0, 0, ny), ny)
	if h, m, _ := got.Clock(); !got.Equal(time.Date(2026, 11, 2, 0, 0, 0, 0, ny)) || h != 0 || m != 0 {
		t.Errorf("fin del DST: %v", got)
	}
	// En Santiago de Chile el horario de verano empieza a las 00:00 del
	// 2026-09-06: esa medianoche no existe.
	scl := mustLoc(t, "America/Santiago")
	got = nextRefresh(domain.FrequencyDaily, time.Date(2026, 9, 5, 12, 0, 0, 0, scl), scl)
	// 00:00 -04 pasa a 01:00 -03: el primer instante del día 6 es 04:00 UTC.
	if !got.Equal(time.Date(2026, 9, 6, 4, 0, 0, 0, time.UTC)) {
		t.Errorf("medianoche inexistente: %v, esperaba 2026-09-06 01:00 -03", got.In(scl))
	}
}

func TestRefreshDue(t *testing.T) {
	mzt := mustLoc(t, "America/Mazatlan")
	at := time.Date(2026, 12, 10, 15, 0, 0, 0, mzt)
	midnight := time.Date(2026, 12, 11, 0, 0, 0, 0, mzt)
	if refreshDue(domain.FrequencyDaily, at, mzt, midnight.Add(-time.Second)) {
		t.Error("antes de medianoche no debe vencer")
	}
	if !refreshDue(domain.FrequencyDaily, at, mzt, midnight) {
		t.Error("a medianoche debe vencer")
	}
	if refreshDue(domain.FrequencyNever, at, mzt, at.AddDate(1, 0, 0)) {
		t.Error("never no vence")
	}
}
