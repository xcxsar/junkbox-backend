package config

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func setRequired(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db")
	t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
}

func TestCORSOriginsDefault(t *testing.T) {
	setRequired(t)
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := []string{"http://localhost:5173"}; !reflect.DeepEqual(cfg.CORSAllowedOrigins, want) {
		t.Errorf("origins = %v, esperaba %v", cfg.CORSAllowedOrigins, want)
	}
}

func TestCORSOriginsLista(t *testing.T) {
	setRequired(t)
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:5173 , https://junkbox.app,")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := []string{"http://localhost:5173", "https://junkbox.app"}; !reflect.DeepEqual(cfg.CORSAllowedOrigins, want) {
		t.Errorf("origins = %v, esperaba %v", cfg.CORSAllowedOrigins, want)
	}
}

func TestCORSOriginsInvalidos(t *testing.T) {
	for _, v := range []string{"*", "https://*.junkbox.app", "localhost:5173", "http://localhost:5173/", "ftp://x.com", ","} {
		t.Run(v, func(t *testing.T) {
			setRequired(t)
			t.Setenv("CORS_ALLOWED_ORIGINS", v)
			if _, err := Load(""); err == nil {
				t.Fatalf("esperaba error para %q", v)
			}
		})
	}
}

func TestMailDefaults(t *testing.T) {
	setRequired(t)
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://junkbox.app,http://localhost:5173")
	for _, k := range []string{"FRONTEND_URL", "MAIL_DRIVER", "SMTP_PORT", "SMTP_TLS", "PASSWORD_RESET_TTL", "EMAIL_VERIFICATION_TTL"} {
		t.Setenv(k, "")
	}
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.FrontendURL != "https://junkbox.app" {
		t.Errorf("FRONTEND_URL debe caer al primer origen de CORS, obtuve %q", cfg.FrontendURL)
	}
	if cfg.MailDriver != MailDriverLog || cfg.SMTPPort != 587 || cfg.SMTPTLS != "starttls" {
		t.Errorf("defaults de correo inesperados: %+v", cfg)
	}
	if cfg.PasswordResetTTL.Minutes() != 30 || cfg.EmailVerificationTTL.Hours() != 24 {
		t.Errorf("TTL por defecto inesperados: %v / %v", cfg.PasswordResetTTL, cfg.EmailVerificationTTL)
	}
}

func TestMailSMTPValido(t *testing.T) {
	setRequired(t)
	t.Setenv("MAIL_DRIVER", "smtp")
	t.Setenv("MAIL_FROM", "JunkBox <no-reply@junkbox.app>")
	t.Setenv("SMTP_HOST", "smtp.resend.com")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_TLS", "starttls")
	if _, err := Load(""); err != nil {
		t.Fatalf("Load: %v", err)
	}
}

func TestMailInvalido(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"driver desconocido": {"MAIL_DRIVER": "sendgrid"},
		"smtp sin remitente": {"MAIL_DRIVER": "smtp", "SMTP_HOST": "smtp.resend.com", "MAIL_FROM": ""},
		"smtp sin host":      {"MAIL_DRIVER": "smtp", "MAIL_FROM": "a@b.co", "SMTP_HOST": ""},
		"remitente inválido": {"MAIL_DRIVER": "smtp", "MAIL_FROM": "no es correo", "SMTP_HOST": "h"},
		"puerto inválido":    {"MAIL_DRIVER": "smtp", "MAIL_FROM": "a@b.co", "SMTP_HOST": "h", "SMTP_PORT": "70000"},
		"tls inválido":       {"MAIL_DRIVER": "smtp", "MAIL_FROM": "a@b.co", "SMTP_HOST": "h", "SMTP_TLS": "ssl"},
		"frontend con ruta":  {"FRONTEND_URL": "http://localhost:5173/app"},
		"ttl negativo":       {"PASSWORD_RESET_TTL": "-1m"},
	} {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			for k, v := range env {
				t.Setenv(k, v)
			}
			if _, err := Load(""); err == nil {
				t.Fatal("esperaba error")
			}
		})
	}
}

