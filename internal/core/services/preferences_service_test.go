package services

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

// fakePreferencesStore imita user_preferences: sin fila, GetUserPreferences
// devuelve sql.ErrNoRows; el upsert aplica solo lo enviado.
type fakePreferencesStore struct {
	rows    map[uuid.UUID]sqlc.UserPreference
	upserts int
}

func (f *fakePreferencesStore) GetUserPreferences(_ context.Context, userID uuid.UUID) (sqlc.UserPreference, error) {
	row, ok := f.rows[userID]
	if !ok {
		return sqlc.UserPreference{}, sql.ErrNoRows
	}
	return row, nil
}

func (f *fakePreferencesStore) UpsertUserPreferences(_ context.Context, arg sqlc.UpsertUserPreferencesParams) (sqlc.UserPreference, error) {
	f.upserts++
	row, ok := f.rows[arg.UserID]
	if !ok {
		row = sqlc.UserPreference{UserID: arg.UserID, RecommendationFrequency: domain.FrequencyWeekly}
	}
	if arg.RecommendationFrequency.Valid {
		row.RecommendationFrequency = arg.RecommendationFrequency.String
	}
	row.UpdatedAt = time.Now()
	f.rows[arg.UserID] = row
	return row, nil
}

func newPreferencesEnv() (*PreferencesService, *fakePreferencesStore) {
	store := &fakePreferencesStore{rows: map[uuid.UUID]sqlc.UserPreference{}}
	return NewPreferencesService(store), store
}

func TestPreferencesPorDefecto(t *testing.T) {
	svc, store := newPreferencesEnv()
	prefs, err := svc.Get(context.Background(), seedUser.ID)
	if err != nil || prefs.RecommendationFrequency != "weekly" {
		t.Fatalf("sin fila debe responder los defaults: %+v, %v", prefs, err)
	}
	if store.upserts != 0 {
		t.Error("GET no debe crear la fila")
	}
}

func TestPreferencesUpdate(t *testing.T) {
	svc, _ := newPreferencesEnv()
	ctx := context.Background()
	for _, freq := range domain.RecommendationFrequencies {
		prefs, err := svc.Update(ctx, seedUser.ID, PreferencesUpdate{RecommendationFrequency: ptr(freq)})
		if err != nil || prefs.RecommendationFrequency != freq {
			t.Fatalf("Update(%s): %+v, %v", freq, prefs, err)
		}
		if got, _ := svc.Get(ctx, seedUser.ID); got.RecommendationFrequency != freq {
			t.Fatalf("Get tras Update(%s) = %+v", freq, got)
		}
	}
}

func TestPreferencesUpdateVacioNoEscribe(t *testing.T) {
	svc, store := newPreferencesEnv()
	ctx := context.Background()
	_, _ = svc.Update(ctx, seedUser.ID, PreferencesUpdate{RecommendationFrequency: ptr("daily")})
	prefs, err := svc.Update(ctx, seedUser.ID, PreferencesUpdate{})
	if err != nil || prefs.RecommendationFrequency != "daily" || store.upserts != 1 {
		t.Fatalf("un PATCH vacío debe devolver lo guardado sin escribir: %+v, %v, %d escrituras", prefs, err, store.upserts)
	}
}

func TestPreferencesUpdateInvalido(t *testing.T) {
	for _, freq := range []string{"", "Weekly", "monthly", "every_3_day"} {
		svc, store := newPreferencesEnv()
		_, err := svc.Update(context.Background(), seedUser.ID, PreferencesUpdate{RecommendationFrequency: ptr(freq)})
		var verr *domain.ValidationError
		if !errors.As(err, &verr) || store.upserts != 0 {
			t.Errorf("%q: esperaba ValidationError sin escribir, obtuve %v", freq, err)
		}
	}
}
