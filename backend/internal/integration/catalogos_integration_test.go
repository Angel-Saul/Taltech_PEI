//go:build integration

package integration

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"sei-api/internal/audit"
	"sei-api/internal/auditapi"
	"sei-api/internal/auth"
	"sei-api/internal/catalogos"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
	"sei-api/internal/platform/mongodb"
	"sei-api/internal/server"
	"sei-api/internal/usuarios"
)

// Estas pruebas crean registros reales (con un sufijo aleatorio) y los BORRAN al terminar,
// aunque fallen. Quedan sus eventos en bitacora/MongoDB, como cualquier acción auditada.

func fullAPI(t *testing.T) *httptest.Server {
	t.Helper()
	tokens := auth.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.Issuer, cfg.Auth.Audience, cfg.Auth.AccessTTL)
	hasher := auth.BcryptHasher{Cost: cfg.Auth.BcryptCost}
	authSvc, err := auth.NewService(auth.MySQLStore{DB: db}, tokens, hasher, auth.Options{
		RefreshTTL: cfg.Auth.RefreshTTL, MaxFailedLogins: cfg.Auth.MaxFailedLogins, LockoutDuration: cfg.Auth.LockoutDuration})
	if err != nil {
		t.Fatal(err)
	}
	guard := auth.NewGuard(tokens, log)
	outbox := audit.MySQLOutbox{DB: db}
	srv := httptest.NewServer(server.NewRouter(server.Deps{
		Config: cfg, Log: log, Health: health.New("integration", cfg.Env, 0, false),
		Modules: []server.Module{
			auth.NewHandler(authSvc, guard, httpx.NewRateLimiter(1000), log),
			auditapi.NewHandler(audit.NewQueryService(mongodb.NewAuditStore(mdb), outbox, outbox, log), guard, log),
			catalogos.NewHandler(catalogos.Service{DB: db}, guard, log),
			usuarios.NewHandler(usuarios.Service{DB: db, Hasher: hasher}, guard, log),
		},
	}))
	t.Cleanup(srv.Close)
	return srv
}

func loginAs(t *testing.T, srv *httptest.Server, email, password string) (string, map[string]any) {
	t.Helper()
	code, body := call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": password})
	if code != http.StatusOK {
		t.Fatalf("login %s: %d %v", email, code, body)
	}
	return body["access_token"].(string), body["usuario"].(map[string]any)
}

func num(v any) int64 { return int64(v.(float64)) }

// cleanup borra lo creado por la prueba, en orden de dependencias.
func cleanup(t *testing.T, userIDs *[]int64, grupoIDs *[]int64, carreraIDs *[]int64) {
	t.Cleanup(func() {
		c := context.Background()
		for _, id := range *userIDs {
			for _, q := range []string{
				"DELETE FROM estudiantes WHERE usuario_id = ?",
				"DELETE FROM evaluadores WHERE usuario_id = ?",
				"DELETE FROM usuario_permisos WHERE usuario_id = ?",
				"DELETE FROM tokens_refresh WHERE usuario_id = ?",
				"DELETE FROM usuarios WHERE id = ?",
			} {
				if _, err := db.ExecContext(c, q, id); err != nil {
					t.Errorf("limpieza (%s, %d): %v", q, id, err)
				}
			}
		}
		for _, id := range *grupoIDs {
			if _, err := db.ExecContext(c, "DELETE FROM grupos WHERE id = ?", id); err != nil {
				t.Errorf("limpieza grupo %d: %v", id, err)
			}
		}
		for _, id := range *carreraIDs {
			if _, err := db.ExecContext(c, "DELETE FROM carreras WHERE id = ?", id); err != nil {
				t.Errorf("limpieza carrera %d: %v", id, err)
			}
		}
		t.Logf("limpieza: %d usuarios, %d grupos y %d carreras de prueba eliminados", len(*userIDs), len(*grupoIDs), len(*carreraIDs))
	})
}

