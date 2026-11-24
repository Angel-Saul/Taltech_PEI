//go:build integration

package integration

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sei-api/internal/auth"
	"sei-api/internal/catalogos"
	"sei-api/internal/enlaces"
	"sei-api/internal/evaluaciones"
	"sei-api/internal/eventos"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
	"sei-api/internal/proyectos"
	"sei-api/internal/resultados"
	"sei-api/internal/rubricas"
	"sei-api/internal/server"
	"sei-api/internal/usuarios"
)

// apiCompleta arma el servidor con todos los módulos de negocio, incluidos los de la 3.7b y 3.8,
// más los módulos extra que pida la prueba.
func apiCompleta(t *testing.T, extra ...server.Module) *httptest.Server {
	t.Helper()
	tokens := auth.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.Issuer, cfg.Auth.Audience, cfg.Auth.AccessTTL)
	hasher := auth.BcryptHasher{Cost: cfg.Auth.BcryptCost}
	authSvc, err := auth.NewService(auth.MySQLStore{DB: db}, tokens, hasher, auth.Options{
		RefreshTTL: cfg.Auth.RefreshTTL, MaxFailedLogins: cfg.Auth.MaxFailedLogins, LockoutDuration: cfg.Auth.LockoutDuration})
	if err != nil {
		t.Fatal(err)
	}
	guard := auth.NewGuard(tokens, log)
	srv := httptest.NewServer(server.NewRouter(server.Deps{
		Config: cfg, Log: log, Health: health.New("integration", cfg.Env, 0, false),
		Modules: append([]server.Module{
			auth.NewHandler(authSvc, guard, httpx.NewRateLimiter(1000), log),
			catalogos.NewHandler(catalogos.Service{DB: db}, guard, log),
			usuarios.NewHandler(usuarios.Service{DB: db, Hasher: hasher}, guard, log),
			eventos.NewHandler(eventos.Service{DB: db, Loc: cfg.Location}, guard, log),
			proyectos.NewHandler(proyectos.Service{
				DB: db, Loc: cfg.Location,
				Storage:    proyectos.Storage{Root: t.TempDir(), MaxBytes: 1 << 20},
				Requisitos: proyectos.Requisitos{MinDescripcion: 100, RequireEvidence: true},
			}, guard, log),
			rubricas.NewHandler(rubricas.Service{DB: db}, guard, log),
			evaluaciones.NewHandler(evaluaciones.Service{DB: db}, guard, log),
			enlaces.NewHandler(enlaces.Service{DB: db, Tokens: tokens, Loc: cfg.Location}, guard, httpx.NewRateLimiter(1000), log),
			resultados.NewHandler(resultados.Service{DB: db}, guard, log),
		}, extra...),
	}))
	t.Cleanup(srv.Close)
	return srv
}

// eventoPreparado son los datos de un evento de prueba listo para evaluar.
type eventoPreparado struct {
	id        int64
	path      string
	proyectos []int64
	rubrica   map[string]any
}

