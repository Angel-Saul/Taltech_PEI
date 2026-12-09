//go:build integration

// Pruebas de integración contra MySQL y MongoDB reales.
//
//	go test -tags=integration -count=1 -v ./internal/integration/
//
// Leen la configuración del archivo .env en la raíz del proyecto.
// NO modifican datos: todo lo que escribe ocurre dentro de transacciones que se revierten.
package integration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/config"
	"sei-api/internal/health"
	"sei-api/internal/platform/mongodb"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/server"
)

var (
	cfg config.Config
	db  *sql.DB
	mdb *mongodb.Client
	log = slog.New(slog.NewTextHandler(io.Discard, nil))
)

func TestMain(m *testing.M) {
	root, err := projectRoot()
	if err != nil {
		fatal("ubicar el proyecto", err)
	}
	if _, err := config.LoadDotEnv(filepath.Join(root, ".env")); err != nil {
		fatal("leer .env", err)
	}
	cfg, err = config.Load(os.Getenv)
	if err != nil {
		fatal("configuración (¿existe .env? copia .env.example)", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err = mysqldb.Open(ctx, cfg.MySQL, log)
	if err != nil {
		fatal("conectar a MySQL", err)
	}
	mongoCfg := cfg.Mongo
	mongoCfg.Required = true // en las pruebas MongoDB debe estar arriba
	mdb, err = mongodb.Connect(ctx, mongoCfg, log)
	if err != nil {
		fatal("conectar a MongoDB", err)
	}

	code := m.Run()
	_ = db.Close()
	_ = mdb.Close(context.Background())
	os.Exit(code)
}

func fatal(step string, err error) {
	fmt.Fprintf(os.Stderr, "pruebas de integración: %s: %v\n", step, err)
	os.Exit(1)
}

func projectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no se encontró go.mod")
		}
		dir = parent
	}
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

// errRollback fuerza el rollback en WithTx sin ser un error real.
var errRollback = errors.New("rollback intencional")

func TestMySQLSchemaVersion(t *testing.T) {
	v, err := mysqldb.SchemaVersion(ctx(t), db)
	if err != nil {
		t.Fatal(err)
	}
	if v < cfg.MySQL.SchemaVersion {
		t.Fatalf("esquema %s, se requiere %s", v, cfg.MySQL.SchemaVersion)
	}
	t.Logf("versión del esquema: %s", v)

	var tablas, triggers int
	if err := db.QueryRowContext(ctx(t),
		"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'").Scan(&tablas); err != nil {
		t.Fatal(err)
	}
	// MySQL solo muestra en information_schema.triggers los triggers de las tablas sobre
	// las que el usuario tiene el permiso TRIGGER. El usuario de la API (sei_app) no lo
	// tiene, a propósito (mínimo privilegio, riesgo R04): ahí los triggers se cuentan con
	// el usuario de solo lectura de los respaldos (SEI_BACKUP_MYSQL_USER), que sí lo tiene.
	triggers, quien := contarTriggers(t, db), cfg.MySQL.User
	if triggers == 0 && os.Getenv("SEI_BACKUP_MYSQL_USER") != "" {
		mc := cfg.MySQL
		mc.User, mc.Password = os.Getenv("SEI_BACKUP_MYSQL_USER"), os.Getenv("SEI_BACKUP_MYSQL_PASSWORD")
		mc.MaxOpenConns, mc.MaxIdleConns = 1, 0
		ro, err := mysqldb.Open(ctx(t), mc, log)
		if err != nil {
			t.Fatalf("conectar con SEI_BACKUP_MYSQL_USER: %v", err)
		}
		defer ro.Close()
		triggers, quien = contarTriggers(t, ro), mc.User
	}
	if tablas != 28 || triggers != 19 {
		t.Errorf("se esperaban 28 tablas y 19 triggers, hay %d y %d (triggers vistos por %s; "+
			"si es el usuario de la API sin permiso TRIGGER, define SEI_BACKUP_MYSQL_USER)", tablas, triggers, quien)
	}
	t.Logf("%d tablas y %d triggers (triggers contados con %s)", tablas, triggers, quien)
}

