package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"sei-api/api"
	"sei-api/internal/audit"
	"sei-api/internal/auditapi"
	"sei-api/internal/auth"
	"sei-api/internal/catalogos"
	"sei-api/internal/config"
	"sei-api/internal/enlaces"
	"sei-api/internal/evaluaciones"
	"sei-api/internal/eventos"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
	"sei-api/internal/proyectos"
	"sei-api/internal/recuperacion"
	"sei-api/internal/resultados"
	"sei-api/internal/rubricas"
	"sei-api/internal/server"
	"sei-api/internal/usuarios"
)

// regla dice quién puede entrar a una ruta.
type regla struct {
	publica   bool              // sin sesión
	pendiente bool              // permitida aunque deba cambiar la contraseña temporal
	todos     []auth.Permission // exige todos (vacío = cualquier sesión)
	alguno    []auth.Permission // exige al menos uno
}

func (r regla) permite(g auth.Grants) bool {
	if len(r.alguno) > 0 && !g.HasAny(r.alguno...) {
		return false
	}
	return g.Has(r.todos...)
}

var (
	publica   = regla{publica: true}
	sesion    = regla{}
	pend      = regla{pendiente: true}
	con       = func(p ...auth.Permission) regla { return regla{todos: p} }
	cualquier = func(p ...auth.Permission) regla { return regla{alguno: p} }
)