// prepararEvento crea carrera, grupo, un estudiante por proyecto, un evento en curso con una
// rúbrica final publicada (un criterio de 100 con niveles 100/75/50) y los proyectos ya
// preseleccionados. ods[i] son los ODS del proyecto i. Todo se borra al terminar la prueba.
func prepararEvento(t *testing.T, srv *httptest.Server, admin, sfx string, ods [][]int) eventoPreparado {
	t.Helper()
	var users, grupos, carreras, eventosIDs []int64
	cleanup(t, &users, &grupos, &carreras)
	t.Cleanup(func() {
		c := context.Background()
		for _, ev := range eventosIDs {
			for _, q := range []string{
				"DELETE FROM resultados WHERE evento_id = ?",
				"DELETE FROM sesiones_evaluador WHERE evento_id = ?",
				"DELETE FROM evaluaciones WHERE evento_id = ?",
				"DELETE FROM evaluador_asignaciones WHERE evento_id = ?",
				"DELETE FROM rubricas WHERE evento_id = ?",
				"DELETE FROM proyecto_evidencias WHERE proyecto_id IN (SELECT id FROM proyectos WHERE evento_id = ?)",
				"DELETE FROM proyecto_ods WHERE proyecto_id IN (SELECT id FROM proyectos WHERE evento_id = ?)",
				"DELETE FROM proyecto_estudiantes WHERE evento_id = ?",
				"DELETE FROM proyectos WHERE evento_id = ?",
				"DELETE FROM eventos WHERE id = ?",
			} {
				if _, err := db.ExecContext(c, q, ev); err != nil {
					t.Errorf("limpieza (%s, %d): %v", q, ev, err)
				}
			}
		}
		t.Logf("limpieza: %d evento(s) de prueba con resultados, enlaces y evaluaciones eliminados", len(eventosIDs))
	})

	code, body := call(t, srv, "POST", "/api/v1/carreras", admin, map[string]string{"nombre": "Carrera resultados " + sfx, "siglas": "ZR" + sfx})
	if code != http.StatusCreated {
		t.Fatalf("carrera: %d %v", code, body)
	}
	carreraID := num(body["id"])
	carreras = append(carreras, carreraID)
	code, body = call(t, srv, "POST", "/api/v1/grupos", admin, map[string]any{"nombre": "ZR-1A", "cuatrimestre": 1, "periodo": "2026-3", "carrera_id": carreraID})
	if code != http.StatusCreated {
		t.Fatalf("grupo: %d %v", code, body)
	}
	grupoID := num(body["id"])
	grupos = append(grupos, grupoID)

	today := time.Now().In(cfg.Location)
	d := func(days int) string { return today.AddDate(0, 0, days).Format("2006-01-02") }
	code, body = call(t, srv, "POST", "/api/v1/eventos", admin, map[string]any{
		"nombre": "Evento resultados " + sfx, "organizador": "Pruebas", "carrera_id": carreraID,
		"fecha_inicio": d(5), "fecha_cierre": d(10), "inicio_registro": d(-1), "limite_registro": d(2)})
	if code != http.StatusCreated {
		t.Fatalf("crear evento: %d %v", code, body)
	}
	ev := eventoPreparado{id: num(body["id"])}
	eventosIDs = append(eventosIDs, ev.id)
	ev.path = fmt.Sprintf("/api/v1/eventos/%d", ev.id)

	code, body = call(t, srv, "POST", ev.path+"/rubricas", admin, map[string]any{"nombre": "Rúbrica " + sfx,
		"criterios": []any{map[string]any{"nombre": "Desempeño", "ponderacion": 100, "niveles": []map[string]any{
			{"nivel": "Excelente", "descripcion": "x", "porcentaje": 100},
			{"nivel": "Bueno", "descripcion": "x", "porcentaje": 75},
			{"nivel": "Suficiente", "descripcion": "x", "porcentaje": 50}}}}})
	if code != http.StatusCreated {
		t.Fatalf("rúbrica: %d %v", code, body)
	}
	if code, ev.rubrica = call(t, srv, "POST", fmt.Sprintf("/api/v1/rubricas/%d/publicar", num(body["id"])), admin, nil); code != 200 {
		t.Fatalf("publicar rúbrica: %d %v", code, ev.rubrica)
	}
	if code, body = call(t, srv, "PATCH", ev.path+"/estado", admin, map[string]string{"estado": "en_curso"}); code != 200 {
		t.Fatalf("publicar evento: %d %v", code, body)
	}

	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("resultados "), 200)...)
	for i, o := range ods {
		code, body = call(t, srv, "POST", "/api/v1/estudiantes", admin, map[string]any{
			"nombre": fmt.Sprintf("Res%d", i), "apellido": "Prueba", "email": fmt.Sprintf("zr%s.%d@utxj.test", sfx, i),
			"matricula": fmt.Sprintf("ZR%s%02d", sfx, i), "grupo_id": grupoID})
		if code != http.StatusCreated {
			t.Fatalf("estudiante %d: %d %v", i, code, body)
		}
		est := num(body["usuario"].(map[string]any)["id"])
		users = append(users, est)
		code, body = call(t, srv, "POST", ev.path+"/proyectos", admin, map[string]any{
			"nombre": fmt.Sprintf("Proyecto %c %s", 'A'+i, sfx), "descripcion": strings.Repeat("Descripción suficiente. ", 6),
			"grupo_id": grupoID, "integrantes": []map[string]any{{"estudiante_id": est, "es_lider": true}}, "ods": o})
		if code != http.StatusCreated {
			t.Fatalf("proyecto %d: %d %v", i, code, body)
		}
		pid := num(body["id"])
		ev.proyectos = append(ev.proyectos, pid)
		pdf = append(pdf, byte('0'+i)) // contenido distinto por proyecto
		if code, body = upload(t, srv, fmt.Sprintf("/api/v1/proyectos/%d/evidencias", pid), admin, "informe.pdf", pdf); code != http.StatusCreated {
			t.Fatalf("evidencia %d: %d %v", i, code, body)
		}
	}
	if code, body = call(t, srv, "POST", ev.path+"/preseleccion", admin, nil); code != 200 || len(body["preseleccionados"].([]any)) != len(ods) {
		t.Fatalf("preselección: %d %v", code, body)
	}
	return ev
}