func contarTriggers(t *testing.T, conn *sql.DB) int {
	t.Helper()
	var n int
	if err := conn.QueryRowContext(ctx(t),
		"SELECT COUNT(*) FROM information_schema.triggers WHERE trigger_schema = DATABASE()").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestMySQLMinimoPrivilegio comprueba que la API no se conecta con un usuario que pueda
// cambiar el esquema, crear usuarios o leer archivos del servidor (riesgo R04).
func TestMySQLMinimoPrivilegio(t *testing.T) {
	if strings.EqualFold(cfg.MySQL.User, "root") {
		t.Skip("la API usa root: crea sei_app con db/mysql/usuario_app_opcional.sql (riesgo R04)")
	}
	rows, err := db.QueryContext(ctx(t), "SHOW GRANTS FOR CURRENT_USER()")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var grants []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			t.Fatal(err)
		}
		grants = append(grants, g)
	}
	todo := strings.ToUpper(strings.Join(grants, "\n"))
	for _, peligroso := range []string{"ALL PRIVILEGES", "SUPER", " DROP", " ALTER", "CREATE USER", " FILE", " GRANT OPTION", " TRIGGER", "CREATE,", "CREATE ON"} {
		if strings.Contains(todo, peligroso) {
			t.Errorf("el usuario de la API (%s) tiene %q; solo debe tener SELECT, INSERT, UPDATE, DELETE:\n%s", cfg.MySQL.User, strings.TrimSpace(peligroso), todo)
		}
	}
	t.Logf("permisos de %s:\n%s", cfg.MySQL.User, strings.Join(grants, "\n"))
}

func TestMySQLSessionSettings(t *testing.T) {
	var tz, collation string
	err := db.QueryRowContext(ctx(t), "SELECT @@session.time_zone, @@collation_connection").Scan(&tz, &collation)
	if err != nil {
		t.Fatal(err)
	}
	if tz != "+00:00" {
		t.Errorf("time_zone de la sesión = %q, se esperaba +00:00", tz)
	}
	if collation != "utf8mb4_unicode_ci" {
		t.Errorf("collation = %q, se esperaba utf8mb4_unicode_ci", collation)
	}

	var ahora time.Time
	if err := db.QueryRowContext(ctx(t), "SELECT NOW()").Scan(&ahora); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(ahora); d > time.Minute || d < -time.Minute {
		t.Errorf("NOW() de MySQL (%s) no coincide con la hora UTC local: diferencia %s", ahora, d)
	}
}

func TestMySQLPendingOutbox(t *testing.T) {
	n, err := mysqldb.PendingOutbox(ctx(t), db)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("eventos de auditoría pendientes: %d", n)
}

// Un error 45000 de un trigger llega como 409 regla_de_negocio con su mensaje.
func TestTriggerErrorTranslation(t *testing.T) {
	var criterio int64
	err := db.QueryRowContext(ctx(t), `
		SELECT c.id FROM criterios_evaluacion c JOIN rubricas r ON r.id = c.rubrica_id
		WHERE r.estado = 'bloqueada' LIMIT 1`).Scan(&criterio)
	if errors.Is(err, sql.ErrNoRows) {
		t.Skip("no hay rúbricas bloqueadas (¿se cargaron los datos de demostración?)")
	}
	if err != nil {
		t.Fatal(err)
	}

	err = mysqldb.WithTx(ctx(t), db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx(t), "UPDATE criterios_evaluacion SET ponderacion = ponderacion WHERE id = ?", criterio)
		if err != nil {
			return err
		}
		return errRollback
	})
	ae := apperr.From(err)
	if ae.Status != http.StatusConflict || ae.Code != apperr.CodeBusinessRule {
		t.Fatalf("se esperaba 409 regla_de_negocio, se obtuvo %d %s (%v)", ae.Status, ae.Code, err)
	}
	t.Logf("mensaje del trigger: %s", ae.Message)
}

