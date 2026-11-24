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
	"sei-api/internal/evaluaciones"
	"sei-api/internal/eventos"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
	"sei-api/internal/proyectos"
	"sei-api/internal/rubricas"
	"sei-api/internal/server"
	"sei-api/internal/usuarios"
)

// evaluacionesAPI arma el servidor con los módulos de la fase 3.7 además de los anteriores.
func evaluacionesAPI(t *testing.T) *httptest.Server {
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
		Modules: []server.Module{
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
		},
	}))
	t.Cleanup(srv.Close)
	return srv
}

func errCode(body map[string]any) string {
	if e, ok := body["error"].(map[string]any); ok {
		s, _ := e["codigo"].(string)
		return s
	}
	return ""
}

func fnum(v any) float64 { f, _ := v.(float64); return f }

// nivelID busca el id del nivel con ese nombre en el criterio i de la rúbrica.
func nivelID(t *testing.T, rubrica map[string]any, i int, nivel string) int64 {
	t.Helper()
	c := rubrica["criterios"].([]any)[i].(map[string]any)
	for _, n := range c["niveles"].([]any) {
		if m := n.(map[string]any); m["nivel"] == nivel {
			return num(m["id"])
		}
	}
	t.Fatalf("no existe el nivel %q en el criterio %d", nivel, i)
	return 0
}

func criterioID(rubrica map[string]any, i int) int64 {
	return num(rubrica["criterios"].([]any)[i].(map[string]any)["id"])
}

