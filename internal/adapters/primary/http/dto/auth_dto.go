// Package dto define los Data Transfer Objects de la API REST.
package dto

import "github.com/xcxsar/junkbox-backend/internal/core/domain"

// RegisterRequest es el cuerpo de POST /api/v1/auth/register.
type RegisterRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	// DisplayName es obligatorio (USER-01): vacío o ausente responde 400.
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	// TermsAccepted es obligatorio: false o ausente responde 400.
	TermsAccepted bool `json:"terms_accepted"`
}

// LoginRequest es el cuerpo de POST /api/v1/auth/login. Identifier admite
// email o username.
type LoginRequest struct {
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
}

// RefreshRequest es el cuerpo de POST /api/v1/auth/refresh.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// LogoutRequest es el cuerpo de POST /api/v1/auth/logout.
type LogoutRequest struct {
	RefreshToken string `json:"refresh_token"`
	// AllSessions cierra todas las sesiones del usuario, no solo la actual.
	AllSessions bool `json:"all_sessions,omitempty"`
}

// ChangePasswordRequest es el cuerpo de POST /api/v1/auth/password/change
// (USER-02).
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// DeleteAccountRequest es el cuerpo de DELETE /api/v1/users/me (USER-05).
type DeleteAccountRequest struct {
	Password string `json:"password"`
}

// PasswordChangedResponse es la respuesta de POST /auth/password/change: el
// mensaje y el par de tokens nuevo (las sesiones anteriores quedan
// cerradas).
type PasswordChangedResponse struct {
	Message string `json:"message"`
	domain.TokenPair
}

// ForgotPasswordRequest es el cuerpo de POST /api/v1/auth/password/forgot.
type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

// ResetPasswordRequest es el cuerpo de POST /api/v1/auth/password/reset.
type ResetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// VerifyEmailRequest es el cuerpo de POST /api/v1/auth/email/verify.
type VerifyEmailRequest struct {
	Token string `json:"token"`
}

// MessageResponse es la respuesta de los endpoints que solo confirman una
// acción.
type MessageResponse struct {
	Message string `json:"message"`
}

// AuthResponse es la respuesta de register y login.
type AuthResponse struct {
	AccessToken  string              `json:"access_token"`
	RefreshToken string              `json:"refresh_token"`
	ExpiresIn    int64               `json:"expires_in"`
	User         *domain.UserProfile `json:"user"`
}

// ErrorResponse es el cuerpo estándar de error.
type ErrorResponse struct {
	Error string `json:"error"`
}

// ReviewConflictResponse es el 409 de POST /reviews cuando el usuario ya
// reseñó el objetivo (REV-02): trae el id de la reseña existente.
type ReviewConflictResponse struct {
	Error    string `json:"error"`
	ReviewID string `json:"review_id"`
}
