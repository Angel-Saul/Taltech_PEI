//go:build integration

package integration

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"regexp"
	"sync"
	"testing"
	"time"

	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
	"sei-api/internal/platform/mail"
	"sei-api/internal/platform/mongodb"
	"sei-api/internal/recuperacion"
)

// buzon guarda los correos en lugar de enviarlos.
type buzon struct {
	mu   sync.Mutex
	msgs []mail.Message
}

func (b *buzon) Send(_ context.Context, m mail.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.msgs = append(b.msgs, m)
	return nil
}

func (b *buzon) all() []mail.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]mail.Message(nil), b.msgs...)
}

var tokenRe = regexp.MustCompile(`/restablecer#token=([A-Za-z0-9_-]+)`)

func TestRecuperacionPassword(t *testing.T) {
	demoUserExists(t, "admin@pei.demo")
	correo := &buzon{}
	srv := apiCompleta(t, recuperacion.NewHandler(recuperacion.Service{
		DB: db, Hasher: auth.BcryptHasher{Cost: cfg.Auth.BcryptCost}, Mailer: correo,
		FrontendURL: "http://localhost:5173", TTL: time.Hour, Log: log,
	}, httpx.NewRateLimiter(1000), log))
	admin, _ := loginAs(t, srv, "admin@pei.demo", demoPassword)
	sfx := fmt.Sprintf("%04d", rand.IntN(10000))

	// Cuenta de prueba con contraseña temporal (no se tocan las cuentas de demostración)
	var users, grupos, carreras []int64
	cleanup(t, &users, &grupos, &carreras)
	email := "recupera" + sfx + "@empresa.test"
	code, body := call(t, srv, "POST", "/api/v1/evaluadores", admin, map[string]any{
		"nombre": "Rita", "apellido": "Recupera", "email": email, "tipo": "interno", "password_temporal": "Temporal2026!"})
	if code != http.StatusCreated {
		t.Fatalf("crear evaluador: %d %v", code, body)
	}
	uid := num(body["usuario"].(map[string]any)["id"])
	users = append(users, uid)
	code, body = call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": "Temporal2026!"})
	if code != 200 || body["usuario"].(map[string]any)["debe_cambiar_password"] != true {
		t.Fatalf("login con la contraseña temporal: %d %v", code, body)
	}
	refreshViejo := body["refresh_token"].(string)

	// Correo inexistente: misma respuesta, sin correo
	code, inexistente := call(t, srv, "POST", "/api/v1/auth/recuperar", "", map[string]string{"email": "nadie" + sfx + "@empresa.test"})
	if code != http.StatusAccepted || len(correo.all()) != 0 {
		t.Fatalf("correo inexistente: %d %v (%d correos)", code, inexistente, len(correo.all()))
	}
	code, body = call(t, srv, "POST", "/api/v1/auth/recuperar", "", map[string]string{"email": "  " + email + " "})
	if code != http.StatusAccepted || body["mensaje"] != inexistente["mensaje"] {
		t.Fatalf("la respuesta delata si el correo existe: %v / %v", body, inexistente)
	}
	msgs := correo.all()
	if len(msgs) != 1 || msgs[0].To != email {
		t.Fatalf("correo de recuperación: %+v", msgs)
	}
	m := tokenRe.FindStringSubmatch(msgs[0].Body)
	if m == nil {
		t.Fatalf("el correo no trae el enlace: %s", msgs[0].Body)
	}
	token := m[1]
	// Una segunda solicitud inmediata no manda otro correo
	if code, _ = call(t, srv, "POST", "/api/v1/auth/recuperar", "", map[string]string{"email": email}); code != http.StatusAccepted || len(correo.all()) != 1 {
		t.Errorf("solicitud repetida: %d, %d correos", code, len(correo.all()))
	}

	// Restablecer
	if code, _ = call(t, srv, "POST", "/api/v1/auth/restablecer", "", map[string]string{"token": token, "password": "corta"}); code != http.StatusUnprocessableEntity {
		t.Errorf("contraseña débil: %d", code)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/restablecer", "", map[string]string{"token": "inventado", "password": "Nueva2026!"}); code != http.StatusUnprocessableEntity {
		t.Errorf("token inventado: %d", code)
	}
	if code, body = call(t, srv, "POST", "/api/v1/auth/restablecer", "", map[string]string{"token": token, "password": "Nueva2026!"}); code != http.StatusNoContent {
		t.Fatalf("restablecer: %d %v", code, body)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/restablecer", "", map[string]string{"token": token, "password": "Otra2026!!"}); code != http.StatusUnprocessableEntity {
		t.Errorf("token reutilizado: %d", code)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/refresh", "", map[string]string{"refresh_token": refreshViejo}); code != http.StatusUnauthorized {
		t.Errorf("la sesión anterior sigue abierta: %d", code)
	}
	if code, _ = call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": "Temporal2026!"}); code != http.StatusUnauthorized {
		t.Errorf("la contraseña temporal sigue sirviendo: %d", code)
	}
	code, body = call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": "Nueva2026!"})
	if code != 200 || body["usuario"].(map[string]any)["debe_cambiar_password"] != false {
		t.Errorf("login con la contraseña nueva: %d %v", code, body)
	}
	var verificado *time.Time
	if err := db.QueryRowContext(ctx(t), "SELECT email_verificado_en FROM usuarios WHERE id = ?", uid).Scan(&verificado); err != nil || verificado == nil {
		t.Errorf("email_verificado_en: %v, %v", verificado, err)
	}
	var acciones int
	if err := db.QueryRowContext(ctx(t), `SELECT COUNT(DISTINCT accion) FROM bitacora WHERE entidad = 'usuarios' AND entidad_id = ?
		AND accion IN ('recuperacion_solicitada', 'password_restablecida', 'restablecer_rechazado')`, uid).Scan(&acciones); err != nil || acciones != 3 {
		t.Errorf("auditoría de la recuperación: %d acciones, %v", acciones, err)
	}
}