func TestRubricasYEvaluacionesFlow(t *testing.T) {
	demoUserExists(t, "admin@pei.demo")
	demoUserExists(t, "evaluador1@pei.demo")
	demoUserExists(t, "evaluador2@pei.demo")
	srv := evaluacionesAPI(t)
	admin, _ := loginAs(t, srv, "admin@pei.demo", demoPassword)
	doc1, doc1User := loginAs(t, srv, "evaluador1@pei.demo", demoPassword)
	doc2, doc2User := loginAs(t, srv, "evaluador2@pei.demo", demoPassword)
	doc1ID, doc2ID := num(doc1User["id"]), num(doc2User["id"])
	sfx := fmt.Sprintf("%04d", rand.IntN(10000))

	var users, grupos, carreras, eventosIDs []int64
	cleanup(t, &users, &grupos, &carreras)
	t.Cleanup(func() {
		c := context.Background()
		for _, ev := range eventosIDs {
			for _, q := range []string{
				// Borrar la evaluación borra sus detalles en cascada (sin pasar por trg_detalles_bd).
				"DELETE FROM evaluaciones WHERE evento_id = ?",
				"DELETE FROM evaluador_asignaciones WHERE evento_id = ?",
				// Borrar la rúbrica borra criterios y niveles en cascada.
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
		t.Logf("limpieza: %d evento(s) de prueba con rúbricas, asignaciones y evaluaciones eliminados", len(eventosIDs))
	})

	// --- Datos base: carrera, grupo, 2 estudiantes, evento en curso y 2 proyectos
	code, body := call(t, srv, "POST", "/api/v1/carreras", admin, map[string]string{"nombre": "Carrera evaluación " + sfx, "siglas": "ZV" + sfx})
	if code != http.StatusCreated {
		t.Fatalf("carrera: %d %v", code, body)
	}
	carreraID := num(body["id"])
	carreras = append(carreras, carreraID)
	code, body = call(t, srv, "POST", "/api/v1/grupos", admin, map[string]any{"nombre": "ZV-1A", "cuatrimestre": 1, "periodo": "2026-3", "carrera_id": carreraID})
	if code != http.StatusCreated {
		t.Fatalf("grupo: %d %v", code, body)
	}
	grupoID := num(body["id"])
	grupos = append(grupos, grupoID)
	est := make([]int64, 2)
	for i := range est {
		code, body = call(t, srv, "POST", "/api/v1/estudiantes", admin, map[string]any{
			"nombre": fmt.Sprintf("Eval%d", i), "apellido": "Prueba", "email": fmt.Sprintf("zv%s.%d@utxj.test", sfx, i),
			"matricula": fmt.Sprintf("ZV%s%02d", sfx, i), "grupo_id": grupoID})
		if code != http.StatusCreated {
			t.Fatalf("estudiante %d: %d %v", i, code, body)
		}
		est[i] = num(body["usuario"].(map[string]any)["id"])
		users = append(users, est[i])
	}
	today := time.Now().In(cfg.Location)
	d := func(days int) string { return today.AddDate(0, 0, days).Format("2006-01-02") }
	code, body = call(t, srv, "POST", "/api/v1/eventos", admin, map[string]any{
		"nombre": "Evento evaluación " + sfx, "organizador": "Pruebas", "carrera_id": carreraID,
		"fecha_inicio": d(5), "fecha_cierre": d(10), "inicio_registro": d(-1), "limite_registro": d(2)})
	if code != http.StatusCreated {
		t.Fatalf("crear evento: %d %v", code, body)
	}
	eventoID := num(body["id"])
	eventosIDs = append(eventosIDs, eventoID)
	evPath := fmt.Sprintf("/api/v1/eventos/%d", eventoID)

	// --- Rúbrica en borrador (el evento puede seguir en borrador)
	criterio := func(nombre string, pond float64) map[string]any {
		return map[string]any{"nombre": nombre, "ponderacion": pond, "niveles": []map[string]any{
			{"nivel": "Excelente", "descripcion": "Sobresaliente.", "porcentaje": 100},
			{"nivel": "Bueno", "descripcion": "Con detalles menores.", "porcentaje": 75},
			{"nivel": "Suficiente", "descripcion": "Básico.", "porcentaje": 50},
		}}
	}
	code, body = call(t, srv, "POST", evPath+"/rubricas", admin, map[string]any{
		"fase": "final", "nombre": "Rúbrica final " + sfx,
		"criterios": []any{criterio("Innovación", 60), criterio("Impacto", 30)}})
	if code != http.StatusCreated || body["estado"] != "borrador" || body["lista_para_publicar"] != false || fnum(body["suma_ponderacion"]) != 90 {
		t.Fatalf("crear rúbrica: %d %v", code, body)
	}
	rubricaID := num(body["id"])
	rPath := fmt.Sprintf("/api/v1/rubricas/%d", rubricaID)
	// Puntaje de cada nivel ya calculado: 60 × 75 % = 45
	if n := body["criterios"].([]any)[0].(map[string]any)["niveles"].([]any)[1].(map[string]any); n["nivel"] != "Bueno" || fnum(n["puntaje"]) != 45 {
		t.Errorf("nivel Bueno de Innovación: %v", n)
	}
	if code, body = call(t, srv, "POST", evPath+"/rubricas", admin, map[string]any{"fase": "final", "nombre": "Otra final " + sfx}); code != http.StatusConflict {
		t.Errorf("segunda rúbrica final en el evento: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", rPath+"/publicar", admin, nil); code != http.StatusConflict || errCode(body) != "regla_de_negocio" {
		t.Errorf("publicar con suma 90: %d %v", code, body)
	}
	// El docente no ve borradores
	if code, _ = call(t, srv, "GET", rPath, doc1, nil); code != http.StatusNotFound {
		t.Errorf("docente ve el borrador: %d", code)
	}
	if code, body = call(t, srv, "PUT", rPath+"/criterios", admin, map[string]any{
		"criterios": []any{criterio("Innovación", 60), criterio("Impacto", 40)}}); code != 200 || body["lista_para_publicar"] != true {
		t.Fatalf("corregir criterios: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", rPath+"/publicar", admin, nil); code != 200 || body["estado"] != "publicada" {
		t.Fatalf("publicar rúbrica: %d %v", code, body)
	}
	if code, _ = call(t, srv, "PUT", rPath+"/criterios", admin, map[string]any{"criterios": []any{criterio("Otro", 100)}}); code != http.StatusConflict {
		t.Errorf("cambiar criterios de una publicada: %d", code)
	}
	if code, body = call(t, srv, "POST", rPath+"/despublicar", admin, nil); code != 200 || body["estado"] != "borrador" {
		t.Errorf("despublicar sin evaluaciones: %d %v", code, body)
	}
	code, rubrica := call(t, srv, "POST", rPath+"/publicar", admin, nil)
	if code != 200 {
		t.Fatalf("volver a publicar: %d %v", code, rubrica)
	}

	// --- Evento en curso con un proyecto completo (A) y uno incompleto (B)
	if code, body = call(t, srv, "PATCH", evPath+"/estado", admin, map[string]string{"estado": "en_curso"}); code != 200 {
		t.Fatalf("publicar evento: %d %v", code, body)
	}
	code, body = call(t, srv, "POST", evPath+"/proyectos", admin, map[string]any{"nombre": "Proyecto evaluable " + sfx,
		"descripcion": strings.Repeat("Descripción suficiente. ", 6), "grupo_id": grupoID,
		"integrantes": []map[string]any{{"estudiante_id": est[0], "es_lider": true}}, "ods": []int{4}})
	if code != http.StatusCreated {
		t.Fatalf("proyecto A: %d %v", code, body)
	}
	pA := num(body["id"])
	code, body = call(t, srv, "POST", evPath+"/proyectos", admin, map[string]any{"nombre": "Proyecto incompleto " + sfx,
		"descripcion": "Descripción corta.", "grupo_id": grupoID,
		"integrantes": []map[string]any{{"estudiante_id": est[1], "es_lider": true}}, "ods": []int{13}})
	if code != http.StatusCreated {
		t.Fatalf("proyecto B: %d %v", code, body)
	}
	pB := num(body["id"])
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("evaluación "), 200)...)
	if code, body = upload(t, srv, fmt.Sprintf("/api/v1/proyectos/%d/evidencias", pA), admin, "informe.pdf", pdf); code != http.StatusCreated {
		t.Fatalf("evidencia: %d %v", code, body)
	}

	// --- Asignaciones: docente 1 a todo el evento, docente 2 solo al proyecto A
	asigPath := evPath + "/asignaciones"
	if code, body = call(t, srv, "POST", asigPath, admin, map[string]any{"evaluador_id": doc1ID}); code != http.StatusCreated || body["alcance"] != "evento" {
		t.Fatalf("asignar docente 1 al evento: %d %v", code, body)
	}
	if code, _ = call(t, srv, "POST", asigPath, admin, map[string]any{"evaluador_id": doc1ID}); code != http.StatusConflict {
		t.Errorf("asignación repetida: %d", code)
	}
	if code, _ = call(t, srv, "POST", asigPath, admin, map[string]any{"evaluador_id": doc1ID, "proyecto_id": pA}); code != http.StatusConflict {
		t.Errorf("asignar a un proyecto ya cubierto por el evento: %d", code)
	}
	if code, body = call(t, srv, "POST", asigPath, admin, map[string]any{"evaluador_id": est[0]}); code != http.StatusUnprocessableEntity {
		t.Errorf("asignar a un estudiante: %d %v", code, body)
	}
	code, body = call(t, srv, "POST", asigPath, admin, map[string]any{"evaluador_id": doc2ID, "proyecto_id": pA})
	if code != http.StatusCreated || body["alcance"] != "proyecto" {
		t.Fatalf("asignar docente 2 al proyecto A: %d %v", code, body)
	}
	asigDoc2 := num(body["id"])
	if code, body = call(t, srv, "GET", asigPath, admin, nil); code != 200 || len(body["items"].([]any)) != 2 {
		t.Errorf("listar asignaciones: %d %v", code, body)
	}
	if code, _ = call(t, srv, "GET", asigPath, doc1, nil); code != http.StatusForbidden {
		t.Errorf("docente lista asignaciones: %d", code)
	}

	// El docente asignado ya ve el proyecto (visibilidad de la fase 3.6) y sus asignados
	if code, _ = call(t, srv, "GET", fmt.Sprintf("/api/v1/proyectos/%d", pA), doc2, nil); code != 200 {
		t.Errorf("docente 2 no ve su proyecto asignado: %d", code)
	}
	if code, _ = call(t, srv, "GET", fmt.Sprintf("/api/v1/proyectos/%d", pB), doc2, nil); code != http.StatusNotFound {
		t.Errorf("docente 2 ve un proyecto no asignado: %d", code)
	}
	if code, body = call(t, srv, "GET", fmt.Sprintf("/api/v1/mis-evaluaciones?evento_id=%d", eventoID), doc1, nil); code != 200 || num(body["total"]) != 2 {
		t.Errorf("mis evaluaciones docente 1: %d %v", code, body)
	}
	if code, body = call(t, srv, "GET", fmt.Sprintf("/api/v1/mis-evaluaciones?evento_id=%d", eventoID), doc2, nil); code != 200 || num(body["total"]) != 1 {
		t.Errorf("mis evaluaciones docente 2: %d %v", code, body)
	}

	// --- Fase final solo para preseleccionados (RN-02)
	if code, body = call(t, srv, "POST", fmt.Sprintf("/api/v1/proyectos/%d/evaluaciones", pA), doc1, map[string]string{"fase": "final"}); code != http.StatusConflict {
		t.Errorf("evaluar un proyecto registrado en la fase final: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", evPath+"/preseleccion", admin, nil); code != 200 || len(body["preseleccionados"].([]any)) != 1 {
		t.Fatalf("preselección: %d %v", code, body)
	}
	if code, _ = call(t, srv, "POST", fmt.Sprintf("/api/v1/proyectos/%d/evaluaciones", pB), doc1, nil); code != http.StatusConflict {
		t.Errorf("evaluar un proyecto descartado: %d", code)
	}
	if code, _ = call(t, srv, "POST", fmt.Sprintf("/api/v1/proyectos/%d/evaluaciones", pB), doc2, nil); code != http.StatusNotFound {
		t.Errorf("docente 2 evalúa un proyecto no asignado: %d", code)
	}

	// --- Docente 1 evalúa A: 60 (Excelente) + 40 × 75 % (Bueno) = 90
	evalPath := fmt.Sprintf("/api/v1/proyectos/%d/evaluaciones", pA)
	code, body = call(t, srv, "POST", evalPath, doc1, nil)
	if code != http.StatusCreated || body["estado"] != "en_proceso" || num(body["criterios_total"]) != 2 {
		t.Fatalf("iniciar evaluación: %d %v", code, body)
	}
	e1 := num(body["id"])
	e1Path := fmt.Sprintf("/api/v1/evaluaciones/%d", e1)
	if code, body = call(t, srv, "POST", evalPath, doc1, nil); code != 200 || num(body["id"]) != e1 {
		t.Errorf("retomar evaluación: %d %v", code, body)
	}
	if _, body = call(t, srv, "GET", rPath, admin, nil); body["estado"] != "bloqueada" {
		t.Errorf("la rúbrica no se bloqueó con la primera evaluación: %v", body["estado"])
	}
	if code, _ = call(t, srv, "POST", rPath+"/despublicar", admin, nil); code != http.StatusConflict {
		t.Errorf("despublicar con evaluaciones: %d", code)
	}
	if code, _ = call(t, srv, "DELETE", rPath, admin, nil); code != http.StatusConflict {
		t.Errorf("eliminar rúbrica con evaluaciones: %d", code)
	}

	c0, c1 := criterioID(rubrica, 0), criterioID(rubrica, 1)
	if code, body = call(t, srv, "PUT", e1Path+"/detalles", doc1, map[string]any{"detalles": []map[string]any{
		{"criterio_id": c0, "nivel_id": nivelID(t, rubrica, 1, "Excelente")}}}); code != http.StatusUnprocessableEntity {
		t.Errorf("nivel de otro criterio: %d %v", code, body)
	}
	code, body = call(t, srv, "PUT", e1Path+"/detalles", doc1, map[string]any{"detalles": []map[string]any{
		{"criterio_id": c0, "nivel_id": nivelID(t, rubrica, 0, "Excelente"), "observacion": "Muy original."}}})
	if code != 200 || fnum(body["puntaje_obtenido"]) != 60 || num(body["criterios_calificados"]) != 1 {
		t.Fatalf("capturar criterio 1: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", e1Path+"/completar", doc1, nil); code != http.StatusConflict || body["error"].(map[string]any)["detalles"] == nil {
		t.Errorf("completar con criterios pendientes: %d %v", code, body)
	}
	if code, _ = call(t, srv, "PUT", e1Path+"/detalles", doc2, map[string]any{"observaciones": "Intruso"}); code != http.StatusNotFound {
		t.Errorf("otro docente modifica la evaluación: %d", code)
	}
	if code, _ = call(t, srv, "GET", e1Path, doc2, nil); code != http.StatusNotFound {
		t.Errorf("otro docente ve la evaluación: %d", code)
	}
	code, body = call(t, srv, "PUT", e1Path+"/detalles", doc1, map[string]any{
		"detalles":      []map[string]any{{"criterio_id": c1, "nivel_id": nivelID(t, rubrica, 1, "Bueno")}},
		"observaciones": "Prototipo sólido."})
	if code != 200 || fnum(body["puntaje_obtenido"]) != 90 || body["observaciones"] != "Prototipo sólido." {
		t.Fatalf("capturar criterio 2: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", e1Path+"/completar", doc1, nil); code != 200 || body["estado"] != "completada" || body["fecha_completada"] == nil {
		t.Fatalf("completar: %d %v", code, body)
	}
	if code, body = call(t, srv, "GET", fmt.Sprintf("/api/v1/proyectos/%d", pA), admin, nil); body["estatus"] != "evaluado" || fnum(body["puntaje_final"]) != 90 {
		t.Errorf("proyecto tras la primera evaluación: %d estatus=%v puntaje=%v", code, body["estatus"], body["puntaje_final"])
	}
	if code, _ = call(t, srv, "PUT", e1Path+"/detalles", doc1, map[string]any{"observaciones": "Cambio tardío"}); code != http.StatusConflict {
		t.Errorf("modificar una evaluación completada: %d", code)
	}

	// --- Docente 2 evalúa A: 60 × 50 % + 40 = 70. Promedio: (90 + 70) / 2 = 80
	code, body = call(t, srv, "POST", evalPath, doc2, map[string]string{"fase": "final"})
	if code != http.StatusCreated {
		t.Fatalf("iniciar evaluación docente 2 (proyecto ya evaluado): %d %v", code, body)
	}
	e2Path := fmt.Sprintf("/api/v1/evaluaciones/%d", num(body["id"]))
	if code, body = call(t, srv, "PUT", e2Path+"/detalles", doc2, map[string]any{"detalles": []map[string]any{
		{"criterio_id": c0, "nivel_id": nivelID(t, rubrica, 0, "Suficiente")},
		{"criterio_id": c1, "nivel_id": nivelID(t, rubrica, 1, "Excelente")}}}); code != 200 || fnum(body["puntaje_obtenido"]) != 70 {
		t.Fatalf("captura docente 2: %d %v", code, body)
	}
	if code, body = call(t, srv, "POST", e2Path+"/completar", doc2, nil); code != 200 {
		t.Fatalf("completar docente 2: %d %v", code, body)
	}
	if _, body = call(t, srv, "GET", fmt.Sprintf("/api/v1/proyectos/%d", pA), admin, nil); fnum(body["puntaje_final"]) != 80 {
		t.Errorf("puntaje final (promedio) = %v, se esperaba 80", body["puntaje_final"])
	}

	// --- Consulta de las evaluaciones del proyecto
	if code, body = call(t, srv, "GET", evalPath, admin, nil); code != 200 || num(body["completadas"]) != 2 || len(body["items"].([]any)) != 2 {
		t.Errorf("evaluaciones del proyecto (admin): %d %v", code, body)
	}
	if code, body = call(t, srv, "GET", evalPath, doc2, nil); code != 200 || len(body["items"].([]any)) != 1 {
		t.Errorf("evaluaciones del proyecto (docente 2, solo la suya): %d %v", code, body)
	}

	// --- Reglas que protegen el historial
	if code, _ = call(t, srv, "DELETE", fmt.Sprintf("/api/v1/asignaciones/%d", asigDoc2), admin, nil); code != http.StatusConflict {
		t.Errorf("quitar una asignación con evaluaciones: %d", code)
	}
	if code, _ = call(t, srv, "PATCH", fmt.Sprintf("/api/v1/proyectos/%d/estatus", pA), admin, map[string]string{"estatus": "registrado", "motivo": "Prueba"}); code != http.StatusConflict {
		t.Errorf("cambiar a mano el estatus de un proyecto evaluado: %d", code)
	}

	// --- Auditoría: iniciar, capturar y completar por evaluación, y dos "calificar" del proyecto
	var evalEvents, calificar int
	if err := db.QueryRowContext(ctx(t), `SELECT COUNT(*) FROM bitacora WHERE categoria = 'evaluacion' AND entidad = 'evaluaciones'
		AND entidad_id IN (SELECT id FROM evaluaciones WHERE proyecto_id = ?)`, pA).Scan(&evalEvents); err != nil || evalEvents < 6 {
		t.Errorf("eventos de auditoría de las evaluaciones: %d, %v", evalEvents, err)
	}
	if err := db.QueryRowContext(ctx(t), `SELECT COUNT(*) FROM bitacora WHERE entidad = 'proyectos' AND entidad_id = ? AND accion = 'calificar'`, pA).
		Scan(&calificar); err != nil || calificar != 2 {
		t.Errorf("auditoría del puntaje final: %d, %v", calificar, err)
	}
}
