package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

type avatarFakes struct {
	user  sqlc.User
	saved map[uuid.UUID]sqlc.GetAvatarRow
}

func (f *avatarFakes) ReplaceAvatar(_ context.Context, arg sqlc.ReplaceUserAvatarParams, url string) (sqlc.User, error) {
	if arg.UserID != f.user.ID {
		return sqlc.User{}, domain.ErrNotFound
	}
	f.saved[arg.ID] = sqlc.GetAvatarRow{ContentType: arg.ContentType, Data: arg.Data}
	f.user.AvatarUrl = url
	return f.user, nil
}

func (f *avatarFakes) GetAvatar(_ context.Context, id uuid.UUID) (sqlc.GetAvatarRow, error) {
	row, ok := f.saved[id]
	if !ok {
		return sqlc.GetAvatarRow{}, sql.ErrNoRows
	}
	return row, nil
}

func newAvatarRouter(baseURL string) (http.Handler, *avatarFakes) {
	f := &avatarFakes{user: sqlc.User{ID: uuid.New(), Username: "cesar", DisplayName: "César"}, saved: map[uuid.UUID]sqlc.GetAvatarRow{}}
	svc := services.NewAvatarService(f, f, baseURL, nil)
	return NewRouter(RouterOptions{Auth: &AuthHandler{}, Avatars: NewAvatarHandler(svc), JWT: staticJWT{userID: f.user.ID}}), f
}

func smallPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// multipartBody arma el formulario: file (si no es nil) y los campos dados.
func multipartBody(file []byte, fields map[string]string) (*bytes.Buffer, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if file != nil {
		fw, _ := mw.CreateFormFile("file", "foto.png")
		_, _ = fw.Write(file)
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func uploadAvatar(h http.Handler, body *bytes.Buffer, contentType, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/me/avatar", body)
	req.Header.Set("Content-Type", contentType)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAvatarUploadHTTP(t *testing.T) {
	h, _ := newAvatarRouter("http://localhost:8080")

	body, ct := multipartBody(smallPNG(t), map[string]string{"x": "5", "y": "0", "size": "20"})
	if rec := uploadAvatar(h, body, ct, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin Bearer: %d", rec.Code)
	}

	body, ct = multipartBody(smallPNG(t), map[string]string{"x": "5", "y": "0", "size": "20"})
	rec := uploadAvatar(h, body, ct, "valid")
	if rec.Code != http.StatusOK {
		t.Fatalf("subida: %d %s", rec.Code, rec.Body)
	}
	var profile domain.UserProfile
	_ = json.Unmarshal(rec.Body.Bytes(), &profile)
	if !strings.HasPrefix(profile.AvatarURL, "http://localhost:8080/api/v1/avatars/") || profile.Username != "cesar" {
		t.Fatalf("perfil: %s", rec.Body)
	}

	// La foto se sirve en su URL, sin Bearer y con caché inmutable.
	path := strings.TrimPrefix(profile.AvatarURL, "http://localhost:8080")
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest(http.MethodGet, path, nil))
	if get.Code != http.StatusOK || get.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" ||
		get.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(get.Header().Get("Content-Type"), "image/") {
		t.Fatalf("servir: %d %v", get.Code, get.Header())
	}
	img, _, err := image.Decode(get.Body)
	if err != nil || img.Bounds().Dx() != 20 || img.Bounds().Dy() != 20 {
		t.Errorf("foto servida: %v, %v (esperaba el recorte de 20×20)", img.Bounds(), err)
	}
	for _, p := range []string{"/api/v1/avatars/" + uuid.NewString() + ".jpg", "/api/v1/avatars/nada.jpg", strings.Replace(path, ".", ".gif", 1)} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d, esperaba 404", p, rec.Code)
		}
	}
}

func TestAvatarUploadErroresHTTP(t *testing.T) {
	h, f := newAvatarRouter("http://localhost:8080")
	cases := []struct {
		name string
		body func() (*bytes.Buffer, string)
		code int
		msg  string
	}{
		{"sin file", func() (*bytes.Buffer, string) { return multipartBody(nil, map[string]string{"x": "1"}) }, 400, msgAvatarNoFile},
		{"no multipart", func() (*bytes.Buffer, string) { return bytes.NewBufferString(`{"file":"x"}`), "application/json" }, 400, msgAvatarNoFile},
		{"recorte no numérico", func() (*bytes.Buffer, string) {
			return multipartBody(smallPNG(t), map[string]string{"x": "uno", "y": "0", "size": "10"})
		}, 400, msgAvatarCrop},
		{"tipo falso", func() (*bytes.Buffer, string) { return multipartBody([]byte("GIF89a no soy un png"), nil) }, 400, "formato de imagen no admitido; usa JPEG, PNG o WebP"},
		{"más de 5 MB", func() (*bytes.Buffer, string) {
			return multipartBody(append(smallPNG(t), make([]byte, services.MaxAvatarBytes)...), nil)
		}, 413, msgAvatarTooLarge},
	}
	for _, c := range cases {
		body, ct := c.body()
		rec := uploadAvatar(h, body, ct, "valid")
		if rec.Code != c.code || errorOf(rec) != c.msg {
			t.Errorf("%s: %d %s, esperaba %d %q", c.name, rec.Code, rec.Body, c.code, c.msg)
		}
	}
	if len(f.saved) != 0 {
		t.Errorf("no debía guardarse nada: %d", len(f.saved))
	}

	// Sin PUBLIC_BASE_URL: 503.
	disabled, _ := newAvatarRouter("")
	body, ct := multipartBody(smallPNG(t), nil)
	if rec := uploadAvatar(disabled, body, ct, "valid"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("sin PUBLIC_BASE_URL: %d", rec.Code)
	}

	// Ráfaga de 5 y luego 429 con Retry-After.
	limited, _ := newAvatarRouter("http://localhost:8080")
	var last *httptest.ResponseRecorder
	for range 6 {
		body, ct := multipartBody(smallPNG(t), nil)
		last = uploadAvatar(limited, body, ct, "valid")
	}
	if last.Code != http.StatusTooManyRequests || last.Header().Get("Retry-After") == "" {
		t.Errorf("límite: %d, Retry-After %q", last.Code, last.Header().Get("Retry-After"))
	}
}
