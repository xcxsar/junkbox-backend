package services

import (
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
	"time"
	"unicode/utf8"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

//go:embed templates/*.txt templates/*.html
var emailTemplatesFS embed.FS

// emailTemplate es un correo con versión en texto plano y HTML. Las
// plantillas HTML se componen con templates/layout.html.
type emailTemplate struct {
	subject string
	text    *texttemplate.Template
	html    *htmltemplate.Template
}

func mustEmailTemplate(name, subject string) emailTemplate {
	return emailTemplate{
		subject: subject,
		text:    texttemplate.Must(texttemplate.ParseFS(emailTemplatesFS, "templates/"+name+".txt")),
		html:    htmltemplate.Must(htmltemplate.ParseFS(emailTemplatesFS, "templates/layout.html", "templates/"+name+".html")),
	}
}

var (
	passwordResetEmail     = mustEmailTemplate("password_reset", "Restablece tu contraseña de JunkBox")
	passwordChangedEmail   = mustEmailTemplate("password_changed", "Tu contraseña de JunkBox se cambió")
	emailVerificationEmail = mustEmailTemplate("email_verification", "Confirma tu correo de JunkBox")
	emailChangeEmail       = mustEmailTemplate("email_change", "Confirma tu nuevo correo de JunkBox")
	emailChangedEmail      = mustEmailTemplate("email_changed", "El correo de tu cuenta de JunkBox cambió")
	accountDeletedEmail    = mustEmailTemplate("account_deleted", "Tu cuenta de JunkBox fue eliminada")
)

// emailData son las variables disponibles en las plantillas.
type emailData struct {
	Subject string
	Name    string
	Link    string
	TTL     string
	// Address es otra dirección que menciona el correo (USER-01: el correo
	// nuevo, enmascarado, en el aviso al anterior).
	Address string
	// SpotifyLinked agrega al aviso de cuenta eliminada (USER-05) cómo
	// quitar el acceso de JunkBox en Spotify, que no permite revocarlo.
	SpotifyLinked bool
}

// render construye el correo para el usuario dado, dirigido a su email.
func (t emailTemplate) render(user sqlc.User, link string, ttl time.Duration) (domain.Email, error) {
	return t.renderTo(user, user.Email, emailData{Link: link, TTL: humanDuration(ttl)})
}

// renderTo construye el correo para el usuario dado, dirigido a la
// dirección to (p. ej. el correo nuevo en un cambio de correo). Subject y
// Name se completan aquí.
func (t emailTemplate) renderTo(user sqlc.User, to string, data emailData) (domain.Email, error) {
	data.Subject, data.Name = t.subject, greetingName(user)
	var text, html bytes.Buffer
	if err := t.text.Execute(&text, data); err != nil {
		return domain.Email{}, fmt.Errorf("correo: plantilla de texto: %w", err)
	}
	if err := t.html.ExecuteTemplate(&html, "layout", data); err != nil {
		return domain.Email{}, fmt.Errorf("correo: plantilla HTML: %w", err)
	}
	return domain.Email{To: to, Subject: t.subject, Text: text.String(), HTML: html.String()}, nil
}

// greetingName usa el nombre visible (obligatorio desde USER-01) y, por si
// acaso, el username.
func greetingName(u sqlc.User) string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.Username
}

// humanDuration expresa una vigencia en español ("30 minutos", "24 horas").
func humanDuration(d time.Duration) string {
	if d >= time.Hour && d%time.Hour == 0 {
		return plural(int(d/time.Hour), "hora", "horas")
	}
	return plural(int(d.Round(time.Minute)/time.Minute), "minuto", "minutos")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// maskEmail oculta la parte local de un correo salvo su primera letra
// ("nuevo@junkbox.mx" → "n****@junkbox.mx"), para mencionarlo en un aviso
// sin exponerlo completo.
func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 1 {
		return email
	}
	first, _ := utf8.DecodeRuneInString(email)
	return string(first) + strings.Repeat("*", max(utf8.RuneCountInString(email[:at])-1, 3)) + email[at:]
}