// Un duplicado llega como 409 conflicto con el nombre de la restricción.
func TestDuplicateErrorTranslation(t *testing.T) {
	err := mysqldb.WithTx(ctx(t), db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx(t), "INSERT INTO roles (nombre) VALUES ('administrador')")
		if err != nil {
			return err
		}
		return errRollback
	})
	ae := apperr.From(err)
	if ae.Status != http.StatusConflict || ae.Code != apperr.CodeConflict {
		t.Fatalf("se esperaba 409 conflicto, se obtuvo %d %s (%v)", ae.Status, ae.Code, err)
	}
	if d, _ := ae.Details.(map[string]string); d["restriccion"] != "uq_roles_nombre" {
		t.Errorf("restriccion = %v, se esperaba uq_roles_nombre", ae.Details)
	}

	var roles int
	if err := db.QueryRowContext(ctx(t), "SELECT COUNT(*) FROM roles").Scan(&roles); err != nil {
		t.Fatal(err)
	}
	if roles != 4 {
		t.Errorf("el rollback no se aplicó: hay %d roles", roles)
	}
}

// Un CHECK violado llega como 422 validación con el nombre de la restricción.
func TestCheckErrorTranslation(t *testing.T) {
	var evento int64
	err := db.QueryRowContext(ctx(t), "SELECT id FROM eventos ORDER BY id LIMIT 1").Scan(&evento)
	if errors.Is(err, sql.ErrNoRows) {
		t.Skip("no hay eventos para probar el CHECK de fechas")
	}
	if err != nil {
		t.Fatal(err)
	}

	err = mysqldb.WithTx(ctx(t), db, func(tx *sql.Tx) error {
		// Cierre anterior al inicio: viola chk_eventos_fechas
		_, err := tx.ExecContext(ctx(t), "UPDATE eventos SET fecha_cierre = '2000-01-01' WHERE id = ?", evento)
		if err != nil {
			return err
		}
		return errRollback
	})
	ae := apperr.From(err)
	if ae.Status != http.StatusUnprocessableEntity || ae.Code != apperr.CodeValidation {
		t.Fatalf("se esperaba 422 validación, se obtuvo %d %s (%v)", ae.Status, ae.Code, err)
	}
	if d, _ := ae.Details.(map[string]string); d["restriccion"] != "chk_eventos_fechas" {
		t.Errorf("restriccion = %v, se esperaba chk_eventos_fechas", ae.Details)
	}
}

func TestNotFoundTranslation(t *testing.T) {
	var x int
	err := mysqldb.Translate(db.QueryRowContext(ctx(t), "SELECT id FROM roles WHERE id = -1").Scan(&x))
	if ae := apperr.From(err); ae.Status != http.StatusNotFound {
		t.Fatalf("se esperaba 404, se obtuvo %v", err)
	}
}

func TestMongoConnection(t *testing.T) {
	if err := mdb.Ping(ctx(t)); err != nil {
		t.Fatal(err)
	}
	ok, err := mdb.HasCollection(ctx(t), mongodb.AuditCollection)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("no existe %s en %s: ejecuta db/mongo/init.js", mongodb.AuditCollection, cfg.Mongo.Database)
	}
}

// Prueba de punta a punta: el servidor completo responde /health con las dependencias reales.
func TestHealthEndpoint(t *testing.T) {
	hs := health.New("integration", cfg.Env, 3*time.Second, false,
		server.MySQLCheck(db, cfg.MySQL.SchemaVersion),
		server.MongoCheck(mdb, cfg.Mongo.Database, false),
		server.OutboxCheck(db, cfg.OutboxAlertThreshold, nil),
	)
	srv := httptest.NewServer(server.NewRouter(server.Deps{Config: cfg, Log: log, Health: hs}))
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var rep health.Report
	if err := json.NewDecoder(resp.Body).Decode(&rep); err != nil {
		t.Fatal(err)
	}
	pretty, _ := json.MarshalIndent(rep, "", "  ")
	t.Logf("GET /health → %d\n%s", resp.StatusCode, pretty)

	if resp.StatusCode != http.StatusOK || rep.Status != health.StatusOK {
		t.Fatalf("se esperaba 200 ok, se obtuvo %d %s", resp.StatusCode, rep.Status)
	}
	for _, name := range []string{"mysql", "mongodb", "outbox_auditoria"} {
		if rep.Checks[name].Status != health.StatusOK {
			t.Errorf("%s: %+v", name, rep.Checks[name])
		}
	}
}