// matriz es la tabla de permisos de TODA la API (Manual de usuario, RN-09, RN-10).
// TestRBACMatrixCoversOpenAPI exige que cada operación de openapi.yaml esté aquí.
var matriz = map[string]regla{
	// Autenticación y recuperación
	"POST /api/v1/auth/login":       publica,
	"POST /api/v1/auth/refresh":     publica,
	"POST /api/v1/auth/logout":      publica,
	"POST /api/v1/auth/logout-all":  pend,
	"GET /api/v1/auth/me":           pend,
	"PATCH /api/v1/auth/me":         sesion,
	"PUT /api/v1/auth/password":     pend,
	"GET /api/v1/auth/permisos":     pend,
	"POST /api/v1/auth/enlace":      publica,
	"POST /api/v1/auth/recuperar":   publica,
	"POST /api/v1/auth/restablecer": publica,
	// Auditoría
	"GET /api/v1/auditoria":                con(auth.PermReportesVer),
	"GET /api/v1/proyectos/{id}/historial": con(auth.PermReportesVer),
	// Usuarios
	"GET /api/v1/usuarios":                         con(auth.PermUsuariosGestionar),
	"POST /api/v1/usuarios":                        con(auth.PermUsuariosGestionar),
	"GET /api/v1/usuarios/{id}":                    con(auth.PermUsuariosGestionar),
	"PATCH /api/v1/usuarios/{id}":                  con(auth.PermUsuariosGestionar),
	"PATCH /api/v1/usuarios/{id}/estado":           con(auth.PermUsuariosGestionar),
	"POST /api/v1/usuarios/{id}/password-temporal": con(auth.PermUsuariosGestionar),
	"PUT /api/v1/usuarios/{id}/permisos":           con(auth.PermUsuariosGestionar),
	"GET /api/v1/roles":                            sesion,
	"PUT /api/v1/roles/{id}/permisos":              con(auth.PermUsuariosGestionar),
	"GET /api/v1/estudiantes":                      cualquier(auth.PermUsuariosGestionar, auth.PermProyectosRegistrar),
	"POST /api/v1/estudiantes":                     con(auth.PermUsuariosGestionar),
	"GET /api/v1/estudiantes/{id}":                 cualquier(auth.PermUsuariosGestionar, auth.PermProyectosRegistrar),
	"PATCH /api/v1/estudiantes/{id}":               con(auth.PermUsuariosGestionar),
	"GET /api/v1/evaluadores":                      cualquier(auth.PermUsuariosGestionar, auth.PermEvaluadoresAsignar),
	"POST /api/v1/evaluadores":                     con(auth.PermUsuariosGestionar),
	"GET /api/v1/evaluadores/{id}":                 cualquier(auth.PermUsuariosGestionar, auth.PermEvaluadoresAsignar),
	"PATCH /api/v1/evaluadores/{id}":               con(auth.PermUsuariosGestionar),
	// Catálogos
	"GET /api/v1/carreras":               sesion,
	"POST /api/v1/carreras":              con(auth.PermCatalogosGestionar),
	"GET /api/v1/carreras/{id}":          sesion,
	"PATCH /api/v1/carreras/{id}":        con(auth.PermCatalogosGestionar),
	"GET /api/v1/grupos":                 sesion,
	"POST /api/v1/grupos":                con(auth.PermCatalogosGestionar),
	"GET /api/v1/grupos/{id}":            sesion,
	"PATCH /api/v1/grupos/{id}":          con(auth.PermCatalogosGestionar),
	"GET /api/v1/ods":                    publica,
	"GET /api/v1/ods/{numero}/proyectos": publica,
	// Eventos y convocatorias
	"GET /api/v1/eventos":                                publica,
	"POST /api/v1/eventos":                               con(auth.PermEventosGestionar),
	"GET /api/v1/eventos/{id}":                           publica,
	"PATCH /api/v1/eventos/{id}":                         con(auth.PermEventosGestionar),
	"DELETE /api/v1/eventos/{id}":                        con(auth.PermEventosGestionar),
	"PATCH /api/v1/eventos/{id}/estado":                  con(auth.PermEventosGestionar),
	"GET /api/v1/eventos/{id}/convocatoria":              publica,
	"PUT /api/v1/eventos/{id}/convocatoria":              con(auth.PermEventosGestionar),
	"POST /api/v1/eventos/{id}/convocatoria/publicar":    con(auth.PermEventosGestionar),
	"POST /api/v1/eventos/{id}/convocatoria/despublicar": con(auth.PermEventosGestionar),
	// Proyectos y evidencias
	"POST /api/v1/eventos/{id}/proyectos":    con(auth.PermProyectosRegistrar),
	"POST /api/v1/eventos/{id}/preseleccion": con(auth.PermProyectosCambiarEstatus),
	"GET /api/v1/proyectos":                  sesion,
	"GET /api/v1/proyectos/{id}":             sesion,
	"PATCH /api/v1/proyectos/{id}":           con(auth.PermProyectosRegistrar),
	"DELETE /api/v1/proyectos/{id}":          con(auth.PermProyectosRegistrar),
	"PUT /api/v1/proyectos/{id}/integrantes": con(auth.PermProyectosRegistrar),
	"PUT /api/v1/proyectos/{id}/ods":         con(auth.PermProyectosRegistrar),
	"PATCH /api/v1/proyectos/{id}/estatus":   con(auth.PermProyectosCambiarEstatus),
	"GET /api/v1/proyectos/{id}/evidencias":  sesion,
	"POST /api/v1/proyectos/{id}/evidencias": con(auth.PermProyectosRegistrar),
	"GET /api/v1/evidencias/{id}/archivo":    sesion,
	"DELETE /api/v1/evidencias/{id}":         con(auth.PermProyectosRegistrar),
	// Rúbricas
	"GET /api/v1/eventos/{id}/rubricas":      cualquier(auth.PermRubricasGestionar, auth.PermEvaluacionesCapturar),
	"POST /api/v1/eventos/{id}/rubricas":     con(auth.PermRubricasGestionar),
	"GET /api/v1/rubricas/{id}":              cualquier(auth.PermRubricasGestionar, auth.PermEvaluacionesCapturar),
	"PATCH /api/v1/rubricas/{id}":            con(auth.PermRubricasGestionar),
	"DELETE /api/v1/rubricas/{id}":           con(auth.PermRubricasGestionar),
	"PUT /api/v1/rubricas/{id}/criterios":    con(auth.PermRubricasGestionar),
	"POST /api/v1/rubricas/{id}/publicar":    con(auth.PermRubricasGestionar),
	"POST /api/v1/rubricas/{id}/despublicar": con(auth.PermRubricasGestionar),
	// Asignaciones, enlaces y evaluaciones
	"GET /api/v1/eventos/{id}/asignaciones":    con(auth.PermEvaluadoresAsignar),
	"POST /api/v1/eventos/{id}/asignaciones":   con(auth.PermEvaluadoresAsignar),
	"DELETE /api/v1/asignaciones/{id}":         con(auth.PermEvaluadoresAsignar),
	"GET /api/v1/eventos/{id}/enlaces":         con(auth.PermEvaluadoresAsignar),
	"POST /api/v1/eventos/{id}/enlaces":        con(auth.PermEvaluadoresAsignar),
	"DELETE /api/v1/enlaces/{id}":              con(auth.PermEvaluadoresAsignar),
	"GET /api/v1/mis-evaluaciones":             con(auth.PermEvaluacionesCapturar),
	"GET /api/v1/proyectos/{id}/evaluaciones":  cualquier(auth.PermProyectosVerTodos, auth.PermEvaluacionesCapturar),
	"POST /api/v1/proyectos/{id}/evaluaciones": con(auth.PermEvaluacionesCapturar),
	"GET /api/v1/evaluaciones/{id}":            cualquier(auth.PermProyectosVerTodos, auth.PermEvaluacionesCapturar),
	"PUT /api/v1/evaluaciones/{id}/detalles":   con(auth.PermEvaluacionesCapturar),
	"POST /api/v1/evaluaciones/{id}/completar": con(auth.PermEvaluacionesCapturar),
	"POST /api/v1/evaluaciones/{id}/reabrir":   cualquier(auth.PermEvaluacionesCapturar, auth.PermEvaluadoresAsignar),
	// Resultados y reportes
	"GET /api/v1/eventos/{id}/ranking":                   cualquier(auth.PermReportesVer, auth.PermResultadosPublicar),
	"GET /api/v1/eventos/{id}/resultados":                publica,
	"PUT /api/v1/eventos/{id}/resultados":                con(auth.PermResultadosPublicar),
	"POST /api/v1/eventos/{id}/resultados/desde-ranking": con(auth.PermResultadosPublicar),
	"POST /api/v1/eventos/{id}/resultados/publicar":      con(auth.PermResultadosPublicar),
	"POST /api/v1/eventos/{id}/resultados/despublicar":   con(auth.PermResultadosPublicar),
	"GET /api/v1/eventos/{id}/estadisticas":              con(auth.PermReportesVer),
	// Sistema
	"GET /health":      publica,
	"GET /health/live": publica,
}

