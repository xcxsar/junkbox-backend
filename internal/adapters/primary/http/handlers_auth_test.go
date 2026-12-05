package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/dto"
	"github.com/xcxsar/junkbox-backend/internal/core/domain"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
)

// TestRegisterExigeTerminos: terms_accepted es un campo conocido (no da
// "solicitud inválida") y false o ausente responde 400 antes de tocar la BD.
func TestRegisterExigeTerminos(t *testing.T) {
	h := http.HandlerFunc((&AuthHandler{auth: &services.AuthService{}}).Register)
	const want = "debes aceptar los Términos de Servicio y la Política de Privacidad"
	for name, body := range map[string]string{
		"false":   `{"username":"melomano","email":"m@junkbox.local","password":"Password123!","display_name":"Melómano","terms_accepted":false}`,
		"ausente": `{"username":"melomano","email":"m@junkbox.local","password":"Password123!","display_name":"Melómano"}`,
	} {
		rec := post(h, "/api/v1/auth/register", body, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status %d, esperaba 400", name, rec.Code)
		}
		var resp map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != want {
			t.Errorf("%s: mensaje %q, esperaba %q", name, resp["error"], want)
		}
	}
}

// TestRegisterExigeDisplayName (USER-01): sin nombre visible, o con null o
// vacío, responde 400 antes de tocar la BD.
func TestRegisterExigeDisplayName(t *testing.T) {
	h := http.HandlerFunc((&AuthHandler{auth: &services.AuthService{}}).Register)
	const want = "username, email, password y display_name son requeridos"
	for name, display := range map[string]string{"ausente": ``, "null": `,"display_name":null`, "vacío": `,"display_name":""`} {
		body := `{"username":"melomano","email":"m@junkbox.local","password":"Password123!","terms_accepted":true` + display + `}`
		rec := post(h, "/api/v1/auth/register", body, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status %d, esperaba 400", name, rec.Code)
		}
		var resp map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp["error"] != want {
			t.Errorf("%s: mensaje %q, esperaba %q", name, resp["error"], want)
		}
	}
}

// TestChangePasswordHTTP (USER-02): la ruta exige Bearer, valida los campos
// antes de llamar al servicio y la contraseña actual incorrecta es un 401
// con mensaje propio, distinto del "no autorizado" de una sesión expirada.
func TestChangePasswordHTTP(t *testing.T) {
	h := NewRouter(RouterOptions{Auth: &AuthHandler{auth: &services.AuthService{}}, JWT: staticJWT{userID: uuid.New()}})
	const path = "/api/v1/auth/password/change"
	if rec := post(h, path, `{"current_password":"a","new_password":"b"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin Bearer: status %d, esperaba 401", rec.Code)
	}
	for name, body := range map[string]string{
		"sin actual":        `{"new_password":"NuevaClave9$"}`,
		"sin nueva":         `{"current_password":"Password123!"}`,
		"campo extra":       `{"current_password":"a","new_password":"b","all":true}`,
		"cuerpo malformado": `{`,
	} {
		if rec := post(h, path, body, "valid"); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, esperaba 400", name, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	writeServiceError(rec, domain.ErrWrongPassword)
	var resp map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if rec.Code != http.StatusUnauthorized || resp["error"] != "la contraseña actual es incorrecta" {
		t.Errorf("ErrWrongPassword: status %d, body %v", rec.Code, resp)
	}
}

// TestPasswordChangedResponse: el mensaje y el par de tokens van planos en
// el JSON.
func TestPasswordChangedResponse(t *testing.T) {
	b, _ := json.Marshal(dto.PasswordChangedResponse{Message: "m", TokenPair: domain.TokenPair{AccessToken: "a", RefreshToken: "r", ExpiresInSec: 900}})
	if string(b) != `{"message":"m","access_token":"a","refresh_token":"r","expires_in":900}` {
		t.Errorf("JSON = %s", b)
	}
}
