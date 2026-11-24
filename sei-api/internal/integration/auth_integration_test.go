//go:build integration

package integration

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sei-api/internal/auth"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
	"sei-api/internal/server"
)

// Estas pruebas usan los usuarios de pei_datos_demo.sql (contraseña Demo2026!).
//
// A diferencia de las de infraestructura, SÍ dejan rastro normal de uso:
// sesiones en tokens_refresh (revocadas al final) y eventos en bitacora.
// Los intentos fallidos se restablecen con el login correcto posterior.

const demoPassword = "Demo2026!"

func demoUserExists(t *testing.T, email string) {
	t.Helper()
	var id int64
	err := db.QueryRowContext(ctx(t), "SELECT id FROM usuarios WHERE email = ?", email).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		t.Skipf("no existe %s: carga pei_datos_demo.sql", email)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func apiServer(t *testing.T) *httptest.Server {
	t.Helper()
	tokens := auth.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.Issuer, cfg.Auth.Audience, cfg.Auth.AccessTTL)
	svc, err := auth.NewService(auth.MySQLStore{DB: db}, tokens, auth.BcryptHasher{Cost: cfg.Auth.BcryptCost},
		auth.Options{RefreshTTL: cfg.Auth.RefreshTTL, MaxFailedLogins: cfg.Auth.MaxFailedLogins, LockoutDuration: cfg.Auth.LockoutDuration})
	if err != nil {
		t.Fatal(err)
	}
	h := auth.NewHandler(svc, auth.NewGuard(tokens, log), httpx.NewRateLimiter(1000), log)
	hs := health.New("integration", cfg.Env, 0, false)
	srv := httptest.NewServer(server.NewRouter(server.Deps{Config: cfg, Log: log, Health: hs, Modules: []server.Module{h}}))
	t.Cleanup(srv.Close)
	return srv
}

func call(t *testing.T, srv *httptest.Server, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var b bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&b).Encode(body)
	}
	req, _ := http.NewRequest(method, srv.URL+path, &b)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// Las constantes de permisos del código deben coincidir con la tabla permisos.
func TestPermissionCatalogMatchesDB(t *testing.T) {
	rows, err := db.QueryContext(ctx(t), "SELECT nombre, bit_mask FROM permisos")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	inDB := map[string]uint64{}
	for rows.Next() {
		var n string
		var m uint64
		if err := rows.Scan(&n, &m); err != nil {
			t.Fatal(err)
		}
		inDB[n] = m
	}
	if len(inDB) != len(auth.PermissionNames) {
		t.Errorf("la base tiene %d permisos y el código %d", len(inDB), len(auth.PermissionNames))
	}
	for p, name := range auth.PermissionNames {
		if inDB[name] != uint64(p) {
			t.Errorf("%s: base=%d código=%d", name, inDB[name], p)
		}
	}
}

// Los permisos efectivos de cada rol deben seguir la migración 0004 (RN-09, Manual 8.4).
func TestRoleGrants(t *testing.T) {
	want := map[string]struct{ has, lacks []auth.Permission }{
		auth.RolAdministrador: {has: []auth.Permission{auth.PermUsuariosGestionar, auth.PermReportesVer, auth.PermProyectosRegistrar}},
		auth.RolCoordinador: {has: []auth.Permission{auth.PermEventosGestionar, auth.PermProyectosRegistrar, auth.PermEvaluadoresAsignar},
			lacks: []auth.Permission{auth.PermUsuariosGestionar}},
		auth.RolDocente:    {has: []auth.Permission{auth.PermEvaluacionesCapturar}, lacks: []auth.Permission{auth.PermProyectosRegistrar}},
		auth.RolEstudiante: {lacks: []auth.Permission{auth.PermProyectosRegistrar, auth.PermEvaluacionesCapturar}},
	}
	for rol, w := range want {
		var g uint64
		err := db.QueryRowContext(ctx(t), `
			SELECT COALESCE(BIT_OR(p.bit_mask), 0) FROM permisos p
			JOIN rol_permisos rp ON rp.permiso_id = p.id JOIN roles r ON r.id = rp.rol_id
			WHERE r.nombre = ?`, rol).Scan(&g)
		if err != nil {
			t.Fatal(err)
		}
		gr := auth.Grants(g)
		for _, p := range w.has {
			if !gr.Has(p) {
				t.Errorf("%s debería tener %s", rol, auth.PermissionNames[p])
			}
		}
		for _, p := range w.lacks {
			if gr.Has(p) {
				t.Errorf("%s NO debería tener %s", rol, auth.PermissionNames[p])
			}
		}
	}
}

