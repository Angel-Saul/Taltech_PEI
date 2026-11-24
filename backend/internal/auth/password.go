package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"unicode"

	"golang.org/x/crypto/bcrypt"
)

// Hasher abstrae bcrypt para poder probar el servicio sin su costo de CPU.
type Hasher interface {
	Hash(password string) (string, error)
	// Compare devuelve ErrPasswordMismatch si no coincide.
	Compare(hash, password string) error
}

// ErrPasswordMismatch indica que la contraseña no corresponde al hash.
var ErrPasswordMismatch = errors.New("contraseña incorrecta")

// BcryptHasher usa golang.org/x/crypto/bcrypt. Acepta hashes $2a$, $2b$ y $2y$
// (los de pei_datos_demo.sql son $2b$).
type BcryptHasher struct{ Cost int }

// Hash genera el hash bcrypt de la contraseña.
func (h BcryptHasher) Hash(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), h.Cost)
	if err != nil {
		return "", fmt.Errorf("bcrypt: %w", err)
	}
	return string(b), nil
}

// Compare compara en tiempo constante.
func (h BcryptHasher) Compare(hash, password string) error {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return ErrPasswordMismatch
	}
	return err
}

// Política de contraseñas.
const (
	MinPasswordLen = 8
	MaxPasswordLen = 72 // límite de bcrypt en bytes
)

// ValidatePassword devuelve "" si la contraseña es aceptable o un mensaje para el usuario.
func ValidatePassword(p string) string {
	if len(p) < MinPasswordLen {
		return fmt.Sprintf("Debe tener al menos %d caracteres.", MinPasswordLen)
	}
	if len(p) > MaxPasswordLen {
		return fmt.Sprintf("No puede tener más de %d bytes.", MaxPasswordLen)
	}
	var letter, digit bool
	for _, r := range p {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	if !letter || !digit {
		return "Debe incluir al menos una letra y un número."
	}
	return ""
}

// randomToken devuelve n bytes aleatorios en base64url (sin relleno).
func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generar token aleatorio: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NewRefreshToken genera un refresh token opaco de 256 bits y su hash.
// Al cliente se le entrega el token; en la base solo se guarda el hash.
func NewRefreshToken() (token, hash string, err error) {
	token, err = randomToken(32)
	if err != nil {
		return "", "", err
	}
	return token, HashRefreshToken(token), nil
}

// HashRefreshToken calcula el SHA-256 en hexadecimal. No se usa bcrypt porque el
// token ya es aleatorio de 256 bits y debe poder buscarse por índice.
func HashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
