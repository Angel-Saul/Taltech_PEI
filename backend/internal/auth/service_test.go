package auth

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
)

var (
	t0   = time.Date(2026, 12, 2, 16, 0, 0, 0, time.UTC)
	meta = audit.Meta{IP: "10.0.0.5", RequestID: "req-1"}
)

const (
	adminID   = 1
	docenteID = 3
)

type env struct {
	store *fakeStore
	svc   *Service
	tm    *TokenManager
	now   *time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := newFakeStore()
	st.addUser(User{ID: adminID, Nombre: "Admin", Apellido: "PEI", Email: "admin@pei.demo",
		PasswordHash: "h:Demo2026!", RolID: 1, Rol: RolAdministrador, Activo: true}, Grants(2047))
	st.addUser(User{ID: docenteID, Nombre: "Roberto", Apellido: "Sánchez", Email: "evaluador1@pei.demo",
		PasswordHash: "h:Demo2026!", RolID: 3, Rol: RolDocente, Activo: true}, Grants(PermEvaluacionesCapturar))

	now := t0
	tm := NewTokenManager(secret, "sei-api", "pei", time.Hour)
	tm.now = func() time.Time { return now }
	svc, err := NewService(st, tm, fakeHasher{}, Options{
		RefreshTTL: 7 * 24 * time.Hour, MaxFailedLogins: 3, LockoutDuration: 15 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return now }
	return &env{store: st, svc: svc, tm: tm, now: &now}
}

func (e *env) advance(d time.Duration) { *e.now = e.now.Add(d) }

func assertErr(t *testing.T, err error, status int, code string) *apperr.Error {
	t.Helper()
	ae := apperr.From(err)
	if ae == nil || ae.Status != status || (code != "" && ae.Code != code) {
		t.Fatalf("se esperaba %d %s, se obtuvo %v", status, code, err)
	}
	return ae
}

func TestLoginSuccess(t *testing.T) {
	e := newEnv(t)
	s, err := e.svc.Login(context.Background(), "  Evaluador1@PEI.demo ", "Demo2026!", meta)
	if err != nil {
		t.Fatal(err)
	}
	if s.TokenType != "Bearer" || s.ExpiresIn != 3600 || s.RefreshExpiresIn != 7*24*3600 {
		t.Errorf("sesión = %+v", s)
	}
	if s.User.Rol != RolDocente || !slices.Equal(s.User.Permisos, []string{"evaluaciones.capturar"}) {
		t.Errorf("perfil = %+v", s.User)
	}
	c, err := e.tm.Parse(s.AccessToken)
	if err != nil || c.Grants != Grants(PermEvaluacionesCapturar) {
		t.Errorf("access token inválido: %v %+v", err, c)
	}
	if e.store.activeTokens(docenteID) != 1 {
		t.Errorf("debe guardarse un refresh token")
	}
	if u := e.store.users[docenteID]; u.LastAccess == nil || !u.LastAccess.Equal(t0) {
		t.Errorf("ultimo_acceso no se actualizó")
	}
	if !slices.Equal(e.store.actions(), []string{"login"}) {
		t.Errorf("auditoría = %v", e.store.actions())
	}
	// El refresh token nunca debe aparecer en la auditoría
	for _, a := range e.store.audits {
		if a.Extra["refresh_token"] != nil {
			t.Error("la auditoría contiene el refresh token")
		}
	}
}

func TestLoginWrongPasswordAndUnknownEmailLookTheSame(t *testing.T) {
	e := newEnv(t)
	_, err1 := e.svc.Login(context.Background(), "admin@pei.demo", "incorrecta1", meta)
	_, err2 := e.svc.Login(context.Background(), "nadie@pei.demo", "incorrecta1", meta)
	a1 := assertErr(t, err1, http.StatusUnauthorized, apperr.CodeUnauthorized)
	a2 := assertErr(t, err2, http.StatusUnauthorized, apperr.CodeUnauthorized)
	if a1.Message != a2.Message {
		t.Errorf("los mensajes revelan si el correo existe: %q vs %q", a1.Message, a2.Message)
	}
	// El intento fallido se guarda aunque la respuesta sea error (no hay rollback)
	if e.store.users[adminID].FailedAttempts != 1 {
		t.Errorf("intentos_fallidos = %d, se esperaba 1", e.store.users[adminID].FailedAttempts)
	}
	if !slices.Equal(e.store.actions(), []string{"login_fallido", "login_fallido"}) {
		t.Errorf("auditoría = %v", e.store.actions())
	}
}

func TestLockoutAfterMaxAttempts(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for i := 1; i <= 2; i++ {
		_, err := e.svc.Login(ctx, "admin@pei.demo", "mala1234", meta)
		assertErr(t, err, http.StatusUnauthorized, "")
	}
	// Tercer intento (MaxFailedLogins=3): bloquea
	_, err := e.svc.Login(ctx, "admin@pei.demo", "mala1234", meta)
	assertErr(t, err, http.StatusTooManyRequests, apperr.CodeTooMany)

	// Bloqueada: ni la contraseña correcta entra
	_, err = e.svc.Login(ctx, "admin@pei.demo", "Demo2026!", meta)
	assertErr(t, err, http.StatusTooManyRequests, apperr.CodeTooMany)

	// Pasado el bloqueo, entra y el contador se reinicia
	e.advance(16 * time.Minute)
	if _, err := e.svc.Login(ctx, "admin@pei.demo", "Demo2026!", meta); err != nil {
		t.Fatalf("después del bloqueo debe poder entrar: %v", err)
	}
	if u := e.store.users[adminID]; u.FailedAttempts != 0 || u.LockedUntil != nil {
		t.Errorf("estado tras login correcto: intentos=%d bloqueado=%v", u.FailedAttempts, u.LockedUntil)
	}
	want := []string{"login_fallido", "login_fallido", "cuenta_bloqueada", "login_bloqueado", "login"}
	if !slices.Equal(e.store.actions(), want) {
		t.Errorf("auditoría = %v, se esperaba %v", e.store.actions(), want)
	}
}

func TestLoginInactiveAccount(t *testing.T) {
	e := newEnv(t)
	e.store.users[docenteID].Activo = false
	_, err := e.svc.Login(context.Background(), "evaluador1@pei.demo", "Demo2026!", meta)
	assertErr(t, err, http.StatusForbidden, apperr.CodeForbidden)
	// Con contraseña incorrecta no se revela que la cuenta está inactiva
	_, err = e.svc.Login(context.Background(), "evaluador1@pei.demo", "mala1234", meta)
	assertErr(t, err, http.StatusUnauthorized, "")
}

func TestLoginValidation(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.Login(context.Background(), " ", "", meta)
	ae := assertErr(t, err, http.StatusUnprocessableEntity, apperr.CodeValidation)
	d := ae.Details.(map[string]string)
	if d["email"] == "" || d["password"] == "" {
		t.Errorf("detalles = %v", d)
	}
}

func TestRefreshRotation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	s1, _ := e.svc.Login(ctx, "admin@pei.demo", "Demo2026!", meta)

	e.advance(2 * time.Hour) // el access token ya venció; el refresh sigue vigente
	s2, err := e.svc.Refresh(ctx, s1.RefreshToken, meta)
	if err != nil {
		t.Fatal(err)
	}
	if s2.RefreshToken == s1.RefreshToken || s2.AccessToken == s1.AccessToken {
		t.Error("el refresh debe emitir tokens nuevos (rotación)")
	}
	if e.store.activeTokens(adminID) != 1 {
		t.Errorf("tras rotar debe quedar 1 refresh activo, hay %d", e.store.activeTokens(adminID))
	}
}

