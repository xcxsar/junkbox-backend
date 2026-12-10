package security

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func testKey(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

func TestTokenCipherIdaYVuelta(t *testing.T) {
	c, err := NewTokenCipher([]CipherKey{{ID: "v1", Key: testKey(1)}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Seal("secreto", "user-1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := c.Seal("secreto", "user-1")
	if !strings.HasPrefix(a, "v1:") || strings.Contains(a, "secreto") || a == b {
		t.Fatalf("el valor debe llevar el id, no contener el texto y variar con el nonce: %q %q", a, b)
	}
	if got, err := c.Open(a, "user-1"); err != nil || got != "secreto" {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestTokenCipherRechazaOtraFilaYManipulacion(t *testing.T) {
	c, _ := NewTokenCipher([]CipherKey{{ID: "v1", Key: testKey(1)}})
	v, _ := c.Seal("secreto", "user-1")
	tampered := v[:len(v)-2] + "AA"
	for name, tc := range map[string][2]string{
		"otro aad":        {v, "user-2"},
		"manipulado":      {tampered, "user-1"},
		"sin id":          {strings.TrimPrefix(v, "v1:"), "user-1"},
		"id inexistente":  {"v9" + v[2:], "user-1"},
		"no base64":       {"v1:###", "user-1"},
		"demasiado corto": {"v1:AAAA", "user-1"},
	} {
		if _, err := c.Open(tc[0], tc[1]); !errors.Is(err, ErrUndecryptable) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestTokenCipherRotacion(t *testing.T) {
	old, _ := NewTokenCipher([]CipherKey{{ID: "v1", Key: testKey(1)}})
	v1, _ := old.Seal("viejo", "u")

	rotated, err := NewTokenCipher([]CipherKey{{ID: "v2", Key: testKey(2)}, {ID: "v1", Key: testKey(1)}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := rotated.Open(v1, "u"); err != nil || got != "viejo" {
		t.Fatalf("la clave anterior debe seguir descifrando: %q, %v", got, err)
	}
	v2, _ := rotated.Seal("nuevo", "u")
	if !strings.HasPrefix(v2, "v2:") {
		t.Fatalf("debe cifrar con la primera clave: %q", v2)
	}
	if _, err := old.Open(v2, "u"); !errors.Is(err, ErrUndecryptable) {
		t.Errorf("sin la clave v2 no debe descifrar: %v", err)
	}
}

func TestNewTokenCipherValida(t *testing.T) {
	for name, keys := range map[string][]CipherKey{
		"vacía":    nil,
		"corta":    {{ID: "v1", Key: testKey(1)[:16]}},
		"sin id":   {{ID: "", Key: testKey(1)}},
		"id con :": {{ID: "v:1", Key: testKey(1)}},
		"repetida": {{ID: "v1", Key: testKey(1)}, {ID: "v1", Key: testKey(2)}},
	} {
		if _, err := NewTokenCipher(keys); err == nil {
			t.Errorf("%s: esperaba error", name)
		}
	}
}