// Flujo completo con bcrypt real y los usuarios de demostración.
func TestAuthFlowWithDemoUser(t *testing.T) {
	demoUserExists(t, "organizador@pei.demo")
	srv := apiServer(t)

	// 1. Contraseña incorrecta
	code, body := call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": "organizador@pei.demo", "password": "incorrecta1"})
	if code != http.StatusUnauthorized {
		t.Fatalf("contraseña incorrecta: %d %v", code, body)
	}

	// 2. Login correcto (hash $2b$ de pei_datos_demo.sql con bcrypt real)
	code, body = call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": "Organizador@PEI.demo", "password": demoPassword})
	if code != http.StatusOK {
		t.Fatalf("login: %d %v", code, body)
	}
	access, _ := body["access_token"].(string)
	refresh, _ := body["refresh_token"].(string)
	user, _ := body["usuario"].(map[string]any)
	if access == "" || refresh == "" || user["rol"] != auth.RolCoordinador {
		t.Fatalf("respuesta de login: %v", body)
	}
	t.Logf("login como %s %s, rol %s, permisos %v", user["nombre"], user["apellido"], user["rol"], user["permisos"])

	var intentos int
	if err := db.QueryRowContext(ctx(t), "SELECT intentos_fallidos FROM usuarios WHERE email = 'organizador@pei.demo'").Scan(&intentos); err != nil {
		t.Fatal(err)
	}
	if intentos != 0 {
		t.Errorf("el login correcto debe reiniciar intentos_fallidos, hay %d", intentos)
	}

	// 3. /auth/me con el access token
	if code, body = call(t, srv, "GET", "/api/v1/auth/me", access, nil); code != http.StatusOK || body["email"] != "organizador@pei.demo" {
		t.Fatalf("/auth/me: %d %v", code, body)
	}

	// 4. Rotación
	code, body = call(t, srv, "POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": refresh})
	if code != http.StatusOK {
		t.Fatalf("refresh: %d %v", code, body)
	}
	refresh2, _ := body["refresh_token"].(string)

	// 5. Reutilizar el token viejo cierra todas las sesiones
	if code, _ = call(t, srv, "POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": refresh}); code != http.StatusUnauthorized {
		t.Errorf("reutilización: %d, se esperaba 401", code)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": refresh2}); code != http.StatusUnauthorized {
		t.Errorf("tras la reutilización, el token nuevo también debe quedar revocado: %d", code)
	}

	// 6. Auditoría: los eventos quedaron en el outbox, sin tokens ni contraseñas
	rows, err := db.QueryContext(ctx(t), `
		SELECT accion, evento_uuid, publicado_en IS NULL, CAST(contexto AS CHAR)
		FROM bitacora WHERE categoria = 'autenticacion' ORDER BY id DESC LIMIT 4`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var acciones []string
	for rows.Next() {
		var accion, uuid, contexto string
		var pendiente bool
		if err := rows.Scan(&accion, &uuid, &pendiente, &contexto); err != nil {
			t.Fatal(err)
		}
		acciones = append(acciones, accion)
		if len(uuid) != 36 || !pendiente {
			t.Errorf("%s: uuid=%q pendiente=%v", accion, uuid, pendiente)
		}
		for _, secreto := range []string{refresh, refresh2, access, demoPassword} {
			if strings.Contains(contexto, secreto) {
				t.Errorf("la auditoría de %s contiene un secreto", accion)
			}
		}
	}
	t.Logf("últimos eventos de autenticación: %v", acciones)
	if len(acciones) < 3 || acciones[0] != "refresh_reutilizado" {
		t.Errorf("se esperaba refresh_reutilizado como último evento: %v", acciones)
	}
}

// Un docente no puede usar rutas de coordinador; el backend lo comprueba sin depender del frontend.
func TestRBACWithRealTokens(t *testing.T) {
	demoUserExists(t, "evaluador1@pei.demo")
	srv := apiServer(t)
	code, body := call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": "evaluador1@pei.demo", "password": demoPassword})
	if code != http.StatusOK {
		t.Fatalf("login: %d %v", code, body)
	}
	access := body["access_token"].(string)
	refresh := body["refresh_token"].(string)
	user := body["usuario"].(map[string]any)
	if user["rol"] != auth.RolDocente {
		t.Errorf("rol = %v, se esperaba docente (migración 0004)", user["rol"])
	}

	if code, body = call(t, srv, "GET", "/api/v1/auth/me", access, nil); code != http.StatusOK || body["rol"] != auth.RolDocente {
		t.Errorf("/auth/me con token válido: %d %v", code, body)
	}
	if code, _ = call(t, srv, "GET", "/api/v1/auth/me", "token.invalido.x", nil); code != http.StatusUnauthorized {
		t.Errorf("token inválido: %d", code)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/logout", "", map[string]string{"refresh_token": refresh}); code != http.StatusNoContent {
		t.Errorf("logout: %d", code)
	}
}
