//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sei-api/internal/auth"
	"sei-api/internal/catalogos"
	"sei-api/internal/eventos"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
	"sei-api/internal/proyectos"
	"sei-api/internal/server"
	"sei-api/internal/usuarios"
)

// eventosAPI arma el servidor con los módulos de negocio, con las evidencias en una
// carpeta temporal (no toca la carpeta uploads/ real).
func eventosAPI(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	tokens := auth.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.Issuer, cfg.Auth.Audience, cfg.Auth.AccessTTL)
	hasher := auth.BcryptHasher{Cost: cfg.Auth.BcryptCost}
	authSvc, err := auth.NewService(auth.MySQLStore{DB: db}, tokens, hasher, auth.Options{
		RefreshTTL: cfg.Auth.RefreshTTL, MaxFailedLogins: cfg.Auth.MaxFailedLogins, LockoutDuration: cfg.Auth.LockoutDuration})
	if err != nil {
		t.Fatal(err)
	}
	guard := auth.NewGuard(tokens, log)
	dir := t.TempDir()
	srv := httptest.NewServer(server.NewRouter(server.Deps{
		Config: cfg, Log: log, Health: health.New("integration", cfg.Env, 0, false),
		Modules: []server.Module{
			auth.NewHandler(authSvc, guard, httpx.NewRateLimiter(1000), log),
			catalogos.NewHandler(catalogos.Service{DB: db}, guard, log),
			usuarios.NewHandler(usuarios.Service{DB: db, Hasher: hasher}, guard, log),
			eventos.NewHandler(eventos.Service{DB: db, Loc: cfg.Location}, guard, log),
			proyectos.NewHandler(proyectos.Service{
				DB: db, Loc: cfg.Location,
				Storage:    proyectos.Storage{Root: dir, MaxBytes: 1 << 20},
				Requisitos: proyectos.Requisitos{MinDescripcion: 100, RequireEvidence: true},
			}, guard, log),
		},
	}))
	t.Cleanup(srv.Close)
	return srv, dir
}

