// Package config carga y valida la configuración del backend desde
// variables de entorno, con soporte opcional de un archivo .env.
package config

import (
	"encoding/hex"
	"fmt"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config es la configuración fuertemente tipada del backend.
type Config struct {
	// DatabaseURL es el DSN de PostgreSQL
	// (ej. postgres://user:pass@localhost:5432/junkbox_db?sslmode=disable).
	DatabaseURL string
	// JWTSecret es la clave HMAC-SHA256 para firmar los Access Tokens.
	// Debe tener al menos 32 caracteres.
	JWTSecret string
	// AccessTTL es la vigencia del Access Token (default 15 minutos).
	AccessTTL time.Duration
	// RefreshTTL es la vigencia del Refresh Token (default 7 días).
	RefreshTTL time.Duration
	// HTTPAddr es la dirección de escucha del servidor HTTP: HTTP_ADDR; si
	// no está, ":" + PORT (DEPLOY-01, Heroku); si tampoco, :8080.
	HTTPAddr string
	// HTTPAddrSource dice de dónde salió HTTPAddr ("HTTP_ADDR", "PORT" o
	// "default"), para el log de arranque.
	HTTPAddrSource string
	// SpotifyClientID / SpotifyClientSecret son las credenciales del flujo
	// Client Credentials. Opcionales: sin ellas la búsqueda es solo local.
	SpotifyClientID     string
	SpotifyClientSecret string
	// SpotifyLink* configuran la vinculación de la cuenta de Spotify del
	// usuario (SPOT-01, Authorization Code con PKCE) con una app de Spotify
	// aparte de la de Client Credentials. Opcionales, pero van las cuatro
	// juntas: sin ellas las rutas /spotify/* responden 503.
	SpotifyLinkClientID     string
	SpotifyLinkClientSecret string
	// SpotifyLinkRedirectURI es la URL pública de GET /api/v1/spotify/callback,
	// registrada tal cual en el panel de Spotify.
	SpotifyLinkRedirectURI string
	// SpotifyTokenKeys son las claves AES-256 que cifran los tokens de
	// Spotify guardados. La primera cifra; todas descifran (rotación).
	SpotifyTokenKeys []EncryptionKey
	// FreqBlogAPIKey es la clave de FreqBlog para obtener audio features.
	// Opcional: sin ella no arranca el worker de embeddings.
	FreqBlogAPIKey string

	// DeezerEnabled activa la vista previa de 30 s desde Deezer (PLAY-01,
	// default true; la API es pública y no requiere credenciales).
	DeezerEnabled bool
	// DeezerAPIURL es la URL base de la API de Deezer (default
	// https://api.deezer.com).
	DeezerAPIURL string
	// PreviewIPLimit son las peticiones por minuto y por IP que admite
	// GET /music/tracks/{id}/preview (default 60; 0 no limita).
	PreviewIPLimit int
	// SearchFallbackThreshold es el puntaje mínimo del mejor resultado
	// local para no consultar Spotify, en (0, 1] (default 0.8).
	SearchFallbackThreshold float64
	// SearchEnrichBudget es cuánto espera la búsqueda a Spotify para
	// completar imágenes de artistas y portadas que faltan (default 2s). Lo
	// que no termina a tiempo lo completa un worker en segundo plano.
	SearchEnrichBudget time.Duration
	// CORSAllowedOrigins son los orígenes (esquema://host[:puerto]) del
	// frontend que pueden llamar a la API desde el navegador
	// (default http://localhost:5173).
	CORSAllowedOrigins []string
	// TrustedProxies son los proxies (CIDR o IP sueltas, separados por
	// comas) de los que se acepta X-Forwarded-For para obtener la IP del
	// cliente, que usa el límite de intentos de login (AUTH-07). Vacía
	// (default) = siempre la IP de la conexión.
	TrustedProxies []netip.Prefix
	// TrustedProxyHops es cuántos proxies hay delante cuando sus IP no se
	// conocen (DEPLOY-02; en Heroku, 1): la IP del cliente es esa entrada de
	// X-Forwarded-For contando desde la derecha. 0 (default) = desactivado.
	// Excluyente con TrustedProxies.
	TrustedProxyHops int
	// TermsVersion es la versión vigente de los Términos de Servicio y la
	// Política de Privacidad; se guarda como aceptada en cada registro
	// (default "2026-11-12"). Actualizarla al publicar documentos nuevos.
	TermsVersion string
	// FeedDefaultTimezone es la zona IANA con la que el feed "Para ti"
	// agrupa las reseñas por día si el cliente no envía tz
	// (default America/Mazatlan).
	FeedDefaultTimezone string
	// SuggestionsRefreshInterval es cada cuánto el worker recalcula las
	// sugerencias de usuarios (default 1h).
	SuggestionsRefreshInterval time.Duration
	// UsernameChangeCooldown es el tiempo mínimo entre dos cambios de
	// username (USER-01, default 720h = 30 días); 0 lo desactiva.
	UsernameChangeCooldown time.Duration

	// FrontendURL es el origen del frontend al que apuntan los enlaces de
	// los correos (default: el primer origen de CORS_ALLOWED_ORIGINS).
	FrontendURL string
	// PublicBaseURL es el origen público del backend (USER-06): con él se
	// arman las URL absolutas de las fotos subidas. Vacía = la subida de
	// fotos responde 503.
	PublicBaseURL string
	// PasswordResetTTL es la vigencia del enlace de recuperación (default 30m).
	PasswordResetTTL time.Duration
	// EmailVerificationTTL es la vigencia del enlace de verificación (default 24h).
	EmailVerificationTTL time.Duration
	// MailDriver elige cómo se envían los correos: "log" (los escribe en la
	// consola; default) o "smtp".
	MailDriver string
	// MailFrom es el remitente, p. ej. "JunkBox <no-reply@tu-dominio>".
	// Obligatorio con MAIL_DRIVER=smtp.
	MailFrom string
	// SMTP* configuran el driver smtp (Resend: smtp.resend.com, 587,
	// usuario "resend", contraseña = API key; Mailpit: localhost, 1025,
	// sin usuario, SMTP_TLS=none).
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	// SMTPTLS es "starttls" (default), "tls" (implícito, 465) o "none".
	SMTPTLS string
}

// EncryptionKey es una clave de cifrado con su identificador, que se guarda
// junto a cada valor cifrado para saber con qué clave descifrarlo.
type EncryptionKey struct {
	ID  string
	Key []byte
}

// Drivers de correo admitidos en MAIL_DRIVER.
const (
	MailDriverLog  = "log"
	MailDriverSMTP = "smtp"
)

// SpotifyEnabled indica si hay credenciales de Spotify.
func (c *Config) SpotifyEnabled() bool {
	return c.SpotifyClientID != "" && c.SpotifyClientSecret != ""
}

// SpotifyLinkEnabled indica si la vinculación de cuentas de Spotify
// (SPOT-01) está configurada.
func (c *Config) SpotifyLinkEnabled() bool {
	return c.SpotifyLinkClientID != ""
}

// Load lee la configuración del entorno. Si envFile no está vacío, carga
// ese archivo .env primero (sin pisar variables ya presentes en el
// entorno, que tienen prioridad). Luego valida los valores requeridos.
func Load(envFile string) (*Config, error) {
	if envFile != "" {
		if err := godotenv.Load(envFile); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("config: cargar %s: %w", envFile, err)
		}
	}

	cfg := &Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),

		SpotifyClientID:     os.Getenv("SPOTIFY_CLIENT_ID"),
		SpotifyClientSecret: os.Getenv("SPOTIFY_CLIENT_SECRET"),
		FreqBlogAPIKey:      os.Getenv("FREQBLOG_API_KEY"),
		DeezerAPIURL:        strings.TrimRight(strings.TrimSpace(envOr("DEEZER_API_URL", "https://api.deezer.com")), "/"),

		SpotifyLinkClientID:     os.Getenv("SPOTIFY_LINK_CLIENT_ID"),
		SpotifyLinkClientSecret: os.Getenv("SPOTIFY_LINK_CLIENT_SECRET"),
		SpotifyLinkRedirectURI:  os.Getenv("SPOTIFY_LINK_REDIRECT_URI"),

		CORSAllowedOrigins:  listOr("CORS_ALLOWED_ORIGINS", []string{"http://localhost:5173"}),
		TermsVersion:        strings.TrimSpace(envOr("TERMS_VERSION", "2026-11-12")),
		FeedDefaultTimezone: strings.TrimSpace(envOr("FEED_DEFAULT_TIMEZONE", "America/Mazatlan")),

		FrontendURL:   os.Getenv("FRONTEND_URL"),
		PublicBaseURL: strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/"),
		MailDriver:    envOr("MAIL_DRIVER", MailDriverLog),
		MailFrom:      os.Getenv("MAIL_FROM"),
		SMTPHost:      os.Getenv("SMTP_HOST"),
		SMTPUsername:  os.Getenv("SMTP_USERNAME"),
		SMTPPassword:  os.Getenv("SMTP_PASSWORD"),
		SMTPTLS:       envOr("SMTP_TLS", "starttls"),
	}
	if cfg.FrontendURL == "" && len(cfg.CORSAllowedOrigins) > 0 {
		cfg.FrontendURL = cfg.CORSAllowedOrigins[0]
	}

	accessTTL, err := durationOr("ACCESS_TOKEN_TTL", 15*time.Minute)
	if err != nil {
		return nil, err
	}
	cfg.AccessTTL = accessTTL

	refreshTTL, err := durationOr("REFRESH_TOKEN_TTL", 168*time.Hour)
	if err != nil {
		return nil, err
	}
	cfg.RefreshTTL = refreshTTL

	threshold, err := floatOr("SEARCH_FALLBACK_THRESHOLD", 0.8)
	if err != nil {
		return nil, err
	}
	cfg.SearchFallbackThreshold = threshold

	suggestionsInterval, err := durationOr("SUGGESTIONS_REFRESH_INTERVAL", time.Hour)
	if err != nil {
		return nil, err
	}
	cfg.SuggestionsRefreshInterval = suggestionsInterval

	usernameCooldown, err := durationOr("USERNAME_CHANGE_COOLDOWN", 720*time.Hour)
	if err != nil {
		return nil, err
	}
	cfg.UsernameChangeCooldown = usernameCooldown

	enrichBudget, err := durationOr("SEARCH_ENRICH_BUDGET", 2*time.Second)
	if err != nil {
		return nil, err
	}
	cfg.SearchEnrichBudget = enrichBudget

	resetTTL, err := durationOr("PASSWORD_RESET_TTL", 30*time.Minute)
	if err != nil {
		return nil, err
	}
	cfg.PasswordResetTTL = resetTTL

	verifyTTL, err := durationOr("EMAIL_VERIFICATION_TTL", 24*time.Hour)
	if err != nil {
		return nil, err
	}
	cfg.EmailVerificationTTL = verifyTTL

	tokenKeys, err := parseEncryptionKeys("SPOTIFY_TOKEN_KEYS")
	if err != nil {
		return nil, err
	}
	cfg.SpotifyTokenKeys = tokenKeys

	httpAddr, httpAddrSource, err := resolveHTTPAddr()
	if err != nil {
		return nil, err
	}
	cfg.HTTPAddr, cfg.HTTPAddrSource = httpAddr, httpAddrSource

	trustedProxies, err := parseTrustedProxies("TRUSTED_PROXIES")
	if err != nil {
		return nil, err
	}
	cfg.TrustedProxies = trustedProxies

	trustedProxyHops, err := intOr("TRUSTED_PROXY_HOPS", 0)
	if err != nil {
		return nil, err
	}
	if trustedProxyHops < 0 {
		return nil, fmt.Errorf("config: TRUSTED_PROXY_HOPS no puede ser negativo (%d)", trustedProxyHops)
	}
	if trustedProxyHops > 0 && len(trustedProxies) > 0 {
		return nil, fmt.Errorf("config: TRUSTED_PROXIES y TRUSTED_PROXY_HOPS son excluyentes: define solo una")
	}
	cfg.TrustedProxyHops = trustedProxyHops

	deezerEnabled, err := boolOr("DEEZER_ENABLED", true)
	if err != nil {
		return nil, err
	}
	cfg.DeezerEnabled = deezerEnabled

	previewIPLimit, err := intOr("PREVIEW_IP_LIMIT", 60)
	if err != nil {
		return nil, err
	}
	if previewIPLimit < 0 {
		return nil, fmt.Errorf("config: PREVIEW_IP_LIMIT no puede ser negativo (%d)", previewIPLimit)
	}
	cfg.PreviewIPLimit = previewIPLimit

	smtpPort, err := intOr("SMTP_PORT", 587)
	if err != nil {
		return nil, err
	}
	cfg.SMTPPort = smtpPort

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("config: DATABASE_URL es requerida")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("config: JWT_SECRET es requerido y debe tener al menos 32 caracteres (actual: %d)", len(c.JWTSecret))
	}
	if c.AccessTTL <= 0 {
		return fmt.Errorf("config: ACCESS_TOKEN_TTL debe ser positivo")
	}
	if c.RefreshTTL <= 0 {
		return fmt.Errorf("config: REFRESH_TOKEN_TTL debe ser positivo")
	}
	if (c.SpotifyClientID == "") != (c.SpotifyClientSecret == "") {
		return fmt.Errorf("config: SPOTIFY_CLIENT_ID y SPOTIFY_CLIENT_SECRET deben definirse juntos")
	}
	if err := c.validateSpotifyLink(); err != nil {
		return err
	}
	if c.SearchFallbackThreshold <= 0 || c.SearchFallbackThreshold > 1 {
		return fmt.Errorf("config: SEARCH_FALLBACK_THRESHOLD debe estar en (0, 1]")
	}
	if c.SearchEnrichBudget <= 0 {
		return fmt.Errorf("config: SEARCH_ENRICH_BUDGET debe ser positivo")
	}
	if c.UsernameChangeCooldown < 0 {
		return fmt.Errorf("config: USERNAME_CHANGE_COOLDOWN no puede ser negativo")
	}
	if c.SuggestionsRefreshInterval < time.Minute {
		return fmt.Errorf("config: SUGGESTIONS_REFRESH_INTERVAL debe ser de al menos 1m")
	}
	// user_consents.version es VARCHAR(50).
	if c.TermsVersion == "" || len(c.TermsVersion) > 50 {
		return fmt.Errorf("config: TERMS_VERSION debe tener entre 1 y 50 caracteres")
	}
	if _, err := time.LoadLocation(c.FeedDefaultTimezone); err != nil || c.FeedDefaultTimezone == "" || c.FeedDefaultTimezone == "Local" {
		return fmt.Errorf("config: FEED_DEFAULT_TIMEZONE debe ser una zona IANA válida (actual: %q)", c.FeedDefaultTimezone)
	}
	// Una lista vacía o un comodín abrirían la API a cualquier origen.
	if len(c.CORSAllowedOrigins) == 0 {
		return fmt.Errorf("config: CORS_ALLOWED_ORIGINS no puede estar vacía")
	}
	for _, origin := range c.CORSAllowedOrigins {
		if !validOrigin(origin) {
			return fmt.Errorf("config: CORS_ALLOWED_ORIGINS contiene un origen inválido (%q): se espera http(s)://host[:puerto], sin ruta ni comodines", origin)
		}
	}
	if c.DeezerEnabled && !validOrigin(c.DeezerAPIURL) {
		return fmt.Errorf("config: DEEZER_API_URL inválida (%q): se espera http(s)://host[:puerto], sin ruta", c.DeezerAPIURL)
	}
	if err := c.validatePublicBaseURL(); err != nil {
		return err
	}
	return c.validateMail()
}

