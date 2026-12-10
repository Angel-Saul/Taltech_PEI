package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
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

// Política de contraseñas (docs/seguridad/POLITICA_CONTRASENAS.md). Se aplica al crear
// una cuenta con contraseña temporal, al cambiarla y al restablecerla; las contraseñas
// ya guardadas siguen sirviendo para iniciar sesión.
const (
	MinPasswordLen = 10
	MaxPasswordLen = 72 // límite de bcrypt en bytes
	// maxRepeat es el máximo de caracteres iguales seguidos ("aaaa" no se acepta).
	maxRepeat = 3
)

// PasswordRule describe la política para mostrarla al usuario.
const PasswordRule = "De 10 a 72 caracteres, con al menos una mayúscula, una minúscula, un número y un símbolo."

// weakFragments son palabras y secuencias de las listas de contraseñas más filtradas y
// términos obvios de esta institución; una contraseña que las contiene se adivina pronto.
var weakFragments = []string{
	"password", "passw0rd", "contraseña", "contrasena", "qwerty", "asdfgh", "zxcvbn",
	"123456", "654321", "abc123", "abcdef", "admin", "iloveyou", "welcome", "bienvenido",
	"letmein", "utxj", "utxicotepec", "taltech",
}

// ValidatePassword devuelve "" si la contraseña es aceptable o un mensaje para el usuario.
// personal son datos de la cuenta (correo, nombre) que no deben aparecer en la contraseña.
func ValidatePassword(p string, personal ...string) string {
	if len(p) < MinPasswordLen {
		return fmt.Sprintf("Debe tener al menos %d caracteres.", MinPasswordLen)
	}
	if len(p) > MaxPasswordLen {
		return fmt.Sprintf("No puede tener más de %d bytes.", MaxPasswordLen)
	}
	var upper, lower, digit, symbol bool
	var prev rune
	run := 0
	for _, r := range p {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		case unicode.IsControl(r):
			return "No puede contener caracteres de control."
		case !unicode.IsSpace(r):
			symbol = true
		}
		if r == prev {
			run++
		} else {
			prev, run = r, 1
		}
		if run > maxRepeat {
			return fmt.Sprintf("No puede repetir el mismo carácter más de %d veces seguidas.", maxRepeat)
		}
	}
	if !upper || !lower || !digit || !symbol {
		return "Debe incluir al menos una mayúscula, una minúscula, un número y un símbolo (por ejemplo ! # $ % * ?)."
	}
	low := strings.ToLower(p)
	for _, w := range weakFragments {
		if strings.Contains(low, w) {
			return "Es demasiado fácil de adivinar: evita palabras y secuencias comunes como «password», «qwerty» o «123456»."
		}
	}
	for _, data := range personal {
		for _, part := range personalParts(data) {
			if strings.Contains(low, part) {
				return "No puede contener tu nombre ni tu correo."
			}
		}
	}
	return ""
}

// personalParts separa un correo o nombre en fragmentos de 4 o más letras
// ("ana.lopez@utxj.edu.mx" → "lopez"; los dominios se ignoran).
func personalParts(s string) []string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(f)) >= 4 {
			out = append(out, f)
		}
	}
	return out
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