// evaluar abre, califica con el nivel indicado y completa la evaluación final del evaluador.
func evaluar(t *testing.T, srv *httptest.Server, token string, ev eventoPreparado, proyectoID int64, nivel string) {
	t.Helper()
	code, body := call(t, srv, "POST", fmt.Sprintf("/api/v1/proyectos/%d/evaluaciones", proyectoID), token, nil)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("iniciar evaluación de %d: %d %v", proyectoID, code, body)
	}
	ePath := fmt.Sprintf("/api/v1/evaluaciones/%d", num(body["id"]))
	if code, body = call(t, srv, "PUT", ePath+"/detalles", token, map[string]any{"detalles": []map[string]any{
		{"criterio_id": criterioID(ev.rubrica, 0), "nivel_id": nivelID(t, ev.rubrica, 0, nivel)}}}); code != 200 {
		t.Fatalf("calificar %d: %d %v", proyectoID, code, body)
	}
	if code, body = call(t, srv, "POST", ePath+"/completar", token, nil); code != 200 {
		t.Fatalf("completar %d: %d %v", proyectoID, code, body)
	}
}

func TestEnlacesEvaluador(t *testing.T) {
	demoUserExists(t, "admin@pei.demo")
	demoUserExists(t, "evaluador2@pei.demo")
	srv := apiCompleta(t)
	admin, adminUser := loginAs(t, srv, "admin@pei.demo", demoPassword)
	_, doc2User := loginAs(t, srv, "evaluador2@pei.demo", demoPassword)
	adminID := num(adminUser["id"])
	sfx := fmt.Sprintf("%04d", rand.IntN(10000))
	ev := prepararEvento(t, srv, admin, sfx, [][]int{{4}})

	// El administrador también puede evaluar: sirve para comprobar que la sesión del enlace
	// queda restringida aunque la cuenta tenga todos los permisos.
	if code, body := call(t, srv, "POST", ev.path+"/asignaciones", admin, map[string]any{"evaluador_id": adminID}); code != http.StatusCreated {
		t.Fatalf("asignar: %d %v", code, body)
	}
	if code, body := call(t, srv, "POST", ev.path+"/enlaces", admin, map[string]any{"evaluador_id": num(doc2User["id"])}); code != http.StatusUnprocessableEntity {
		t.Errorf("enlace para un evaluador sin asignación: %d %v", code, body)
	}
	code, body := call(t, srv, "POST", ev.path+"/enlaces", admin, map[string]any{"evaluador_id": adminID, "horas": 2})
	if code != http.StatusCreated || body["token"] == nil || !strings.HasPrefix(body["ruta"].(string), "/evaluar#token=") {
		t.Fatalf("generar enlace: %d %v", code, body)
	}
	token1 := body["token"].(string)
	if exp, _ := time.Parse(time.RFC3339, body["expira_en"].(string)); time.Until(exp) > 2*time.Hour+time.Minute || time.Until(exp) < time.Hour {
		t.Errorf("vigencia del enlace: %v", body["expira_en"])
	}

	code, body = call(t, srv, "POST", "/api/v1/auth/enlace", "", map[string]string{"token": token1})
	if code != 200 || body["restringida"] != true || body["refresh_token"] != nil || num(body["evento_id"]) != ev.id {
		t.Fatalf("canjear enlace: %d %v", code, body)
	}
	if p := body["usuario"].(map[string]any)["permisos"].([]any); len(p) != 1 || p[0] != "evaluaciones.capturar" {
		t.Errorf("permisos de la sesión del enlace: %v", p)
	}
	linkSession := body["access_token"].(string)
	if code, _ = call(t, srv, "GET", fmt.Sprintf("/api/v1/mis-evaluaciones?evento_id=%d", ev.id), linkSession, nil); code != 200 {
		t.Errorf("evaluar con la sesión del enlace: %d", code)
	}
	if code, _ = call(t, srv, "GET", "/api/v1/usuarios", linkSession, nil); code != http.StatusForbidden {
		t.Errorf("la sesión del enlace administra usuarios: %d", code)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/enlace", "", map[string]string{"token": "inventado"}); code != http.StatusUnauthorized {
		t.Errorf("token inventado: %d", code)
	}

	// Un enlace nuevo revoca el anterior; revocar deja sin acceso
	code, body = call(t, srv, "POST", ev.path+"/enlaces", admin, map[string]any{"evaluador_id": adminID})
	if code != http.StatusCreated {
		t.Fatalf("segundo enlace: %d %v", code, body)
	}
	token2, enlace2 := body["token"].(string), num(body["id"])
	if code, _ = call(t, srv, "POST", "/api/v1/auth/enlace", "", map[string]string{"token": token1}); code != http.StatusUnauthorized {
		t.Errorf("el primer enlace sigue sirviendo: %d", code)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/enlace", "", map[string]string{"token": token2}); code != 200 {
		t.Errorf("segundo enlace: %d", code)
	}
	if code, _ = call(t, srv, "DELETE", fmt.Sprintf("/api/v1/enlaces/%d", enlace2), admin, nil); code != http.StatusNoContent {
		t.Errorf("revocar: %d", code)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/enlace", "", map[string]string{"token": token2}); code != http.StatusUnauthorized {
		t.Errorf("enlace revocado sigue sirviendo: %d", code)
	}
	code, body = call(t, srv, "GET", ev.path+"/enlaces", admin, nil)
	if code != 200 || len(body["items"].([]any)) != 2 {
		t.Fatalf("listar enlaces: %d %v", code, body)
	}
	for _, it := range body["items"].([]any) {
		if m := it.(map[string]any); m["vigente"] != false || m["token"] != nil {
			t.Errorf("enlace en el listado: %v", m)
		}
	}

	var rechazos int
	if err := db.QueryRowContext(ctx(t), `SELECT COUNT(*) FROM bitacora WHERE accion = 'login_enlace_rechazado'
		AND JSON_EXTRACT(contexto, '$.evento_id') = ?`, ev.id).Scan(&rechazos); err != nil || rechazos != 2 {
		t.Errorf("rechazos auditados (revocado dos veces): %d, %v", rechazos, err)
	}
}

