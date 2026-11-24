package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Implementación de JWT con HMAC-SHA256 usando solo la librería estándar.
// Se limita a lo que PEI necesita (RNF-S-01) y aplica las validaciones que
// evitan los ataques conocidos:
//   - solo acepta alg=HS256 (rechaza "none" y cualquier otro algoritmo);
//   - compara la firma en tiempo constante (hmac.Equal);
//   - exige exp, y valida iss, aud y nbf con una tolerancia de reloj.

// Errores de validación de tokens.
var (
	ErrTokenMalformed = errors.New("token mal formado")
	ErrTokenSignature = errors.New("firma inválida")
	ErrTokenAlgorithm = errors.New("algoritmo no permitido")
	ErrTokenExpired   = errors.New("token expirado")
	ErrTokenNotYet    = errors.New("token aún no válido")
	ErrTokenClaims    = errors.New("emisor o audiencia inválidos")
)

// Claims son los datos del access token.
type Claims struct {
	Subject   string `json:"sub"` // id del usuario
	Issuer    string `json:"iss"`
	Audience  string `json:"aud"`
	IssuedAt  int64  `json:"iat"`
	NotBefore int64  `json:"nbf"`
	ExpiresAt int64  `json:"exp"`
	ID        string `json:"jti"`

	Email          string `json:"email"`
	Rol            string `json:"rol"`
	Grants         Grants `json:"grants"`
	MustChangePass bool   `json:"cpw,omitempty"` // debe cambiar la contraseña antes de continuar
}

// UserID devuelve el id numérico del usuario.
func (c Claims) UserID() (int64, error) {
	return strconv.ParseInt(c.Subject, 10, 64)
}

// TokenManager firma y valida access tokens.
type TokenManager struct {
	secret   []byte
	issuer   string
	audience string
	ttl      time.Duration
	leeway   time.Duration
	now      func() time.Time
}

// NewTokenManager crea el administrador de tokens.
func NewTokenManager(secret, issuer, audience string, ttl time.Duration) *TokenManager {
	return &TokenManager{
		secret: []byte(secret), issuer: issuer, audience: audience, ttl: ttl,
		leeway: 30 * time.Second, now: time.Now,
	}
}

// TTL devuelve la duración de los access tokens.
func (m *TokenManager) TTL() time.Duration { return m.ttl }

var jwtHeader = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

// Issue firma un access token para el usuario. Devuelve el token y su expiración.
func (m *TokenManager) Issue(userID int64, email, rol string, grants Grants, mustChangePass bool) (string, time.Time, error) {
	now := m.now().UTC()
	exp := now.Add(m.ttl)
	jti, err := randomToken(16)
	if err != nil {
		return "", time.Time{}, err
	}
	c := Claims{
		Subject: strconv.FormatInt(userID, 10), Issuer: m.issuer, Audience: m.audience,
		IssuedAt: now.Unix(), NotBefore: now.Unix(), ExpiresAt: exp.Unix(), ID: jti,
		Email: email, Rol: rol, Grants: grants, MustChangePass: mustChangePass,
	}
	payload, err := json.Marshal(c)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("serializar claims: %w", err)
	}
	signingInput := jwtHeader + "." + base64.RawURLEncoding.EncodeToString(payload)
	return signingInput + "." + m.sign(signingInput), exp, nil
}

// Parse valida el token y devuelve sus claims.
func (m *TokenManager) Parse(token string) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return Claims{}, ErrTokenMalformed
	}

	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrTokenMalformed
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return Claims{}, ErrTokenMalformed
	}
	if header.Alg != "HS256" {
		return Claims{}, ErrTokenAlgorithm
	}

	// Firma en tiempo constante, antes de confiar en el contenido.
	got, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Claims{}, ErrTokenMalformed
	}
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return Claims{}, ErrTokenSignature
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrTokenMalformed
	}
	var c Claims
	if err := json.Unmarshal(payload, &c); err != nil {
		return Claims{}, ErrTokenMalformed
	}

	now := m.now().UTC()
	switch {
	case c.ExpiresAt == 0:
		return Claims{}, ErrTokenMalformed
	case now.After(time.Unix(c.ExpiresAt, 0).Add(m.leeway)):
		return Claims{}, ErrTokenExpired
	case c.NotBefore != 0 && now.Add(m.leeway).Before(time.Unix(c.NotBefore, 0)):
		return Claims{}, ErrTokenNotYet
	case c.Issuer != m.issuer || c.Audience != m.audience:
		return Claims{}, ErrTokenClaims
	}
	if _, err := c.UserID(); err != nil {
		return Claims{}, ErrTokenMalformed
	}
	return c, nil
}

func (m *TokenManager) sign(input string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(input))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
