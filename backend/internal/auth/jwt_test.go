package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

const secret = "0123456789abcdef0123456789abcdef-secreto"

func newTM(now time.Time) *TokenManager {
	tm := NewTokenManager(secret, "sei-api", "pei", time.Hour)
	tm.now = func() time.Time { return now }
	return tm
}

func TestIssueAndParse(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	tm := newTM(now)
	tok, exp, err := tm.Issue(42, "coordinador@pei.demo", RolCoordinador, Grants(PermEventosGestionar|PermRubricasGestionar), true)
	if err != nil {
		t.Fatal(err)
	}
	if !exp.Equal(now.Add(time.Hour)) {
		t.Errorf("exp = %s, se esperaba 1 hora después (RN-11)", exp)
	}
	c, err := tm.Parse(tok)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := c.UserID()
	if uid != 42 || c.Rol != RolCoordinador || !c.Grants.Has(PermEventosGestionar) || !c.MustChangePass || c.ID == "" {
		t.Errorf("claims = %+v", c)
	}
}

func TestParseRejections(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	tm := newTM(now)
	tok, _, _ := tm.Issue(1, "a@b.c", RolAdministrador, 1, false)
	parts := strings.Split(tok, ".")

	// Token "alg":"none" sin firma: el ataque clásico
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	// Payload alterado para subir permisos, conservando la firma original
	forged := base64.RawURLEncoding.EncodeToString([]byte(
		`{"sub":"1","iss":"sei-api","aud":"pei","exp":9999999999,"grants":2047}`))
	// Firmado con otro secreto
	other := NewTokenManager("otro-secreto-de-al-menos-32-caracteres!!", "sei-api", "pei", time.Hour)
	other.now = tm.now
	otherTok, _, _ := other.Issue(1, "a@b.c", RolAdministrador, 1, false)
	// Otro emisor con el mismo secreto
	wrongIss := NewTokenManager(secret, "otro-sistema", "pei", time.Hour)
	wrongIss.now = tm.now
	wrongIssTok, _, _ := wrongIss.Issue(1, "a@b.c", RolAdministrador, 1, false)
	// HS512 declarado en la cabecera, firmado igual
	hs512Header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS512","typ":"JWT"}`))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(hs512Header + "." + parts[1]))
	hs512Tok := hs512Header + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	cases := []struct {
		name  string
		token string
		want  error
	}{
		{"vacío", "", ErrTokenMalformed},
		{"dos partes", parts[0] + "." + parts[1], ErrTokenMalformed},
		{"alg none", noneHeader + "." + parts[1] + ".", ErrTokenMalformed},
		{"alg none con firma", noneHeader + "." + parts[1] + "." + parts[2], ErrTokenAlgorithm},
		{"alg HS512", hs512Tok, ErrTokenAlgorithm},
		{"payload alterado", parts[0] + "." + forged + "." + parts[2], ErrTokenSignature},
		{"otro secreto", otherTok, ErrTokenSignature},
		{"otro emisor", wrongIssTok, ErrTokenClaims},
	}
	for _, c := range cases {
		if _, err := tm.Parse(c.token); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, se esperaba %v", c.name, err, c.want)
		}
	}
}

func TestExpiration(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	tm := newTM(now)
	tok, _, _ := tm.Issue(1, "a@b.c", RolDocente, 0, false)

	tm.now = func() time.Time { return now.Add(time.Hour + 20*time.Second) } // dentro de la tolerancia
	if _, err := tm.Parse(tok); err != nil {
		t.Errorf("con 20 s de desfase de reloj el token debe aceptarse: %v", err)
	}
	tm.now = func() time.Time { return now.Add(time.Hour + time.Minute) }
	if _, err := tm.Parse(tok); !errors.Is(err, ErrTokenExpired) {
		t.Errorf("token vencido: err = %v", err)
	}
}

func TestGrants(t *testing.T) {
	g := Grants(PermProyectosRegistrar | PermReportesVer)
	if !g.Has(PermProyectosRegistrar) || g.Has(PermProyectosRegistrar, PermUsuariosGestionar) {
		t.Error("Has incorrecto")
	}
	if !g.HasAny(PermUsuariosGestionar, PermReportesVer) || g.HasAny(PermUsuariosGestionar) {
		t.Error("HasAny incorrecto")
	}
	names := g.Names()
	if len(names) != 2 || names[0] != "proyectos.registrar" || names[1] != "reportes.ver" {
		t.Errorf("Names = %v", names)
	}
	if cat := Catalog(); len(cat) != 11 || cat[0].BitMask != 1 || cat[10].BitMask != 1024 {
		t.Errorf("el catálogo debe tener los 11 permisos ordenados por bit: %v", cat)
	}
}

func TestValidatePassword(t *testing.T) {
	cases := map[string]bool{
		"Demo2026!":              true,
		"corta1":                 false,
		"sololetras":             false,
		"12345678":               false,
		"contraseña2026":         true,
		strings.Repeat("a1", 37): false, // 74 bytes > 72
	}
	for p, ok := range cases {
		if got := ValidatePassword(p) == ""; got != ok {
			t.Errorf("ValidatePassword(%q) válida=%v, se esperaba %v", p, got, ok)
		}
	}
}

func TestRefreshTokenHash(t *testing.T) {
	tok, hash, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) < 40 || len(hash) != 64 || HashRefreshToken(tok) != hash || strings.Contains(hash, tok) {
		t.Errorf("token=%q hash=%q", tok, hash)
	}
	tok2, _, _ := NewRefreshToken()
	if tok == tok2 {
		t.Error("dos tokens iguales")
	}
}