func TestTermsVersion(t *testing.T) {
	setRequired(t)
	t.Setenv("TERMS_VERSION", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.TermsVersion != "2026-11-12" {
		t.Errorf("TERMS_VERSION default = %q", cfg.TermsVersion)
	}

	t.Setenv("TERMS_VERSION", " 2027-01-01 ")
	if cfg, err = Load(""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.TermsVersion != "2027-01-01" {
		t.Errorf("TERMS_VERSION = %q, esperaba 2027-01-01", cfg.TermsVersion)
	}

	for _, v := range []string{"   ", strings.Repeat("v", 51)} {
		t.Setenv("TERMS_VERSION", v)
		if _, err := Load(""); err == nil {
			t.Errorf("esperaba error para TERMS_VERSION=%q", v)
		}
	}
}

func TestFeedDefaultTimezone(t *testing.T) {
	setRequired(t)
	t.Setenv("FEED_DEFAULT_TIMEZONE", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.FeedDefaultTimezone != "America/Mazatlan" {
		t.Errorf("FEED_DEFAULT_TIMEZONE default = %q", cfg.FeedDefaultTimezone)
	}

	t.Setenv("FEED_DEFAULT_TIMEZONE", "America/Mexico_City")
	if cfg, err = Load(""); err != nil || cfg.FeedDefaultTimezone != "America/Mexico_City" {
		t.Errorf("FEED_DEFAULT_TIMEZONE = %q (%v)", cfg.FeedDefaultTimezone, err)
	}

	for _, v := range []string{"   ", "Mars/Base", "Local"} {
		t.Setenv("FEED_DEFAULT_TIMEZONE", v)
		if _, err := Load(""); err == nil {
			t.Errorf("esperaba error para FEED_DEFAULT_TIMEZONE=%q", v)
		}
	}
}

func TestSuggestionsRefreshInterval(t *testing.T) {
	setRequired(t)
	t.Setenv("SUGGESTIONS_REFRESH_INTERVAL", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SuggestionsRefreshInterval != time.Hour {
		t.Errorf("SUGGESTIONS_REFRESH_INTERVAL default = %s", cfg.SuggestionsRefreshInterval)
	}
	for _, v := range []string{"30s", "-1h", "nada"} {
		t.Setenv("SUGGESTIONS_REFRESH_INTERVAL", v)
		if _, err := Load(""); err == nil {
			t.Errorf("esperaba error para SUGGESTIONS_REFRESH_INTERVAL=%q", v)
		}
	}
}

func TestUsernameChangeCooldown(t *testing.T) {
	setRequired(t)
	t.Setenv("USERNAME_CHANGE_COOLDOWN", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.UsernameChangeCooldown != 30*24*time.Hour {
		t.Errorf("USERNAME_CHANGE_COOLDOWN default = %s", cfg.UsernameChangeCooldown)
	}
	t.Setenv("USERNAME_CHANGE_COOLDOWN", "0")
	if cfg, err := Load(""); err != nil || cfg.UsernameChangeCooldown != 0 {
		t.Errorf("USERNAME_CHANGE_COOLDOWN=0 debe desactivar el límite: %v, %v", cfg, err)
	}
	for _, v := range []string{"-1h", "nada"} {
		t.Setenv("USERNAME_CHANGE_COOLDOWN", v)
		if _, err := Load(""); err == nil {
			t.Errorf("esperaba error para USERNAME_CHANGE_COOLDOWN=%q", v)
		}
	}
}

// SPOT-01: las cuatro variables de la vinculación van juntas o ninguna.
func setSpotifyLink(t *testing.T) {
	t.Setenv("SPOTIFY_LINK_CLIENT_ID", "link-id")
	t.Setenv("SPOTIFY_LINK_CLIENT_SECRET", "link-secret")
	t.Setenv("SPOTIFY_LINK_REDIRECT_URI", "http://127.0.0.1:8080/api/v1/spotify/callback")
	t.Setenv("SPOTIFY_TOKEN_KEYS", "v2:"+strings.Repeat("ab", 32)+", v1:"+strings.Repeat("01", 32))
}

func TestSpotifyLinkDesactivadaPorDefecto(t *testing.T) {
	setRequired(t)
	for _, k := range []string{"SPOTIFY_LINK_CLIENT_ID", "SPOTIFY_LINK_CLIENT_SECRET", "SPOTIFY_LINK_REDIRECT_URI", "SPOTIFY_TOKEN_KEYS"} {
		t.Setenv(k, "")
	}
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.SpotifyLinkEnabled() {
		t.Error("sin variables la vinculación debe quedar desactivada")
	}
}

func TestSpotifyLinkCompleta(t *testing.T) {
	setRequired(t)
	setSpotifyLink(t)
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.SpotifyLinkEnabled() || len(cfg.SpotifyTokenKeys) != 2 {
		t.Fatalf("config: %+v", cfg)
	}
	if k := cfg.SpotifyTokenKeys[0]; k.ID != "v2" || len(k.Key) != 32 || k.Key[0] != 0xab {
		t.Errorf("la primera clave (la que cifra) debe ser v2: %+v", k)
	}
	for _, uri := range []string{"https://api.junkbox.app/api/v1/spotify/callback", "http://[::1]:8080/cb"} {
		t.Setenv("SPOTIFY_LINK_REDIRECT_URI", uri)
		if _, err := Load(""); err != nil {
			t.Errorf("%s debe aceptarse: %v", uri, err)
		}
	}
}

func TestSpotifyLinkIncompletaOInvalida(t *testing.T) {
	cases := map[string][2]string{
		"sin secreto":          {"SPOTIFY_LINK_CLIENT_SECRET", ""},
		"sin claves":           {"SPOTIFY_TOKEN_KEYS", ""},
		"sin redirect":         {"SPOTIFY_LINK_REDIRECT_URI", ""},
		"redirect localhost":   {"SPOTIFY_LINK_REDIRECT_URI", "http://localhost:8080/cb"},
		"redirect http":        {"SPOTIFY_LINK_REDIRECT_URI", "http://api.junkbox.app/cb"},
		"redirect relativa":    {"SPOTIFY_LINK_REDIRECT_URI", "/api/v1/spotify/callback"},
		"clave corta":          {"SPOTIFY_TOKEN_KEYS", "v1:" + strings.Repeat("ab", 16)},
		"clave sin id":         {"SPOTIFY_TOKEN_KEYS", strings.Repeat("ab", 32)},
		"clave no hex":         {"SPOTIFY_TOKEN_KEYS", "v1:" + strings.Repeat("zz", 32)},
		"id de clave repetido": {"SPOTIFY_TOKEN_KEYS", "v1:" + strings.Repeat("ab", 32) + ",v1:" + strings.Repeat("cd", 32)},
		"id de clave inválido": {"SPOTIFY_TOKEN_KEYS", "V:1:" + strings.Repeat("ab", 32)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			setSpotifyLink(t)
			t.Setenv(c[0], c[1])
			if _, err := Load(""); err == nil {
				t.Fatalf("esperaba error con %s=%q", c[0], c[1])
			}
		})
	}
}

// AUTH-07: TRUSTED_PROXIES admite CIDR e IP sueltas; vacía = ninguno.
func TestTrustedProxies(t *testing.T) {
	setRequired(t)
	t.Setenv("TRUSTED_PROXIES", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Errorf("default = %v, esperaba vacía", cfg.TrustedProxies)
	}

	t.Setenv("TRUSTED_PROXIES", " 10.0.0.1/8 , 127.0.0.1, ::1 ,::ffff:172.17.0.1")
	if cfg, err = Load(""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	var got []string
	for _, p := range cfg.TrustedProxies {
		got = append(got, p.String())
	}
	if want := []string{"10.0.0.0/8", "127.0.0.1/32", "::1/128", "172.17.0.1/32"}; !reflect.DeepEqual(got, want) {
		t.Errorf("TRUSTED_PROXIES = %v, esperaba %v", got, want)
	}

	for _, v := range []string{"localhost", "10.0.0.0/33", "*"} {
		t.Setenv("TRUSTED_PROXIES", v)
		if _, err := Load(""); err == nil {
			t.Errorf("esperaba error para TRUSTED_PROXIES=%q", v)
		}
	}
}

// DEPLOY-02: TRUSTED_PROXY_HOPS es opcional (0), no negativo y excluyente
// con TRUSTED_PROXIES.
func TestTrustedProxyHops(t *testing.T) {
	setRequired(t)
	t.Setenv("TRUSTED_PROXIES", "")
	t.Setenv("TRUSTED_PROXY_HOPS", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.TrustedProxyHops != 0 {
		t.Errorf("default = %d, esperaba 0", cfg.TrustedProxyHops)
	}

	t.Setenv("TRUSTED_PROXY_HOPS", "1")
	if cfg, err = Load(""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.TrustedProxyHops != 1 {
		t.Errorf("TRUSTED_PROXY_HOPS = %d, esperaba 1", cfg.TrustedProxyHops)
	}

	for _, v := range []string{"-1", "uno", "1.5"} {
		t.Setenv("TRUSTED_PROXY_HOPS", v)
		if _, err := Load(""); err == nil {
			t.Errorf("esperaba error para TRUSTED_PROXY_HOPS=%q", v)
		}
	}

	t.Setenv("TRUSTED_PROXY_HOPS", "1")
	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8")
	if _, err := Load(""); err == nil {
		t.Error("esperaba error con TRUSTED_PROXIES y TRUSTED_PROXY_HOPS a la vez")
	}
}

// DEPLOY-01: HTTP_ADDR gana; si no está, ":" + PORT (Heroku); si tampoco,
// :8080. PORT inválido impide arrancar.
func TestHTTPAddr(t *testing.T) {
	cases := []struct {
		name, httpAddr, port, wantAddr, wantSource string
	}{
		{"ninguna", "", "", ":8080", "default"},
		{"solo HTTP_ADDR", "127.0.0.1:9000", "", "127.0.0.1:9000", "HTTP_ADDR"},
		{"solo PORT", "", "41234", ":41234", "PORT"},
		{"HTTP_ADDR gana a PORT", ":9000", "41234", ":9000", "HTTP_ADDR"},
		{"PORT en los límites (1)", "", "1", ":1", "PORT"},
		{"PORT en los límites (65535)", "", "65535", ":65535", "PORT"},
		{"HTTP_ADDR no se valida", "basura", "41234", "basura", "HTTP_ADDR"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("HTTP_ADDR", c.httpAddr)
			t.Setenv("PORT", c.port)
			cfg, err := Load("")
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.HTTPAddr != c.wantAddr || cfg.HTTPAddrSource != c.wantSource {
				t.Errorf("HTTPAddr = %q (%s), esperaba %q (%s)", cfg.HTTPAddr, cfg.HTTPAddrSource, c.wantAddr, c.wantSource)
			}
		})
	}

	for _, v := range []string{"0", "65536", "99999", "abc", "+80", "-1", " 80", "80 ", "8080a", "123456"} {
		t.Run("PORT inválido "+v, func(t *testing.T) {
			setRequired(t)
			t.Setenv("HTTP_ADDR", "")
			t.Setenv("PORT", v)
			_, err := Load("")
			if err == nil || !strings.Contains(err.Error(), "PORT inválido") {
				t.Errorf("PORT=%q: err = %v, esperaba \"PORT inválido\"", v, err)
			}
		})
	}
}

// USER-06: PUBLIC_BASE_URL es opcional; se le quita la "/" final y debe ser
// un origen http(s) sin ruta.
func TestPublicBaseURL(t *testing.T) {
	setRequired(t)
	t.Setenv("PUBLIC_BASE_URL", "")
	if cfg, err := Load(""); err != nil || cfg.PublicBaseURL != "" {
		t.Fatalf("vacía: %q, %v", cfg.PublicBaseURL, err)
	}
	t.Setenv("PUBLIC_BASE_URL", " https://junkbox-api.onrender.com/ ")
	if cfg, err := Load(""); err != nil || cfg.PublicBaseURL != "https://junkbox-api.onrender.com" {
		t.Fatalf("con barra final: %q, %v", cfg.PublicBaseURL, err)
	}
	for _, bad := range []string{"junkbox-api.onrender.com", "https://x.mx/api", "ftp://x.mx"} {
		t.Setenv("PUBLIC_BASE_URL", bad)
		if _, err := Load(""); err == nil {
			t.Errorf("%q: esperaba error", bad)
		}
	}
}

func TestDeezerDefaults(t *testing.T) {
	setRequired(t)
	for _, k := range []string{"DEEZER_ENABLED", "DEEZER_API_URL", "PREVIEW_IP_LIMIT"} {
		t.Setenv(k, "")
	}
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.DeezerEnabled || cfg.DeezerAPIURL != "https://api.deezer.com" || cfg.PreviewIPLimit != 60 {
		t.Errorf("defaults = %v, %q, %d", cfg.DeezerEnabled, cfg.DeezerAPIURL, cfg.PreviewIPLimit)
	}
}

func TestDeezerInvalidos(t *testing.T) {
	for k, v := range map[string]string{"DEEZER_ENABLED": "quizá", "DEEZER_API_URL": "api.deezer.com", "PREVIEW_IP_LIMIT": "-1"} {
		t.Run(k, func(t *testing.T) {
			setRequired(t)
			t.Setenv(k, v)
			if _, err := Load(""); err == nil {
				t.Fatalf("esperaba error con %s=%q", k, v)
			}
		})
	}
}

func TestDeezerDesactivadoIgnoraURL(t *testing.T) {
	setRequired(t)
	t.Setenv("DEEZER_ENABLED", "false")
	t.Setenv("DEEZER_API_URL", "no-es-url")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DeezerEnabled {
		t.Error("DEEZER_ENABLED=false debía desactivarlo")
	}
}