// Permisos de cada rol según la migración 0004 (TestRoleGrants los compara con MySQL).
var roles = map[string]auth.Grants{
	auth.RolAdministrador: auth.Grants(1<<11 - 1),
	auth.RolCoordinador: auth.Grants(auth.PermEventosGestionar | auth.PermRubricasGestionar | auth.PermEvaluadoresAsignar |
		auth.PermProyectosRegistrar | auth.PermProyectosVerTodos | auth.PermProyectosCambiarEstatus |
		auth.PermResultadosPublicar | auth.PermReportesVer),
	auth.RolDocente:    auth.Grants(auth.PermEvaluacionesCapturar),
	auth.RolEstudiante: 0,
}

func fullRouter(t *testing.T) (http.Handler, *auth.TokenManager) {
	t.Helper()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("0123456789abcdef0123456789abcdef-secreto", "sei-api", "pei", time.Hour)
	guard := auth.NewGuard(tm, quiet)
	lim := func() *httpx.RateLimiter { return httpx.NewRateLimiter(1 << 20) }
	h := server.NewRouter(server.Deps{
		Config: config.Config{}, Log: quiet, Health: health.New("t", "test", time.Second, false),
		Modules: []server.Module{
			auth.NewHandler(nil, guard, lim(), quiet),
			auditapi.NewHandler(audit.NewQueryService(nil, nil, nil, quiet), guard, quiet),
			catalogos.NewHandler(catalogos.Service{}, guard, quiet),
			usuarios.NewHandler(usuarios.Service{}, guard, quiet),
			eventos.NewHandler(eventos.Service{}, guard, quiet),
			proyectos.NewHandler(proyectos.Service{}, guard, quiet),
			rubricas.NewHandler(rubricas.Service{}, guard, quiet),
			evaluaciones.NewHandler(evaluaciones.Service{}, guard, quiet),
			enlaces.NewHandler(enlaces.Service{Tokens: tm}, guard, lim(), quiet),
			resultados.NewHandler(resultados.Service{}, guard, quiet),
			recuperacion.NewHandler(recuperacion.Service{}, lim(), quiet),
		},
	})
	return h, tm
}

func concreto(path string) string {
	return strings.NewReplacer("{id}", "1", "{numero}", "6").Replace(path)
}