func TestCatalogosFlow(t *testing.T) {
	demoUserExists(t, "admin@pei.demo")
	srv := fullAPI(t)
	admin, adminUser := loginAs(t, srv, "admin@pei.demo", demoPassword)
	sfx := fmt.Sprintf("%04d", rand.IntN(10000))

	var users, grupos, carreras []int64
	cleanup(t, &users, &grupos, &carreras)

	// 1. Carrera
	code, body := call(t, srv, "POST", "/api/v1/carreras", admin, map[string]string{
		"nombre": "Carrera de prueba " + sfx, "siglas": "zt" + sfx})
	if code != http.StatusCreated || body["siglas"] != "ZT"+sfx || body["activa"] != true {
		t.Fatalf("crear carrera: %d %v", code, body)
	}
	carreraID := num(body["id"])
	carreras = append(carreras, carreraID)

	code, body = call(t, srv, "POST", "/api/v1/carreras", admin, map[string]string{
		"nombre": "Otra carrera " + sfx, "siglas": "ZT" + sfx})
	if code != http.StatusConflict || body["error"].(map[string]any)["detalles"].(map[string]any)["siglas"] == nil {
		t.Errorf("siglas duplicadas: %d %v", code, body)
	}

	// 2. Grupo
	code, body = call(t, srv, "POST", "/api/v1/grupos", admin, map[string]any{
		"nombre": "zt-1a", "cuatrimestre": 1, "periodo": "2026-3", "carrera_id": carreraID})
	if code != http.StatusCreated || body["nombre"] != "ZT-1A" || body["carrera_siglas"] != "ZT"+sfx {
		t.Fatalf("crear grupo: %d %v", code, body)
	}
	grupoID := num(body["id"])
	grupos = append(grupos, grupoID)

	if code, _ = call(t, srv, "POST", "/api/v1/grupos", admin, map[string]any{
		"nombre": "ZT-1A", "cuatrimestre": 1, "periodo": "2026-3", "carrera_id": carreraID}); code != http.StatusConflict {
		t.Errorf("grupo duplicado: %d", code)
	}
	if code, body = call(t, srv, "GET", fmt.Sprintf("/api/v1/grupos?carrera_id=%d", carreraID), admin, nil); code != 200 || num(body["total"]) != 1 {
		t.Errorf("listar grupos: %d %v", code, body)
	}

	// 3. Estudiante con contraseña temporal generada
	code, body = call(t, srv, "POST", "/api/v1/estudiantes", admin, map[string]any{
		"nombre": "Ana", "apellido": "Prueba", "email": "ana.prueba" + sfx + "@utxj.test",
		"matricula": "zt" + sfx + "01", "grupo_id": grupoID})
	if code != http.StatusCreated {
		t.Fatalf("crear estudiante: %d %v", code, body)
	}
	estUser := body["usuario"].(map[string]any)
	estID := num(estUser["id"])
	users = append(users, estID)
	tempPass, _ := body["password_temporal"].(string)
	if len(tempPass) != 12 || estUser["rol"] != "estudiante" || estUser["debe_cambiar_password"] != true {
		t.Fatalf("estudiante creado: %v", body)
	}
	if est := estUser["estudiante"].(map[string]any); est["matricula"] != "ZT"+sfx+"01" || num(est["grupo_id"]) != grupoID {
		t.Errorf("perfil de estudiante: %v", est)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/estudiantes", admin, map[string]any{
		"nombre": "Otro", "apellido": "Prueba", "email": "otro" + sfx + "@utxj.test",
		"matricula": "ZT" + sfx + "01", "grupo_id": grupoID}); code != http.StatusConflict {
		t.Errorf("matrícula duplicada: %d", code)
	}

	// 4. El estudiante entra con la temporal y debe cambiarla antes de usar la API
	estTok, estProfile := loginAs(t, srv, "ana.prueba"+sfx+"@utxj.test", tempPass)
	if estProfile["debe_cambiar_password"] != true {
		t.Errorf("debe_cambiar_password: %v", estProfile)
	}
	if code, body = call(t, srv, "GET", "/api/v1/carreras", estTok, nil); code != http.StatusForbidden {
		t.Errorf("con contraseña temporal no debe poder usar la API: %d %v", code, body)
	}

	// 5. Desactivar: ya no puede entrar
	if code, body = call(t, srv, "PATCH", fmt.Sprintf("/api/v1/usuarios/%d/estado", estID), admin, map[string]bool{"activo": false}); code != 200 || body["activo"] != false {
		t.Fatalf("desactivar: %d %v", code, body)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": "ana.prueba" + sfx + "@utxj.test", "password": tempPass}); code != http.StatusForbidden {
		t.Errorf("un usuario desactivado no debe entrar: %d", code)
	}

	// 6. Evaluador externo + permiso extra
	code, body = call(t, srv, "POST", "/api/v1/evaluadores", admin, map[string]any{
		"nombre": "Pat", "apellido": "Externa", "email": "pat" + sfx + "@empresa.test",
		"tipo": "externo", "institucion": "Cámara de prueba", "password_temporal": "Evaluadora2026!"})
	if code != http.StatusCreated {
		t.Fatalf("crear evaluador: %d %v", code, body)
	}
	evUser := body["usuario"].(map[string]any)
	evID := num(evUser["id"])
	users = append(users, evID)
	if evUser["rol"] != "docente" || evUser["evaluador"].(map[string]any)["tipo"] != "externo" || body["password_temporal"] != nil {
		t.Errorf("evaluador: %v (una contraseña elegida no se devuelve)", body)
	}
	code, body = call(t, srv, "PUT", fmt.Sprintf("/api/v1/usuarios/%d/permisos", evID), admin, map[string][]string{"permisos": {"reportes.ver"}})
	if code != 200 || fmt.Sprint(body["permisos_extra"]) != "[reportes.ver]" {
		t.Errorf("permisos extra: %d %v", code, body)
	}
	_, evProfile := loginAs(t, srv, "pat"+sfx+"@empresa.test", "Evaluadora2026!")
	if fmt.Sprint(evProfile["permisos"]) != "[evaluaciones.capturar reportes.ver]" {
		t.Errorf("los permisos efectivos deben sumar rol + extra: %v", evProfile["permisos"])
	}

	// 7. Protecciones del administrador
	if code, _ = call(t, srv, "PATCH", fmt.Sprintf("/api/v1/usuarios/%d/estado", num(adminUser["id"])), admin, map[string]bool{"activo": false}); code != http.StatusConflict {
		t.Errorf("el admin no debe poder desactivarse a sí mismo: %d", code)
	}
	if code, _ = call(t, srv, "PATCH", fmt.Sprintf("/api/v1/usuarios/%d", estID), admin, map[string]string{"rol": "docente"}); code != http.StatusConflict {
		t.Errorf("no se debe poder sacar a alguien del rol estudiante: %d", code)
	}

	// 8. Auditoría: la creación de la carrera quedó registrada con su estado nuevo
	var n int
	if err := db.QueryRowContext(ctx(t), `SELECT COUNT(*) FROM bitacora
		WHERE entidad = 'carreras' AND entidad_id = ? AND accion = 'crear' AND valores_nuevos IS NOT NULL`, carreraID).Scan(&n); err != nil || n != 1 {
		t.Errorf("auditoría de la carrera: n=%d err=%v", n, err)
	}
	var leak int
	_ = db.QueryRowContext(ctx(t), `SELECT COUNT(*) FROM bitacora WHERE entidad = 'usuarios' AND entidad_id IN (?, ?)
		AND (CAST(valores_nuevos AS CHAR) LIKE '%password_hash%' OR CAST(valores_nuevos AS CHAR) LIKE '%$2a$%'
		     OR CAST(valores_nuevos AS CHAR) LIKE ? OR CAST(valores_nuevos AS CHAR) LIKE ?)`,
		estID, evID, "%"+tempPass+"%", "%Evaluadora2026%").Scan(&leak)
	if leak != 0 {
		t.Errorf("la auditoría de usuarios contiene contraseñas o hashes (%d filas)", leak)
	}
}