func TestRefreshReuseRevokesAllSessions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	s1, _ := e.svc.Login(ctx, "admin@pei.demo", "Demo2026!", meta)
	other, _ := e.svc.Login(ctx, "admin@pei.demo", "Demo2026!", meta) // otro dispositivo
	s2, _ := e.svc.Refresh(ctx, s1.RefreshToken, meta)

	// Alguien reutiliza el token viejo (posible robo)
	_, err := e.svc.Refresh(ctx, s1.RefreshToken, meta)
	assertErr(t, err, http.StatusUnauthorized, "")

	// Se cerraron TODAS las sesiones, y eso se guardó pese al error
	if n := e.store.activeTokens(adminID); n != 0 {
		t.Errorf("quedan %d sesiones activas tras la reutilización", n)
	}
	for _, tok := range []string{s2.RefreshToken, other.RefreshToken} {
		if _, err := e.svc.Refresh(ctx, tok, meta); err == nil {
			t.Error("un refresh token debió quedar revocado")
		}
	}
	if !slices.Contains(e.store.actions(), "refresh_reutilizado") {
		t.Errorf("auditoría = %v", e.store.actions())
	}
}

func TestRefreshExpiredUnknownAndInactive(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	_, err := e.svc.Refresh(ctx, "token-que-no-existe", meta)
	assertErr(t, err, http.StatusUnauthorized, "")

	s, _ := e.svc.Login(ctx, "admin@pei.demo", "Demo2026!", meta)
	e.advance(7*24*time.Hour + time.Second)
	_, err = e.svc.Refresh(ctx, s.RefreshToken, meta)
	assertErr(t, err, http.StatusUnauthorized, "")

	e.advance(-(7*24*time.Hour + time.Second))
	s, _ = e.svc.Login(ctx, "evaluador1@pei.demo", "Demo2026!", meta)
	e.store.users[docenteID].Activo = false
	_, err = e.svc.Refresh(ctx, s.RefreshToken, meta)
	assertErr(t, err, http.StatusUnauthorized, "")
	if e.store.activeTokens(docenteID) != 0 {
		t.Error("una cuenta desactivada no debe conservar sesiones")
	}
}