// validateSpotifyLink exige las cuatro variables de SPOT-01 juntas o
// ninguna, y una URI de redirección que Spotify acepte.
func (c *Config) validateSpotifyLink() error {
	set := 0
	for _, present := range []bool{c.SpotifyLinkClientID != "", c.SpotifyLinkClientSecret != "", c.SpotifyLinkRedirectURI != "", len(c.SpotifyTokenKeys) > 0} {
		if present {
			set++
		}
	}
	if set == 0 {
		return nil
	}
	if set != 4 {
		return fmt.Errorf("config: SPOTIFY_LINK_CLIENT_ID, SPOTIFY_LINK_CLIENT_SECRET, SPOTIFY_LINK_REDIRECT_URI y SPOTIFY_TOKEN_KEYS deben definirse juntas")
	}
	if !validRedirectURI(c.SpotifyLinkRedirectURI) {
		return fmt.Errorf("config: SPOTIFY_LINK_REDIRECT_URI inválida (%q): se espera https://host/ruta, o http://127.0.0.1[:puerto]/ruta en local (Spotify no acepta localhost)", c.SpotifyLinkRedirectURI)
	}
	return nil
}

// validRedirectURI acepta una URL https absoluta, o http solo en una
// dirección de loopback (127.0.0.1 o [::1]), como exige Spotify. Spotify
// rechaza "localhost".
func validRedirectURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	host := u.Hostname()
	switch u.Scheme {
	case "https":
		return host != "localhost"
	case "http":
		return host == "127.0.0.1" || host == "::1"
	}
	return false
}