func TestRolesAndODS(t *testing.T) {
	demoUserExists(t, "organizador@pei.demo")
	srv := fullAPI(t)
	coord, _ := loginAs(t, srv, "organizador@pei.demo", demoPassword)

	code, body := call(t, srv, "GET", "/api/v1/roles", coord, nil)
	if code != 200 {
		t.Fatalf("roles: %d %v", code, body)
	}
	roles := map[string]any{}
	for _, r := range body["items"].([]any) {
		m := r.(map[string]any)
		roles[m["nombre"].(string)] = m["permisos"]
	}
	if len(roles) != 4 || fmt.Sprint(roles["docente"]) != "[evaluaciones.capturar]" {
		t.Errorf("roles: %v", roles)
	}

	// El coordinador NO gestiona usuarios (decisión 5) pero sí ve evaluadores para asignarlos
	if code, _ = call(t, srv, "GET", "/api/v1/usuarios", coord, nil); code != http.StatusForbidden {
		t.Errorf("coordinador en /usuarios: %d", code)
	}
	if code, body = call(t, srv, "GET", "/api/v1/evaluadores", coord, nil); code != 200 || num(body["total"]) < 1 {
		t.Errorf("coordinador en /evaluadores: %d %v", code, body)
	}

	// ODS: público
	code, body = call(t, srv, "GET", "/api/v1/ods", "", nil)
	if code != 200 || len(body["items"].([]any)) != 17 {
		t.Fatalf("ods: %d", code)
	}
	code, body = call(t, srv, "GET", "/api/v1/ods/6/proyectos", "", nil)
	if code != 200 {
		t.Fatalf("ods/6/proyectos: %d %v", code, body)
	}
	t.Logf("ODS 6 (Agua limpia): %v proyecto(s) alineados", body["total"])
}