func TestResultadosYReportesFlow(t *testing.T) {
	demoUserExists(t, "admin@pei.demo")
	demoUserExists(t, "evaluador1@pei.demo")
	demoUserExists(t, "evaluador2@pei.demo")
	srv := apiCompleta(t)
	admin, _ := loginAs(t, srv, "admin@pei.demo", demoPassword)
	doc1, doc1User := loginAs(t, srv, "evaluador1@pei.demo", demoPassword)
	doc2, doc2User := loginAs(t, srv, "evaluador2@pei.demo", demoPassword)
	sfx := fmt.Sprintf("%04d", rand.IntN(10000))
	ev := prepararEvento(t, srv, admin, sfx, [][]int{{3}, {3, 6}, {6}})
	pA, pB, pC := ev.proyectos[0], ev.proyectos[1], ev.proyectos[2]

	// --- Docente 1 evalúa los tres: A = 100, B = 75, C = 75 (empate)
	if code, body := call(t, srv, "POST", ev.path+"/asignaciones", admin, map[string]any{"evaluador_id": num(doc1User["id"])}); code != http.StatusCreated {
		t.Fatalf("asignar docente 1: %d %v", code, body)
	}
	evaluar(t, srv, doc1, ev, pA, "Excelente")
	evaluar(t, srv, doc1, ev, pB, "Bueno")
	evaluar(t, srv, doc1, ev, pC, "Bueno")

	code, body := call(t, srv, "GET", ev.path+"/ranking", admin, nil)
	if code != 200 || len(body["evaluados"].([]any)) != 3 {
		t.Fatalf("ranking: %d %v", code, body)
	}
	rk := body["evaluados"].([]any)
	if a := rk[0].(map[string]any); num(a["proyecto_id"]) != pA || num(a["posicion"]) != 1 || a["empate"] != false {
		t.Errorf("primer lugar: %v", a)
	}
	if b, c := rk[1].(map[string]any), rk[2].(map[string]any); num(b["posicion"]) != 2 || num(c["posicion"]) != 2 || b["empate"] != true {
		t.Errorf("empate en el segundo lugar: %v / %v", b, c)
	}
	if code, _ = call(t, srv, "GET", ev.path+"/ranking", doc1, nil); code != http.StatusForbidden {
		t.Errorf("docente ve el ranking: %d", code)
	}

	// --- Sin publicar: el público no los ve; quien publica ve el borrador
	if code, _ = call(t, srv, "GET", ev.path+"/resultados", "", nil); code != http.StatusNotFound {
		t.Errorf("resultados sin publicar visibles al público: %d", code)
	}
	if code, body = call(t, srv, "GET", ev.path+"/resultados", admin, nil); code != 200 || body["publicado"] != false {
		t.Errorf("borrador para el coordinador: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", ev.path+"/resultados/desde-ranking", admin, map[string]int{"lugares": 3}); code != http.StatusConflict {
		t.Errorf("generar con empate dentro de los lugares: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", ev.path+"/resultados/desde-ranking", admin, map[string]int{"lugares": 1}); code != 200 || len(body["items"].([]any)) != 1 {
		t.Errorf("generar el primer lugar: %d %v", code, body)
	}

	// --- Con una evaluación final abierta no se publica
	if code, body = call(t, srv, "POST", ev.path+"/asignaciones", admin, map[string]any{"evaluador_id": num(doc2User["id"]), "proyecto_id": pC}); code != http.StatusCreated {
		t.Fatalf("asignar docente 2: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", fmt.Sprintf("/api/v1/proyectos/%d/evaluaciones", pC), doc2, nil); code != http.StatusCreated {
		t.Fatalf("docente 2 inicia: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", ev.path+"/resultados/publicar", admin, nil); code != http.StatusConflict {
		t.Errorf("publicar con una evaluación en proceso: %d %v", code, body)
	}
	evaluar(t, srv, doc2, ev, pC, "Excelente") // C = (75 + 100) / 2 = 87.5

	if code, body = call(t, srv, "POST", ev.path+"/resultados/desde-ranking", admin, map[string]int{"lugares": 3}); code != 200 {
		t.Fatalf("generar 3 lugares sin empate: %d %v", code, body)
	}
	if got := body["items"].([]any); len(got) != 3 || num(got[1].(map[string]any)["proyecto_id"]) != pC || fnum(got[1].(map[string]any)["puntaje_final"]) != 87.5 {
		t.Errorf("lugares generados (A, C, B): %v", got)
	}

	// --- Captura manual: lugares invertidos generan una advertencia, pero se guardan
	code, body = call(t, srv, "PUT", ev.path+"/resultados", admin, map[string]any{"resultados": []map[string]any{
		{"proyecto_id": pA, "lugar": 2}, {"proyecto_id": pC, "lugar": 1}}})
	if code != 200 || body["advertencias"] == nil {
		t.Errorf("lugares invertidos: %d %v", code, body)
	}
	if code, _ = call(t, srv, "PUT", ev.path+"/resultados", admin, map[string]any{"resultados": []map[string]any{
		{"proyecto_id": pA, "lugar": 1}, {"proyecto_id": pA, "mencion": "Dos veces"}}}); code != http.StatusUnprocessableEntity {
		t.Errorf("proyecto repetido: %d", code)
	}
	code, body = call(t, srv, "PUT", ev.path+"/resultados", admin, map[string]any{"resultados": []map[string]any{
		{"proyecto_id": pA, "lugar": 1}, {"proyecto_id": pC, "lugar": 2},
		{"proyecto_id": pB, "lugar": 3, "mencion": "Mejor alineación a los ODS"}}})
	if code != 200 || len(body["items"].([]any)) != 3 || body["advertencias"] != nil {
		t.Fatalf("guardar resultados: %d %v", code, body)
	}

	// --- Publicar, consultar como público, despublicar y volver a publicar
	if code, body = call(t, srv, "POST", ev.path+"/resultados/publicar", admin, nil); code != 200 || body["publicado"] != true {
		t.Fatalf("publicar: %d %v", code, body)
	}
	if code, body = call(t, srv, "GET", ev.path+"/resultados", "", nil); code != 200 || len(body["items"].([]any)) != 3 {
		t.Errorf("resultados públicos: %d %v", code, body)
	}
	if code, _ = call(t, srv, "PUT", ev.path+"/resultados", admin, map[string]any{"resultados": []any{}}); code != http.StatusConflict {
		t.Errorf("cambiar resultados publicados: %d", code)
	}
	if code, _ = call(t, srv, "POST", ev.path+"/resultados/despublicar", admin, nil); code != 200 {
		t.Errorf("despublicar: %d", code)
	}
	if code, _ = call(t, srv, "GET", ev.path+"/resultados", "", nil); code != http.StatusNotFound {
		t.Errorf("resultados despublicados visibles: %d", code)
	}
	if code, _ = call(t, srv, "POST", ev.path+"/resultados/publicar", admin, nil); code != 200 {
		t.Errorf("volver a publicar: %d", code)
	}

	// --- Estadísticas: promedio (100 + 87.5 + 75) / 3 = 87.5; ODS 3 = (100 + 75) / 2; ODS 6 = (75 + 87.5) / 2
	code, body = call(t, srv, "GET", ev.path+"/estadisticas", admin, nil)
	if code != 200 {
		t.Fatalf("estadísticas: %d %v", code, body)
	}
	pr, evs, pt := body["proyectos"].(map[string]any), body["evaluaciones"].(map[string]any), body["puntajes"].(map[string]any)
	if num(pr["total"]) != 3 || num(pr["evaluado"]) != 3 || num(evs["completadas"]) != 4 || num(evs["en_proceso"]) != 0 ||
		num(body["estudiantes"]) != 3 || num(body["evaluadores"]) != 2 {
		t.Errorf("conteos: proyectos=%v evaluaciones=%v estudiantes=%v evaluadores=%v", pr, evs, body["estudiantes"], body["evaluadores"])
	}
	if fnum(pt["promedio"]) != 87.5 || fnum(pt["maximo"]) != 100 || fnum(pt["minimo"]) != 75 {
		t.Errorf("puntajes: %v", pt)
	}
	if pc := body["por_carrera"].([]any); len(pc) != 1 || fnum(pc[0].(map[string]any)["promedio"]) != 87.5 {
		t.Errorf("por carrera: %v", pc)
	}
	po := body["por_ods"].([]any)
	if len(po) != 2 {
		t.Fatalf("por ODS: %v", po)
	}
	o3, o6 := po[0].(map[string]any), po[1].(map[string]any)
	if num(o3["numero"]) != 3 || num(o3["proyectos"]) != 2 || fnum(o3["promedio"]) != 87.5 ||
		num(o6["numero"]) != 6 || fnum(o6["promedio"]) != 81.25 {
		t.Errorf("por ODS: %v / %v", o3, o6)
	}
	if code, _ = call(t, srv, "GET", ev.path+"/estadisticas", doc1, nil); code != http.StatusForbidden {
		t.Errorf("docente ve las estadísticas: %d", code)
	}

	var acciones int
	if err := db.QueryRowContext(ctx(t), `SELECT COUNT(DISTINCT accion) FROM bitacora WHERE categoria = 'resultado'
		AND entidad = 'eventos' AND entidad_id = ?`, ev.id).Scan(&acciones); err != nil || acciones != 4 {
		t.Errorf("auditoría de resultados (generar, guardar, publicar, despublicar): %d, %v", acciones, err)
	}
}
