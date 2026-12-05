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
