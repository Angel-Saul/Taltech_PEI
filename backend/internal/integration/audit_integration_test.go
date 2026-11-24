//go:build integration

package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"sei-api/internal/audit"
	"sei-api/internal/auditapi"
	"sei-api/internal/auth"
	"sei-api/internal/config"
	"sei-api/internal/health"
	"sei-api/internal/httpx"
	"sei-api/internal/platform/mongodb"
	"sei-api/internal/server"
)

// Estas pruebas SÍ publican: copian a MongoDB los eventos pendientes de bitacora y
// marcan publicado_en, que es exactamente lo que hará el servidor en funcionamiento.

func countBitacora(t *testing.T) (total, pending int64) {
	t.Helper()
	if err := db.QueryRowContext(ctx(t),
		"SELECT COUNT(*), COALESCE(SUM(publicado_en IS NULL), 0) FROM bitacora").Scan(&total, &pending); err != nil {
		t.Fatal(err)
	}
	return
}

func TestAuditPublishToMongo(t *testing.T) {
	outbox := audit.MySQLOutbox{DB: db}
	store := mongodb.NewAuditStore(mdb)
	pub := audit.NewPublisher(outbox, store, audit.PublisherOptions{BatchSize: 3}, log)

	total, pending := countBitacora(t)
	t.Logf("bitacora antes: %d eventos, %d pendientes", total, pending)

	n, err := pub.Drain(ctx(t))
	if err != nil {
		t.Fatalf("Drain: %v", err)
	}
	t.Logf("publicados en este paso: %d (en lotes de 3)", n)
	if int64(n) != pending {
		t.Errorf("se publicaron %d, había %d pendientes", n, pending)
	}
	if _, p := countBitacora(t); p != 0 {
		t.Errorf("quedaron %d pendientes", p)
	}

	docs, err := store.Count(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if docs < total {
		t.Errorf("MongoDB tiene %d documentos y bitacora %d eventos", docs, total)
	}

	// El evento más reciente de MySQL está en MongoDB con sus datos
	var uuid, accion, categoria string
	if err := db.QueryRowContext(ctx(t),
		"SELECT evento_uuid, accion, categoria FROM bitacora ORDER BY id DESC LIMIT 1").Scan(&uuid, &accion, &categoria); err != nil {
		t.Fatal(err)
	}
	found, _, err := store.Find(ctx(t), audit.Query{Accion: accion, Categoria: categoria, Page: 1, Limit: 200})
	if err != nil {
		t.Fatal(err)
	}
	var hit *audit.Doc
	for i := range found {
		if found[i].EventID == uuid {
			hit = &found[i]
		}
	}
	if hit == nil {
		t.Fatalf("el evento %s (%s) no está en MongoDB", uuid, accion)
	}
	t.Logf("último evento en MongoDB: %s · %s · %s · actor=%+v", hit.OcurridoEn.Format(time.RFC3339), hit.Categoria, hit.Accion, hit.Actor)
}

func TestAuditReplayIsIdempotent(t *testing.T) {
	store := mongodb.NewAuditStore(mdb)
	before, err := store.Count(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	total, _ := countBitacora(t)
	n, err := audit.Replay(ctx(t), audit.MySQLOutbox{DB: db}, store, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := store.Count(ctx(t))
	t.Logf("replay: %d eventos revisados; documentos %d → %d", n, before, after)
	if int64(n) != total {
		t.Errorf("replay revisó %d de %d eventos", n, total)
	}
	if after != before && before >= total {
		t.Errorf("replay creó duplicados: %d → %d", before, after)
	}
}

// Con MongoDB inalcanzable, la consulta responde desde MySQL.
func TestAuditQueryFallsBackToMySQL(t *testing.T) {
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	dead, err := mongodb.Connect(c, config.MongoConfig{
		URI: "mongodb://127.0.0.1:1", Database: "pei_docs", ConnectTimeout: 500 * time.Millisecond,
	}, log)
	if err != nil {
		t.Fatal(err)
	}
	defer dead.Close(context.Background())

	outbox := audit.MySQLOutbox{DB: db}
	svc := audit.NewQueryService(mongodb.NewAuditStore(dead), outbox, outbox, log)
	res, err := svc.Find(c, audit.Query{Categoria: audit.CatAutenticacion, Page: 1, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if res.Fuente != "mysql" || res.Aviso == "" || res.Total == 0 || len(res.Items) == 0 {
		t.Fatalf("respaldo MySQL: fuente=%s total=%d items=%d aviso=%q", res.Fuente, res.Total, len(res.Items), res.Aviso)
	}
	t.Logf("respaldo MySQL: %d eventos de autenticación; el más reciente: %s", res.Total, res.Items[0].Accion)
}

// GET /api/v1/auditoria de punta a punta, con permisos reales.
func TestAuditEndpoint(t *testing.T) {
	demoUserExists(t, "admin@pei.demo")
	demoUserExists(t, "evaluador1@pei.demo")

	tokens := auth.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.Issuer, cfg.Auth.Audience, cfg.Auth.AccessTTL)
	authSvc, err := auth.NewService(auth.MySQLStore{DB: db}, tokens, auth.BcryptHasher{Cost: cfg.Auth.BcryptCost},
		auth.Options{RefreshTTL: cfg.Auth.RefreshTTL, MaxFailedLogins: cfg.Auth.MaxFailedLogins, LockoutDuration: cfg.Auth.LockoutDuration})
	if err != nil {
		t.Fatal(err)
	}
	guard := auth.NewGuard(tokens, log)
	outbox := audit.MySQLOutbox{DB: db}
	store := mongodb.NewAuditStore(mdb)
	srv := httptest.NewServer(server.NewRouter(server.Deps{
		Config: cfg, Log: log, Health: health.New("integration", cfg.Env, 0, false),
		Modules: []server.Module{
			auth.NewHandler(authSvc, guard, httpx.NewRateLimiter(1000), log),
			auditapi.NewHandler(audit.NewQueryService(store, outbox, outbox, log), guard, log),
		},
	}))
	defer srv.Close()

	// Login del administrador (genera un evento) y publicación inmediata
	code, body := call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": "admin@pei.demo", "password": demoPassword})
	if code != http.StatusOK {
		t.Fatalf("login admin: %d %v", code, body)
	}
	admin := body["access_token"].(string)
	adminID := int64(body["usuario"].(map[string]any)["id"].(float64))
	if _, err := audit.NewPublisher(outbox, store, audit.PublisherOptions{}, log).Drain(ctx(t)); err != nil {
		t.Fatal(err)
	}

	code, body = call(t, srv, "GET", "/api/v1/auditoria?categoria=autenticacion&accion=login&limit=5", admin, nil)
	if code != http.StatusOK || body["fuente"] != "mongodb" {
		t.Fatalf("GET /auditoria: %d %v", code, body)
	}
	items := body["items"].([]any)
	if len(items) == 0 {
		t.Fatal("no hay eventos de login")
	}
	first := items[0].(map[string]any)
	actor := first["actor"].(map[string]any)
	if first["accion"] != "login" || int64(actor["usuario_id"].(float64)) != adminID {
		t.Errorf("el evento más reciente debe ser el login del admin: %v", first)
	}
	t.Logf("GET /auditoria → fuente=%v total=%v; primero: %v por %v", body["fuente"], body["total"], first["accion"], actor["email"])

	// Un docente no tiene reportes.ver
	code, body = call(t, srv, "POST", "/api/v1/auth/login", "", map[string]string{"email": "evaluador1@pei.demo", "password": demoPassword})
	if code != http.StatusOK {
		t.Fatalf("login docente: %d", code)
	}
	if code, _ = call(t, srv, "GET", "/api/v1/auditoria", body["access_token"].(string), nil); code != http.StatusForbidden {
		t.Errorf("docente en /auditoria: %d, se esperaba 403", code)
	}
}