func TestLogoutAndLogoutAll(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	s1, _ := e.svc.Login(ctx, "admin@pei.demo", "Demo2026!", meta)
	_, _ = e.svc.Login(ctx, "admin@pei.demo", "Demo2026!", meta)

	if err := e.svc.Logout(ctx, s1.RefreshToken, meta); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Logout(ctx, s1.RefreshToken, meta); err != nil {
		t.Errorf("logout debe ser idempotente: %v", err)
	}
	if e.store.activeTokens(adminID) != 1 {
		t.Errorf("logout debe cerrar solo esa sesión")
	}
	last := e.store.audits[len(e.store.audits)-1]
	if last.Action != "logout" || last.Actor.Email != "admin@pei.demo" || last.Actor.Rol != RolAdministrador {
		t.Errorf("el evento de logout debe identificar al usuario: %+v", last.Actor)
	}

	n, err := e.svc.LogoutAll(ctx, Principal{UserID: adminID, Email: "admin@pei.demo", Rol: RolAdministrador}, meta)
	if err != nil || n != 1 || e.store.activeTokens(adminID) != 0 {
		t.Errorf("LogoutAll: n=%d err=%v activas=%d", n, err, e.store.activeTokens(adminID))
	}
}

func TestChangePassword(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.store.users[docenteID].MustChangePass = true
	old, _ := e.svc.Login(ctx, "evaluador1@pei.demo", "Demo2026!", meta)
	if !old.User.MustChangePass {
		t.Fatal("el perfil debe indicar debe_cambiar_password")
	}
	p := Principal{UserID: docenteID, Rol: RolDocente, Email: "evaluador1@pei.demo"}

	// Validaciones
	_, err := e.svc.ChangePassword(ctx, p, "Demo2026!", "corta", meta)
	assertErr(t, err, http.StatusUnprocessableEntity, apperr.CodeValidation)
	_, err = e.svc.ChangePassword(ctx, p, "Igual#Clave2026", "Igual#Clave2026", meta)
	if ae := assertErr(t, err, http.StatusUnprocessableEntity, apperr.CodeValidation); !strings.Contains(ae.Details.(map[string]string)["password_nueva"], "distinta") {
		t.Errorf("misma contraseña: %v", ae.Details)
	}
	_, err = e.svc.ChangePassword(ctx, p, "Demo2026!", "Evaluador1#2026", meta)
	if ae := assertErr(t, err, http.StatusUnprocessableEntity, apperr.CodeValidation); !strings.Contains(ae.Details.(map[string]string)["password_nueva"], "correo") {
		t.Errorf("contraseña con el correo: %v", ae.Details)
	}
	_, err = e.svc.ChangePassword(ctx, p, "incorrecta9", "NuevaClave2026!", meta)
	ae := assertErr(t, err, http.StatusUnprocessableEntity, apperr.CodeValidation)
	if ae.Details.(map[string]string)["password_actual"] == "" {
		t.Errorf("detalles = %v", ae.Details)
	}

	s, err := e.svc.ChangePassword(ctx, p, "Demo2026!", "NuevaClave2026!", meta)
	if err != nil {
		t.Fatal(err)
	}
	if s.User.MustChangePass {
		t.Error("tras cambiarla, debe_cambiar_password debe quedar en false")
	}
	if _, err := e.svc.Refresh(ctx, old.RefreshToken, meta); err == nil {
		t.Error("las sesiones anteriores deben cerrarse al cambiar la contraseña")
	}
	if _, err := e.svc.Login(ctx, "evaluador1@pei.demo", "NuevaClave2026!", meta); err != nil {
		t.Errorf("debe entrar con la contraseña nueva: %v", err)
	}
}

func TestUpdateProfile(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	p := Principal{UserID: docenteID, Rol: RolDocente}
	nombre := "  Roberto Carlos "
	foto := "https://example.org/foto.jpg"

	prof, err := e.svc.UpdateProfile(ctx, p, ProfileInput{Nombre: &nombre, FotoURLSet: true, FotoURL: &foto}, meta)
	if err != nil {
		t.Fatal(err)
	}
	if prof.Nombre != "Roberto Carlos" || prof.FotoURL == nil || *prof.FotoURL != foto || prof.Apellido != "Sánchez" {
		t.Errorf("perfil = %+v", prof)
	}

	// null borra la foto
	prof, _ = e.svc.UpdateProfile(ctx, p, ProfileInput{FotoURLSet: true}, meta)
	if prof.FotoURL != nil {
		t.Error("foto_url null debe borrar la foto")
	}

	bad := "javascript:alert(1)"
	_, err = e.svc.UpdateProfile(ctx, p, ProfileInput{FotoURLSet: true, FotoURL: &bad}, meta)
	assertErr(t, err, http.StatusUnprocessableEntity, apperr.CodeValidation)
	_, err = e.svc.UpdateProfile(ctx, p, ProfileInput{}, meta)
	assertErr(t, err, http.StatusUnprocessableEntity, apperr.CodeValidation)

	if n := len(e.store.audits); n != 2 {
		t.Errorf("se esperaban 2 eventos de auditoría (solo los cambios válidos), hay %d", n)
	}
}