// encryptionKeyID: identificador corto de una clave (se guarda en cada valor).
var encryptionKeyID = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

// parseTrustedProxies lee una lista de CIDR o IP sueltas separadas por
// comas ("10.0.0.0/8,127.0.0.1"). Una IP suelta equivale a /32 o /128.
func parseTrustedProxies(key string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range listOr(key, nil) {
		if p, err := netip.ParsePrefix(item); err == nil {
			out = append(out, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("config: %s contiene un valor inválido (%q): se espera un CIDR (10.0.0.0/8) o una IP", key, item)
		}
		addr = addr.Unmap()
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out, nil
}

// parseEncryptionKeys lee una lista "id:hex,id:hex" de claves AES-256 (32
// bytes en hex, p. ej. de `openssl rand -hex 32`). Vacía devuelve nil.
func parseEncryptionKeys(key string) ([]EncryptionKey, error) {
	var keys []EncryptionKey
	seen := map[string]bool{}
	for _, item := range listOr(key, nil) {
		id, hexKey, ok := strings.Cut(item, ":")
		if !ok || !encryptionKeyID.MatchString(id) {
			return nil, fmt.Errorf("config: %s: cada clave debe tener la forma id:hex, con un id de 1 a 16 letras minúsculas o números (p. ej. v1:<64 hex>)", key)
		}
		if seen[id] {
			return nil, fmt.Errorf("config: %s: el id de clave %q está repetido", key, id)
		}
		raw, err := hex.DecodeString(hexKey)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("config: %s: la clave %q debe ser de 32 bytes en hex (64 caracteres; openssl rand -hex 32)", key, id)
		}
		seen[id] = true
		keys = append(keys, EncryptionKey{ID: id, Key: raw})
	}
	return keys, nil
}

// validatePublicBaseURL comprueba PUBLIC_BASE_URL si está definida.
func (c *Config) validatePublicBaseURL() error {
	if c.PublicBaseURL != "" && !validOrigin(c.PublicBaseURL) {
		return fmt.Errorf("config: PUBLIC_BASE_URL inválida (%q): se espera http(s)://host[:puerto], sin ruta", c.PublicBaseURL)
	}
	return nil
}

// validateMail comprueba la configuración de los correos de cuenta.
func (c *Config) validateMail() error {
	if !validOrigin(c.FrontendURL) {
		return fmt.Errorf("config: FRONTEND_URL inválida (%q): se espera http(s)://host[:puerto], sin ruta", c.FrontendURL)
	}
	if c.PasswordResetTTL <= 0 || c.EmailVerificationTTL <= 0 {
		return fmt.Errorf("config: PASSWORD_RESET_TTL y EMAIL_VERIFICATION_TTL deben ser positivos")
	}
	switch c.MailDriver {
	case MailDriverLog:
		return nil
	case MailDriverSMTP:
	default:
		return fmt.Errorf("config: MAIL_DRIVER debe ser %q o %q (actual: %q)", MailDriverLog, MailDriverSMTP, c.MailDriver)
	}
	if c.MailFrom == "" || c.SMTPHost == "" {
		return fmt.Errorf("config: MAIL_DRIVER=smtp requiere MAIL_FROM y SMTP_HOST")
	}
	if _, err := mail.ParseAddress(c.MailFrom); err != nil {
		return fmt.Errorf("config: MAIL_FROM inválido (%q): %w", c.MailFrom, err)
	}
	if c.SMTPPort <= 0 || c.SMTPPort > 65535 {
		return fmt.Errorf("config: SMTP_PORT inválido (%d)", c.SMTPPort)
	}
	switch c.SMTPTLS {
	case "starttls", "tls", "none":
	default:
		return fmt.Errorf("config: SMTP_TLS debe ser starttls, tls o none (actual: %q)", c.SMTPTLS)
	}
	return nil
}

// validOrigin acepta un origen exacto http(s)://host[:puerto], sin ruta,
// query ni comodines.
func validOrigin(origin string) bool {
	if strings.Contains(origin, "*") {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" &&
		u.Path == "" && u.RawQuery == "" && u.Fragment == "" && u.User == nil
}

// DatabaseURL carga envFile como Load (sin pisar el entorno) y devuelve
// solo DATABASE_URL. La usa "migrate", que no necesita el resto de la
// configuración: así migrar no exige JWT_SECRET ni las demás variables.
func DatabaseURL(envFile string) (string, error) {
	if envFile != "" {
		if err := godotenv.Load(envFile); err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("config: cargar %s: %w", envFile, err)
		}
	}
	v := os.Getenv("DATABASE_URL")
	if v == "" {
		return "", fmt.Errorf("config: DATABASE_URL es requerida")
	}
	return v, nil
}

// resolveHTTPAddr elige la dirección de escucha (DEPLOY-01): HTTP_ADDR tal
// cual si está definida; si no, ":" + PORT, que es como Heroku asigna el
// puerto; si tampoco, :8080. PORT se valida aquí (solo dígitos, 1–65535)
// para no arrancar con un puerto que luego fallaría al escuchar. HTTP_ADDR
// no se valida: si es inválida, falla al abrir el puerto, como siempre.
func resolveHTTPAddr() (addr, source string, err error) {
	if v := os.Getenv("HTTP_ADDR"); v != "" {
		return v, "HTTP_ADDR", nil
	}
	v := os.Getenv("PORT")
	if v == "" {
		return ":8080", "default", nil
	}
	if !portRe.MatchString(v) {
		return "", "", fmt.Errorf("config: PORT inválido (%q): se espera un número de 1 a 65535", v)
	}
	if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 65535 {
		return "", "", fmt.Errorf("config: PORT inválido (%q): se espera un número de 1 a 65535", v)
	}
	return ":" + v, "PORT", nil
}

// portRe acepta solo dígitos: strconv.Atoi aceptaría también "+80".
var portRe = regexp.MustCompile(`^[0-9]{1,5}$`)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// durationOr parsea una duración Go (ej. "15m", "168h") o devuelve el
// fallback si la variable no está definida.
func durationOr(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("config: %s inválida (%q): %w", key, v, err)
	}
	return d, nil
}

// intOr parsea un entero o devuelve el fallback si la variable no está
// definida.
func intOr(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("config: %s inválida (%q): %w", key, v, err)
	}
	return n, nil
}

// boolOr parsea un booleano (true/false, 1/0) o devuelve el fallback si la
// variable no está definida.
func boolOr(key string, fallback bool) (bool, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("config: %s inválida (%q): se espera true o false", key, v)
	}
	return b, nil
}

// floatOr parsea un número decimal o devuelve el fallback si la variable no
// está definida.
func floatOr(key string, fallback float64) (float64, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("config: %s inválida (%q): %w", key, v, err)
	}
	return f, nil
}

// listOr parsea una lista separada por comas (descartando elementos vacíos)
// o devuelve el fallback si la variable no está definida.
func listOr(key string, fallback []string) []string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	var out []string
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
