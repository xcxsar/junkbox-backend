package dto

import "encoding/json"

// UpdateProfileRequest es el cuerpo de PATCH /api/v1/users/me (USER-01).
// Los campos son json.RawMessage para distinguir un campo ausente (nil, no
// cambia) de uno enviado como null ("null").
type UpdateProfileRequest struct {
	DisplayName json.RawMessage `json:"display_name"`
	Username    json.RawMessage `json:"username"`
	AvatarURL   json.RawMessage `json:"avatar_url"`
}

// ChangeEmailRequest es el cuerpo de POST /api/v1/users/me/email.
type ChangeEmailRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// ConfirmEmailChangeRequest es el cuerpo de POST
// /api/v1/users/me/email/confirm.
type ConfirmEmailChangeRequest struct {
	Token string `json:"token"`
}

// UpdatePreferencesRequest es el cuerpo de PATCH /api/v1/users/me/preferences
// (PREF-01). json.RawMessage distingue un campo ausente (no cambia) de uno
// enviado como null (400).
type UpdatePreferencesRequest struct {
	RecommendationFrequency json.RawMessage `json:"recommendation_frequency"`
}

// SpotifyLinkResponse es la respuesta de GET /api/v1/spotify/link (SPOT-01).
type SpotifyLinkResponse struct {
	AuthorizeURL string `json:"authorize_url"`
}
