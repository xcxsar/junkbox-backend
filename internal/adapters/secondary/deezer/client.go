// Package deezer implementa ports.PreviewProvider sobre la API pública de
// Deezer (sin credenciales), para la vista previa de 30 s (PLAY-01):
// GET /track/isrc:{isrc} y GET /track/{id}, campo preview.
//
// Deezer responde HTTP 200 también a los errores, con
// {"error": {"type", "message", "code"}}; el código 800 ("no data") es
// "no encontrada". El enlace preview lleva una firma con su caducidad
// (hdnea=exp=<unix>~acl=...~hmac=...), hoy de unos 15 minutos.
package deezer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
)

const (
	// DefaultBaseURL es la API pública de Deezer.
	DefaultBaseURL = "https://api.deezer.com"
	// Deezer admite 50 peticiones cada 5 s por IP; se deja margen.
	defaultBurst    = 40
	defaultInterval = 5 * time.Second / defaultBurst
	// Códigos de error de Deezer.
	codeQuotaExceeded = 4
	codeServiceBusy   = 700
	codeDataNotFound  = 800
	// quotaRetryAfter es la espera sugerida cuando Deezer limita la cuota
	// (no envía Retry-After): su ventana es de 5 s.
	quotaRetryAfter = 5 * time.Second
)

// Config configura el cliente. Todos los campos son opcionales.
type Config struct {
	BaseURL    string
	HTTPClient *http.Client
	// Limiter limita las peticiones salientes; nil usa 40 cada 5 s.
	Limiter *rate.Limiter
}

// Client es un cliente de Deezer seguro para uso concurrente.
type Client struct {
	baseURL string
	http    *http.Client
	limiter *rate.Limiter
}

// New crea el cliente.
func New(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		// Quien espera es un reproductor: mejor fallar rápido.
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	limiter := cfg.Limiter
	if limiter == nil {
		limiter = rate.NewLimiter(rate.Every(defaultInterval), defaultBurst)
	}
	return &Client{baseURL: strings.TrimRight(cfg.BaseURL, "/"), http: httpClient, limiter: limiter}
}

// APIError es una respuesta de error temporal de Deezer (HTTP distinto de
// 200, o un error en el cuerpo que no es "no encontrada").
type APIError struct {
	Status  int
	Code    int
	Message string
	retry   time.Duration
}

func (e *APIError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("deezer: error %d: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("deezer: HTTP %d", e.Status)
}

// RetryAfter es la espera sugerida (0 si no aplica).
func (e *APIError) RetryAfter() time.Duration { return e.retry }

// PreviewByISRC busca la canción por ISRC.
func (c *Client) PreviewByISRC(ctx context.Context, isrc string) (domain.Preview, error) {
	return c.preview(ctx, "/track/isrc:"+url.PathEscape(isrc))
}

// PreviewByID pide la canción por su id de Deezer (renueva el enlace).
func (c *Client) PreviewByID(ctx context.Context, deezerID int64) (domain.Preview, error) {
	return c.preview(ctx, "/track/"+strconv.FormatInt(deezerID, 10))
}

type trackResponse struct {
	ID      int64  `json:"id"`
	Preview string `json:"preview"`
	Error   *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"error"`
}

func (c *Client) preview(ctx context.Context, path string) (domain.Preview, error) {
	if err := c.limiter.Wait(ctx); err != nil {
		return domain.Preview{}, fmt.Errorf("deezer: esperar turno: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return domain.Preview{}, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return domain.Preview{}, fmt.Errorf("deezer: %w", err)
	}
	defer resp.Body.Close()
	// La respuesta incluye available_countries: unos KB.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return domain.Preview{}, fmt.Errorf("deezer: leer respuesta: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		apiErr := &APIError{Status: resp.StatusCode}
		if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
			apiErr.retry = time.Duration(secs) * time.Second
		}
		return domain.Preview{}, apiErr
	}

	var parsed trackResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return domain.Preview{}, fmt.Errorf("deezer: decodificar respuesta: %w", err)
	}
	if e := parsed.Error; e != nil {
		switch e.Code {
		case codeDataNotFound:
			return domain.Preview{}, domain.ErrPreviewNotFound
		case codeQuotaExceeded, codeServiceBusy:
			return domain.Preview{}, &APIError{Status: resp.StatusCode, Code: e.Code, Message: e.Message, retry: quotaRetryAfter}
		default:
			return domain.Preview{}, &APIError{Status: resp.StatusCode, Code: e.Code, Message: e.Message}
		}
	}
	// Una canción que existe pero no se puede escuchar llega con preview "".
	if parsed.ID == 0 || parsed.Preview == "" {
		return domain.Preview{}, domain.ErrPreviewNotFound
	}
	return domain.Preview{DeezerID: parsed.ID, URL: parsed.Preview, ExpiresAt: expiry(parsed.Preview)}, nil
}

// expiry lee la caducidad de la firma (hdnea=exp=<unix>~...). Devuelve el
// tiempo cero si no la encuentra: el enlace se usa una vez y no se guarda
// como vigente.
func expiry(preview string) time.Time {
	u, err := url.Parse(preview)
	if err != nil {
		return time.Time{}
	}
	for part := range strings.SplitSeq(u.Query().Get("hdnea"), "~") {
		if v, ok := strings.CutPrefix(part, "exp="); ok {
			if secs, err := strconv.ParseInt(v, 10, 64); err == nil && secs > 0 {
				return time.Unix(secs, 0)
			}
		}
	}
	return time.Time{}
}