func TestReabrirEvaluacionYAuditoriaCompleta(t *testing.T) {
	demoUserExists(t, "admin@pei.demo")
	demoUserExists(t, "evaluador1@pei.demo")
	demoUserExists(t, "evaluador2@pei.demo")
	srv := apiCompleta(t)
	admin, _ := loginAs(t, srv, "admin@pei.demo", demoPassword)
	doc1, doc1User := loginAs(t, srv, "evaluador1@pei.demo", demoPassword)
	doc2, _ := loginAs(t, srv, "evaluador2@pei.demo", demoPassword)
	sfx := fmt.Sprintf("%04d", rand.IntN(10000))
	ev := prepararEvento(t, srv, admin, sfx, [][]int{{7}})
	pA := ev.proyectos[0]
	pPath := fmt.Sprintf("/api/v1/proyectos/%d", pA)

	if code, body := call(t, srv, "POST", ev.path+"/asignaciones", admin, map[string]any{"evaluador_id": num(doc1User["id"])}); code != http.StatusCreated {
		t.Fatalf("asignar: %d %v", code, body)
	}
	evaluar(t, srv, doc1, ev, pA, "Bueno")
	_, body := call(t, srv, "GET", pPath+"/evaluaciones", admin, nil)
	eID := num(body["items"].([]any)[0].(map[string]any)["id"])
	ePath := fmt.Sprintf("/api/v1/evaluaciones/%d", eID)

	// Reabrir: solo su evaluador o el coordinador, y con motivo
	if code, _ := call(t, srv, "POST", ePath+"/reabrir", doc2, map[string]string{"motivo": "Intento ajeno"}); code != http.StatusNotFound {
		t.Errorf("otro docente reabre: %d", code)
	}
	if code, _ := call(t, srv, "POST", ePath+"/reabrir", doc1, map[string]string{"motivo": ""}); code != http.StatusUnprocessableEntity {
		t.Errorf("reabrir sin motivo: %d", code)
	}
	code, body := call(t, srv, "POST", ePath+"/reabrir", doc1, map[string]string{"motivo": "Me equivoqué de nivel"})
	if code != 200 || body["estado"] != "en_proceso" || body["fecha_completada"] != nil {
		t.Fatalf("reabrir: %d %v", code, body)
	}
	// Era su única evaluación final: el proyecto vuelve a preseleccionado sin puntaje
	if _, body = call(t, srv, "GET", pPath, admin, nil); body["estatus"] != "preseleccionado" || body["puntaje_final"] != nil {
		t.Errorf("proyecto tras reabrir: estatus=%v puntaje=%v", body["estatus"], body["puntaje_final"])
	}
	if code, _ = call(t, srv, "POST", ePath+"/reabrir", doc1, map[string]string{"motivo": "Otra vez"}); code != http.StatusConflict {
		t.Errorf("reabrir una evaluación en proceso: %d", code)
	}
	evaluar(t, srv, doc1, ev, pA, "Excelente") // retoma la misma evaluación y la completa con 100
	if _, body = call(t, srv, "GET", pPath, admin, nil); body["estatus"] != "evaluado" || fnum(body["puntaje_final"]) != 100 {
		t.Errorf("proyecto recalificado: estatus=%v puntaje=%v", body["estatus"], body["puntaje_final"])
	}

	// Con resultados publicados no se reabre; despublicados, el coordinador sí puede
	if code, body = call(t, srv, "PUT", ev.path+"/resultados", admin, map[string]any{"resultados": []map[string]any{{"proyecto_id": pA, "lugar": 1}}}); code != 200 {
		t.Fatalf("guardar resultados: %d %v", code, body)
	}
	if code, _ = call(t, srv, "POST", ev.path+"/resultados/publicar", admin, nil); code != 200 {
		t.Fatalf("publicar: %d", code)
	}
	if code, _ = call(t, srv, "POST", ePath+"/reabrir", admin, map[string]string{"motivo": "Revisión del comité"}); code != http.StatusConflict {
		t.Errorf("reabrir con resultados publicados: %d", code)
	}
	if code, _ = call(t, srv, "POST", ev.path+"/resultados/despublicar", admin, nil); code != 200 {
		t.Fatalf("despublicar: %d", code)
	}
	if code, _ = call(t, srv, "POST", ePath+"/reabrir", admin, map[string]string{"motivo": "Revisión del comité"}); code != 200 {
		t.Errorf("el coordinador reabre: %d", code)
	}
	// El borrador tiene un proyecto que ya no está evaluado: no se publica
	if code, _ = call(t, srv, "POST", ev.path+"/resultados/publicar", admin, nil); code != http.StatusConflict {
		t.Errorf("publicar con un proyecto sin evaluar: %d", code)
	}
	evaluar(t, srv, doc1, ev, pA, "Excelente")
	if code, _ = call(t, srv, "POST", ev.path+"/resultados/publicar", admin, nil); code != 200 {
		t.Errorf("publicar tras completar de nuevo: %d", code)
	}

	// --- Auditoría completa: todo lo que este evento dejó en bitacora llega a MongoDB
	pub := audit.NewPublisher(audit.MySQLOutbox{DB: db}, mongodb.NewAuditStore(mdb), audit.PublisherOptions{BatchSize: 100}, log)
	if _, err := pub.Drain(ctx(t)); err != nil {
		t.Fatalf("publicar auditoría: %v", err)
	}
	var enMySQL, pendientes int64
	if err := db.QueryRowContext(ctx(t), `SELECT COUNT(*), COALESCE(SUM(publicado_en IS NULL), 0) FROM bitacora
		WHERE JSON_EXTRACT(contexto, '$.evento_id') = ?`, ev.id).Scan(&enMySQL, &pendientes); err != nil {
		t.Fatal(err)
	}
	id := ev.id
	_, enMongo, err := mongodb.NewAuditStore(mdb).Find(ctx(t), audit.Query{EventoID: &id, Page: 1, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if pendientes != 0 || enMongo != enMySQL || enMySQL < 20 {
		t.Errorf("auditoría del evento: MySQL=%d (pendientes %d), MongoDB=%d", enMySQL, pendientes, enMongo)
	}
	var reaperturas, descalificar int
	db.QueryRowContext(ctx(t), `SELECT COUNT(*) FROM bitacora WHERE accion = 'reabrir' AND JSON_EXTRACT(contexto, '$.evento_id') = ?`, ev.id).Scan(&reaperturas)
	db.QueryRowContext(ctx(t), `SELECT COUNT(*) FROM bitacora WHERE accion = 'descalificar' AND entidad_id = ?`, pA).Scan(&descalificar)
	if reaperturas != 2 || descalificar != 2 {
		t.Errorf("auditoría de las reaperturas: reabrir=%d descalificar=%d", reaperturas, descalificar)
	}
	t.Logf("auditoría del evento de prueba: %d eventos en MySQL y en MongoDB", enMySQL)
}
