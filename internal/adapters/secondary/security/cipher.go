package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/xcxsar/junkbox-backend/internal/core/ports"
)

// CipherKey es una clave AES-256 con su identificador.
type CipherKey struct {
	ID  string
	Key []byte
}

// TokenCipher cifra secretos para guardarlos en la base de datos con
// AES-256-GCM (SPOT-01). Cada valor lleva el id de la clave que lo cifró
// ("v1:<base64url(nonce‖ciphertext)>"): la primera clave cifra y todas
// descifran, así que para rotar se antepone una clave nueva y se retira la
// vieja cuando ya no queden valores suyos.
//
// El aad (datos asociados) liga el valor a su fila, p. ej. el user_id: un
// valor copiado a otra fila no se descifra.
type TokenCipher struct {
	current string
	aeads   map[string]cipher.AEAD
}

var _ ports.TokenCipher = (*TokenCipher)(nil)

// ErrUndecryptable indica un valor que no se puede descifrar: corrupto,
// de otra fila o cifrado con una clave que ya no está configurada.
var ErrUndecryptable = errors.New("security: valor cifrado inválido o de una clave desconocida")

// NewTokenCipher crea el cifrador. keys no puede estar vacía y cada clave
// debe medir 32 bytes.
func NewTokenCipher(keys []CipherKey) (*TokenCipher, error) {
	if len(keys) == 0 {
		return nil, errors.New("security: se necesita al menos una clave de cifrado")
	}
	c := &TokenCipher{current: keys[0].ID, aeads: make(map[string]cipher.AEAD, len(keys))}
	for _, k := range keys {
		if len(k.Key) != 32 {
			return nil, fmt.Errorf("security: la clave %q debe medir 32 bytes", k.ID)
		}
		if k.ID == "" || strings.Contains(k.ID, ":") {
			return nil, fmt.Errorf("security: id de clave inválido %q", k.ID)
		}
		if _, dup := c.aeads[k.ID]; dup {
			return nil, fmt.Errorf("security: id de clave repetido %q", k.ID)
		}
		block, err := aes.NewCipher(k.Key)
		if err != nil {
			return nil, fmt.Errorf("security: clave %q: %w", k.ID, err)
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, fmt.Errorf("security: clave %q: %w", k.ID, err)
		}
		c.aeads[k.ID] = aead
	}
	return c, nil
}

// Seal cifra plaintext con la clave actual, ligado a aad.
func (c *TokenCipher) Seal(plaintext, aad string) (string, error) {
	aead := c.aeads[c.current]
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("security: generar nonce: %w", err)
	}
	sealed := aead.Seal(nonce, nonce, []byte(plaintext), []byte(aad))
	return c.current + ":" + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// Open descifra un valor de Seal con el mismo aad.
func (c *TokenCipher) Open(value, aad string) (string, error) {
	id, encoded, ok := strings.Cut(value, ":")
	if !ok {
		return "", ErrUndecryptable
	}
	aead, ok := c.aeads[id]
	if !ok {
		return "", ErrUndecryptable
	}
	sealed, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(sealed) < aead.NonceSize() {
		return "", ErrUndecryptable
	}
	nonce, ciphertext := sealed[:aead.NonceSize()], sealed[aead.NonceSize():]
	plain, err := aead.Open(nil, nonce, ciphertext, []byte(aad))
	if err != nil {
		return "", ErrUndecryptable
	}
	return string(plain), nil
}