// TestRBACMatrix recorre TODAS las rutas con cada rol. No hay base de datos: una petición
// permitida llega al manejador y termina en validación o en un 500 recuperado; lo que se
// comprueba es solo la decisión de acceso (401 sin sesión, 403 sin permiso).
func TestRBACMatrix(t *testing.T) {
	h, tm := fullRouter(t)
	tokens := map[string]string{}
	for rol, g := range roles {
		tokens[rol], _, _ = tm.Issue(99, rol+"@pei.test", rol, g, false)
	}
	temporal, _, _ := tm.Issue(98, "nuevo@pei.test", auth.RolAdministrador, roles[auth.RolAdministrador], true)

	do := func(method, path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, concreto(path), strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	revisadas := 0
	for op, r := range matriz {
		method, path, _ := strings.Cut(op, " ")
		// Sin sesión
		code := do(method, path, "").Code
		switch {
		case r.publica && (code == 401 || code == 403 || code == 404 || code == 405):
			t.Errorf("%s es pública pero respondió %d sin sesión", op, code)
		case !r.publica && code != 401:
			t.Errorf("%s sin sesión: %d, se esperaba 401", op, code)
		}
		if r.publica {
			revisadas++
			continue
		}
		// Cada rol
		for rol, g := range roles {
			code := do(method, path, tokens[rol]).Code
			if r.permite(g) && (code == 401 || code == 403) {
				t.Errorf("%s como %s: %d, debería tener acceso", op, rol, code)
			}
			if !r.permite(g) && code != 403 {
				t.Errorf("%s como %s: %d, se esperaba 403", op, rol, code)
			}
		}
		// Contraseña temporal pendiente: solo perfil, cambio de contraseña y cerrar sesiones.
		rec := do(method, path, temporal)
		if r.pendiente && (rec.Code == 401 || rec.Code == 403) {
			t.Errorf("%s con contraseña temporal: %d, debería permitirse", op, rec.Code)
		}
		if !r.pendiente && (rec.Code != 403 || !strings.Contains(rec.Body.String(), apperrCodePasswordChg)) {
			t.Errorf("%s con contraseña temporal: %d %s, se esperaba 403 cambio_password_requerido", op, rec.Code, rec.Body.String())
		}
		revisadas++
	}
	t.Logf("%d operaciones revisadas con %d roles, sin sesión y con contraseña temporal", revisadas, len(roles))
}

const apperrCodePasswordChg = "cambio_password_requerido"

// TestRBACMatrixCoversOpenAPI exige que la matriz y la documentación tengan las mismas
// operaciones: una ruta nueva no puede quedar sin su regla de permisos.
func TestRBACMatrixCoversOpenAPI(t *testing.T) {
	pathRe := regexp.MustCompile(`^  (/[^:\s]+):\s*$`)
	opRe := regexp.MustCompile(`^    (get|post|put|patch|delete):\s*$`)
	doc := map[string]bool{}
	cur := ""
	inPaths := false
	for _, line := range strings.Split(strings.ReplaceAll(string(api.OpenAPI), "\r\n", "\n"), "\n") {
		switch {
		case line == "paths:":
			inPaths = true
		case inPaths && len(line) > 0 && line[0] != ' ' && line[0] != '#':
			inPaths = false
		case inPaths && pathRe.MatchString(line):
			cur = pathRe.FindStringSubmatch(line)[1]
		case inPaths && cur != "" && opRe.MatchString(line):
			doc[strings.ToUpper(opRe.FindStringSubmatch(line)[1])+" "+cur] = true
		}
	}
	if len(doc) < 50 {
		t.Fatalf("solo se leyeron %d operaciones de openapi.yaml: revisa el formato", len(doc))
	}
	var faltan, sobran []string
	for op := range doc {
		if _, ok := matriz[op]; !ok {
			faltan = append(faltan, op)
		}
	}
	for op := range matriz {
		if !doc[op] {
			sobran = append(sobran, op)
		}
	}
	sort.Strings(faltan)
	sort.Strings(sobran)
	if len(faltan) > 0 {
		t.Errorf("operaciones documentadas sin regla en la matriz: %v", faltan)
	}
	if len(sobran) > 0 {
		t.Errorf("reglas de la matriz que no están en openapi.yaml: %v", sobran)
	}
	t.Logf("openapi.yaml y la matriz coinciden: %d operaciones", len(doc))
}
