package domain

// Frecuencias de recomendaciones (PREF-01). Deciden cada cuánto se renuevan
// "Hecho para tus oídos" y las sugerencias de usuarios (PREF-02, ver
// services/refresh_schedule.go).
const (
	FrequencyWeekly     = "weekly"
	FrequencyEvery3Days = "every_3_days"
	FrequencyDaily      = "daily"
	FrequencyNever      = "never"
)

// RecommendationFrequencies son los valores admitidos, en el orden de la
// pantalla de Configuración. Deben coincidir con el CHECK de
// user_preferences.recommendation_frequency.
var RecommendationFrequencies = []string{FrequencyWeekly, FrequencyEvery3Days, FrequencyDaily, FrequencyNever}

// UserPreferences es la respuesta de GET/PATCH /users/me/preferences.
type UserPreferences struct {
	RecommendationFrequency string `json:"recommendation_frequency"`
}

// DefaultUserPreferences son las preferencias de quien nunca las guardó
// (iguales a los DEFAULT de la tabla).
var DefaultUserPreferences = UserPreferences{RecommendationFrequency: FrequencyWeekly}