func upload(t *testing.T, srv *httptest.Server, path, token, name string, data []byte) (int, map[string]any) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	fw, _ := mw.CreateFormFile("archivo", name)
	fw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", srv.URL+path, &b)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestEventosYProyectosFlow(t *testing.T) {
	demoUserExists(t, "admin@pei.demo")
	demoUserExists(t, "evaluador1@pei.demo")
	srv, dir := eventosAPI(t)
	admin, _ := loginAs(t, srv, "admin@pei.demo", demoPassword)
	docente, _ := loginAs(t, srv, "evaluador1@pei.demo", demoPassword)
	sfx := fmt.Sprintf("%04d", rand.IntN(10000))

	// Limpieza: t.Cleanup corre en orden inverso, así que usuarios/grupos/carreras se
	// registran primero (se borran al final) y eventos/proyectos después (se borran antes).
	var users, grupos, carreras, eventosIDs []int64
	cleanup(t, &users, &grupos, &carreras)
	t.Cleanup(func() {
		c := context.Background()
		for _, ev := range eventosIDs {
			for _, q := range []string{
				"DELETE FROM proyecto_evidencias WHERE proyecto_id IN (SELECT id FROM proyectos WHERE evento_id = ?)",
				"DELETE FROM proyecto_ods WHERE proyecto_id IN (SELECT id FROM proyectos WHERE evento_id = ?)",
				"DELETE FROM proyecto_estudiantes WHERE evento_id = ?",
				"DELETE FROM proyectos WHERE evento_id = ?",
				"DELETE FROM convocatorias WHERE evento_id = ?",
				"DELETE FROM eventos WHERE id = ?",
			} {
				if _, err := db.ExecContext(c, q, ev); err != nil {
					t.Errorf("limpieza (%s, %d): %v", q, ev, err)
				}
			}
		}
		t.Logf("limpieza: %d evento(s) de prueba con sus proyectos eliminados", len(eventosIDs))
	})

	// --- Catálogos de prueba: carrera, grupo y 4 estudiantes
	code, body := call(t, srv, "POST", "/api/v1/carreras", admin, map[string]string{"nombre": "Carrera eventos " + sfx, "siglas": "ZE" + sfx})
	if code != http.StatusCreated {
		t.Fatalf("carrera: %d %v", code, body)
	}
	carreraID := num(body["id"])
	carreras = append(carreras, carreraID)
	code, body = call(t, srv, "POST", "/api/v1/grupos", admin, map[string]any{"nombre": "ZE-1A", "cuatrimestre": 1, "periodo": "2026-3", "carrera_id": carreraID})
	if code != http.StatusCreated {
		t.Fatalf("grupo: %d %v", code, body)
	}
	grupoID := num(body["id"])
	grupos = append(grupos, grupoID)
	est := make([]int64, 4)
	for i := range est {
		code, body = call(t, srv, "POST", "/api/v1/estudiantes", admin, map[string]any{
			"nombre": fmt.Sprintf("Est%d", i), "apellido": "Prueba", "email": fmt.Sprintf("ze%s.%d@utxj.test", sfx, i),
			"matricula": fmt.Sprintf("ZE%s%02d", sfx, i), "grupo_id": grupoID})
		if code != http.StatusCreated {
			t.Fatalf("estudiante %d: %d %v", i, code, body)
		}
		est[i] = num(body["usuario"].(map[string]any)["id"])
		users = append(users, est[i])
	}

	// --- Evento con registro abierto hoy (en la zona horaria configurada)
	today := time.Now().In(cfg.Location)
	d := func(days int) string { return today.AddDate(0, 0, days).Format("2006-01-02") }
	code, body = call(t, srv, "POST", "/api/v1/eventos", admin, map[string]any{
		"nombre": "Evento prueba " + sfx, "organizador": "Pruebas", "carrera_id": carreraID,
		"fecha_inicio": d(5), "fecha_cierre": d(10), "inicio_registro": d(-1), "limite_registro": d(2)})
	if code != http.StatusCreated || body["estado"] != "borrador" {
		t.Fatalf("crear evento: %d %v", code, body)
	}
	eventoID := num(body["id"])
	eventosIDs = append(eventosIDs, eventoID)
	evPath := fmt.Sprintf("/api/v1/eventos/%d", eventoID)

	team := []map[string]any{{"estudiante_id": est[0], "es_lider": true}, {"estudiante_id": est[1]}}
	proyecto := map[string]any{"nombre": "Proyecto completo " + sfx, "descripcion": strings.Repeat("Descripción suficiente. ", 6),
		"grupo_id": grupoID, "integrantes": team, "ods": []int{6, 3}}

	// En borrador no se registran proyectos
	if code, body = call(t, srv, "POST", evPath+"/proyectos", admin, proyecto); code != http.StatusConflict {
		t.Errorf("registro en borrador: %d %v", code, body)
	}
	// El público no ve borradores
	if code, _ = call(t, srv, "GET", evPath, "", nil); code != http.StatusNotFound {
		t.Errorf("borrador visible al público: %d", code)
	}
	if code, body = call(t, srv, "PATCH", evPath+"/estado", admin, map[string]string{"estado": "en_curso"}); code != 200 || body["estado_visible"] != "proximo" || body["registro_abierto"] != true {
		t.Fatalf("publicar evento: %d %v", code, body)
	}

	// --- Convocatoria
	if code, body = call(t, srv, "PUT", evPath+"/convocatoria", admin, map[string]any{"titulo": "Convocatoria " + sfx, "descripcion": "Bases de participación de prueba."}); code != 200 && code != 201 {
		t.Fatalf("guardar convocatoria: %d %v", code, body)
	}
	if code, _ = call(t, srv, "GET", evPath+"/convocatoria", "", nil); code != http.StatusNotFound {
		t.Errorf("convocatoria sin publicar visible al público: %d", code)
	}
	if code, body = call(t, srv, "POST", evPath+"/convocatoria/publicar", admin, nil); code != 200 || body["estado"] != "publicada" {
		t.Fatalf("publicar convocatoria: %d %v", code, body)
	}
	if code, _ = call(t, srv, "GET", evPath+"/convocatoria", "", nil); code != 200 {
		t.Errorf("convocatoria publicada no visible: %d", code)
	}

	// --- Proyectos
	code, body = call(t, srv, "POST", evPath+"/proyectos", admin, proyecto)
	if code != http.StatusCreated || body["estatus"] != "registrado" || num(body["carrera_id"]) != carreraID ||
		num(body["num_integrantes"]) != 2 || len(body["ods"].([]any)) != 2 || body["lider"] == nil {
		t.Fatalf("registrar proyecto: %d %v", code, body)
	}
	pA := num(body["id"])
	pPath := fmt.Sprintf("/api/v1/proyectos/%d", pA)

	// Un estudiante solo puede estar en un proyecto por evento
	code, body = call(t, srv, "POST", evPath+"/proyectos", admin, map[string]any{"nombre": "Duplicado " + sfx,
		"descripcion": "Otro proyecto con el mismo estudiante.", "grupo_id": grupoID,
		"integrantes": []map[string]any{{"estudiante_id": est[1], "es_lider": true}}, "ods": []int{1}})
	if code != http.StatusConflict {
		t.Errorf("estudiante repetido en el evento: %d %v", code, body)
	}
	// Proyecto incompleto: descripción corta y sin evidencias
	code, body = call(t, srv, "POST", evPath+"/proyectos", admin, map[string]any{"nombre": "Proyecto incompleto " + sfx,
		"descripcion": "Muy corta pero válida.", "grupo_id": grupoID,
		"integrantes": []map[string]any{{"estudiante_id": est[2], "es_lider": true}}, "ods": []int{13}})
	if code != http.StatusCreated {
		t.Fatalf("registrar proyecto incompleto: %d %v", code, body)
	}
	pB := num(body["id"])

	// Edición
	if code, body = call(t, srv, "PUT", pPath+"/integrantes", admin, map[string]any{"integrantes": []map[string]any{
		{"estudiante_id": est[0], "es_lider": true}, {"estudiante_id": est[1]}, {"estudiante_id": est[3]}}}); code != 200 || num(body["num_integrantes"]) != 3 {
		t.Errorf("cambiar integrantes: %d %v", code, body)
	}
	if code, body = call(t, srv, "PUT", pPath+"/ods", admin, map[string]any{"ods": []int{6}}); code != 200 || len(body["ods"].([]any)) != 1 {
		t.Errorf("cambiar ODS: %d %v", code, body)
	}

	// --- Evidencias
	pdf := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("contenido "), 300)...)
	code, body = upload(t, srv, pPath+"/evidencias", admin, "informe final.pdf", pdf)
	if code != http.StatusCreated || body["tipo_mime"] != "application/pdf" || num(body["tamano_bytes"]) != int64(len(pdf)) {
		t.Fatalf("subir evidencia: %d %v", code, body)
	}
	evURL := body["url"].(string)
	evID := num(body["id"])
	if code, _ = upload(t, srv, pPath+"/evidencias", admin, "copia.pdf", pdf); code != http.StatusConflict {
		t.Errorf("evidencia duplicada: %d", code)
	}
	if code, _ = upload(t, srv, pPath+"/evidencias", admin, "pagina.html", []byte("<html><script>x</script></html>")); code != http.StatusUnprocessableEntity {
		t.Errorf("tipo no permitido: %d", code)
	}
	if code, _ = upload(t, srv, pPath+"/evidencias", admin, "enorme.pdf", append([]byte("%PDF-1.4\n"), make([]byte, 2<<20)...)); code != http.StatusRequestEntityTooLarge {
		t.Errorf("archivo demasiado grande: %d", code)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "proyectos", fmt.Sprint(pA), "*"))
	if len(files) != 1 {
		t.Errorf("en disco debe quedar solo 1 archivo, hay %d: %v", len(files), files)
	}
	req, _ := http.NewRequest("GET", srv.URL+evURL, nil)
	req.Header.Set("Authorization", "Bearer "+admin)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !bytes.Equal(got, pdf) || resp.Header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), "inline") {
		t.Errorf("descargar evidencia: %d %v (%d bytes)", resp.StatusCode, resp.Header, len(got))
	}

	// Un docente sin asignación no ve el proyecto ni su evidencia
	if code, _ = call(t, srv, "GET", pPath, docente, nil); code != http.StatusNotFound {
		t.Errorf("docente sin asignación ve el proyecto: %d", code)
	}
	if code, _ = call(t, srv, "GET", evURL, docente, nil); code != http.StatusNotFound {
		t.Errorf("docente sin asignación descarga la evidencia: %d", code)
	}
	if code, body = call(t, srv, "GET", fmt.Sprintf("/api/v1/proyectos?evento_id=%d", eventoID), docente, nil); code != 200 || num(body["total"]) != 0 {
		t.Errorf("listado del docente: %d %v", code, body)
	}
	if code, body = call(t, srv, "GET", fmt.Sprintf("/api/v1/proyectos?evento_id=%d&orden=nombre", eventoID), admin, nil); code != 200 || num(body["total"]) != 2 {
		t.Errorf("listado del admin: %d %v", code, body)
	}

	// --- Preselección manual sin requisitos: rechazada con los motivos
	code, body = call(t, srv, "PATCH", fmt.Sprintf("/api/v1/proyectos/%d/estatus", pB), admin, map[string]string{"estatus": "preseleccionado"})
	if code != http.StatusConflict || body["error"].(map[string]any)["detalles"] == nil {
		t.Errorf("preseleccionar sin requisitos: %d %v", code, body)
	}

	// --- Preselección automática (RN-02): simulación, luego aplicación
	code, body = call(t, srv, "POST", evPath+"/preseleccion?simular=true", admin, nil)
	if code != 200 || body["simulacion"] != true || len(body["preseleccionados"].([]any)) != 1 || len(body["descartados"].([]any)) != 1 || body["aviso"] == nil {
		t.Fatalf("simular preselección: %d %v", code, body)
	}
	if _, body = call(t, srv, "GET", pPath, admin, nil); body["estatus"] != "registrado" {
		t.Fatalf("la simulación cambió el estatus: %v", body["estatus"])
	}
	code, body = call(t, srv, "POST", evPath+"/preseleccion", admin, nil)
	if code != 200 || num(body["revisados"]) != 2 {
		t.Fatalf("aplicar preselección: %d %v", code, body)
	}
	descartado := body["descartados"].([]any)[0].(map[string]any)
	if num(descartado["id"]) != pB || len(descartado["faltan"].([]any)) != 2 {
		t.Errorf("motivos del descarte (descripción y evidencia): %v", descartado)
	}
	if _, body = call(t, srv, "GET", pPath, admin, nil); body["estatus"] != "preseleccionado" {
		t.Errorf("estatus tras la preselección: %v", body["estatus"])
	}
	// Ya preseleccionado: su contenido queda congelado
	if code, _ = call(t, srv, "PATCH", pPath, admin, map[string]string{"nombre": "Cambio tardío"}); code != http.StatusConflict {
		t.Errorf("editar un preseleccionado: %d", code)
	}
	if code, _ = call(t, srv, "DELETE", fmt.Sprintf("/api/v1/evidencias/%d", evID), admin, nil); code != http.StatusConflict {
		t.Errorf("borrar evidencia de un preseleccionado: %d", code)
	}
	// Corrección manual del coordinador: descartar exige motivo, y queda auditado
	if code, _ = call(t, srv, "PATCH", pPath+"/estatus", admin, map[string]string{"estatus": "descartado"}); code != http.StatusUnprocessableEntity {
		t.Errorf("descartar sin motivo: %d", code)
	}
	if code, body = call(t, srv, "PATCH", pPath+"/estatus", admin, map[string]string{"estatus": "registrado", "motivo": "Revisión de la prueba"}); code != 200 || body["estatus"] != "registrado" {
		t.Errorf("regresar a registrado: %d %v", code, body)
	}

	// --- Borrado lógico: el proyecto desaparece y su historial sigue en la auditoría
	if code, _ = call(t, srv, "DELETE", fmt.Sprintf("/api/v1/proyectos/%d", pB), admin, nil); code != http.StatusNoContent {
		t.Errorf("eliminar proyecto: %d", code)
	}
	if code, _ = call(t, srv, "GET", fmt.Sprintf("/api/v1/proyectos/%d", pB), admin, nil); code != http.StatusNotFound {
		t.Errorf("proyecto eliminado sigue visible: %d", code)
	}
	var acciones int
	if err := db.QueryRowContext(ctx(t), `SELECT COUNT(DISTINCT accion) FROM bitacora WHERE entidad = 'proyectos' AND entidad_id = ?`, pB).Scan(&acciones); err != nil || acciones < 3 {
		t.Errorf("historial del proyecto eliminado (registrar, preselección, eliminar): %d acciones, %v", acciones, err)
	}
	// El estudiante del proyecto borrado queda libre para otro proyecto del evento
	if code, body = call(t, srv, "POST", evPath+"/proyectos", admin, map[string]any{"nombre": "Reintento " + sfx,
		"descripcion": "Proyecto con el estudiante liberado.", "grupo_id": grupoID,
		"integrantes": []map[string]any{{"estudiante_id": est[2], "es_lider": true}}, "ods": []int{4}}); code != http.StatusCreated {
		t.Errorf("reutilizar estudiante liberado: %d %v", code, body)
	}

	// --- El evento con proyectos no se puede borrar
	if code, _ = call(t, srv, "DELETE", evPath, admin, nil); code != http.StatusConflict {
		t.Errorf("borrar evento en curso con proyectos: %d", code)
	}
}
