// Comando sei-api: servidor de la API REST de PEI.
//
// Uso:
//
//	go run ./cmd/sei-api                    lee .env y arranca el servidor
//	go run ./cmd/sei-api -env otro.env      usa otro archivo de variables
//	go run ./cmd/sei-api -version           muestra la versión
//	go run ./cmd/sei-api audit replay       reconstruye audit_events (MongoDB) desde bitacora (MySQL)
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // zonas horarias incluidas en el binario (Windows no siempre las trae)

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
	"sei-api/internal/platform/mail"
	"sei-api/internal/platform/mongodb"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/proyectos"
	"sei-api/internal/recuperacion"
	"sei-api/internal/resultados"
	"sei-api/internal/rubricas"
	"sei-api/internal/server"
	"sei-api/internal/usuarios"
)

// version se puede fijar al compilar: go build -ldflags "-X main.version=0.3.0"
var version = "0.8.0-dev"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "sei-api:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("sei-api", flag.ContinueOnError)
	envFile := fs.String("env", ".env", "archivo de variables de entorno (opcional)")
	showVersion := fs.Bool("version", false, "muestra la versión y termina")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		fmt.Fprintln(out, "sei-api", version)
		return nil
	}

	command := fs.Args()
	switch {
	case len(command) == 0:
	case len(command) == 2 && command[0] == "audit" && command[1] == "replay":
	default:
		return fmt.Errorf("comando desconocido %q; disponibles: (ninguno) para el servidor, \"audit replay\"", command)
	}

	loaded, err := config.LoadDotEnv(*envFile)
	if err != nil {
		return err
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logOut := out
	if cfg.LogFile != "" {
		// El log va a la consola y, además, a un archivo que se conserva entre reinicios.
		if err := os.MkdirAll(filepath.Dir(cfg.LogFile), 0o750); err != nil {
			return fmt.Errorf("crear la carpeta de SEI_LOG_FILE: %w", err)
		}
		f, err := os.OpenFile(cfg.LogFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
		if err != nil {
			return fmt.Errorf("abrir SEI_LOG_FILE: %w", err)
		}
		defer f.Close()
		logOut = io.MultiWriter(out, f)
	}
	log := newLogger(cfg, logOut)
	if loaded {
		log.Info("variables cargadas desde archivo", "archivo", *envFile)
	}

	// Ctrl+C (Windows y Linux) o SIGTERM inician el apagado controlado.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, mongo, closeAll, err := connect(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer closeAll()

	if len(command) == 2 {
		return auditReplay(ctx, db, mongo, out)
	}
	return serve(ctx, cfg, db, mongo, log)
}

// connect abre MySQL (obligatorio) y MongoDB (opcional salvo MONGO_REQUIRED=true).
// closeAll cierra en orden inverso: primero MongoDB, luego MySQL.
func connect(ctx context.Context, cfg config.Config, log *slog.Logger) (*sql.DB, *mongodb.Client, func(), error) {
	db, err := mysqldb.Open(ctx, cfg.MySQL, log)
	if err != nil {
		return nil, nil, nil, err
	}
	closeDB := func() {
		if err := db.Close(); err != nil {
			log.Error("error al cerrar MySQL", "error", err)
		} else {
			log.Info("conexiones de MySQL cerradas")
		}
	}

	vctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	schema, err := mysqldb.SchemaVersion(vctx, db)
	cancel()
	if err != nil {
		closeDB()
		return nil, nil, nil, fmt.Errorf("no se pudo leer la versión del esquema (¿se aplicó 0004_v4.sql?): %w", err)
	}
	if schema < cfg.MySQL.SchemaVersion {
		closeDB()
		return nil, nil, nil, fmt.Errorf("el esquema de MySQL es %s y el backend requiere %s", schema, cfg.MySQL.SchemaVersion)
	}
	log.Info("MySQL conectado", "direccion", cfg.MySQL.Addr(), "base", cfg.MySQL.Database, "esquema", schema)

	mongo, err := mongodb.Connect(ctx, cfg.Mongo, log)
	if err != nil {
		closeDB()
		return nil, nil, nil, err
	}
	closeAll := func() {
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := mongo.Close(cctx); err != nil {
			log.Error("error al cerrar MongoDB", "error", err)
		} else {
			log.Info("conexiones de MongoDB cerradas")
		}
		closeDB()
	}
	return db, mongo, closeAll, nil
}

func serve(ctx context.Context, cfg config.Config, db *sql.DB, mongo *mongodb.Client, log *slog.Logger) error {
	log.Info("iniciando sei-api", "version", version, "config", cfg)

	// Auditoría: outbox en MySQL, copia en MongoDB
	outbox := audit.MySQLOutbox{DB: db}
	auditStore := mongodb.NewAuditStore(mongo)
	publisher := audit.NewPublisher(outbox, auditStore, audit.PublisherOptions{
		Interval: cfg.Outbox.Interval, BatchSize: cfg.Outbox.BatchSize, MaxBackoff: cfg.Outbox.MaxBackoff,
	}, log)

	hs := health.New(version, cfg.Env, cfg.HealthTimeout, cfg.IsProduction(),
		server.MySQLCheck(db, cfg.MySQL.SchemaVersion),
		server.MongoCheck(mongo, cfg.Mongo.Database, cfg.Mongo.Required),
		server.OutboxCheck(db, cfg.OutboxAlertThreshold, publisher.Stats),
	)

	// Autenticación y permisos
	tokens := auth.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.Issuer, cfg.Auth.Audience, cfg.Auth.AccessTTL)
	authSvc, err := auth.NewService(auth.MySQLStore{DB: db}, tokens, auth.BcryptHasher{Cost: cfg.Auth.BcryptCost},
		auth.Options{
			RefreshTTL:      cfg.Auth.RefreshTTL,
			MaxFailedLogins: cfg.Auth.MaxFailedLogins,
			LockoutDuration: cfg.Auth.LockoutDuration,
		})
	if err != nil {
		return fmt.Errorf("iniciar autenticación: %w", err)
	}
	guard := auth.NewGuard(tokens, log)
	hasher := auth.BcryptHasher{Cost: cfg.Auth.BcryptCost}

	modules := []server.Module{
		auth.NewHandler(authSvc, guard, httpx.NewRateLimiter(cfg.Auth.LoginRatePerMinute), log),
		auditapi.NewHandler(audit.NewQueryService(auditStore, outbox, outbox, log), guard, log),
		catalogos.NewHandler(catalogos.Service{DB: db}, guard, log),
		usuarios.NewHandler(usuarios.Service{DB: db, Hasher: hasher}, guard, log),
		eventos.NewHandler(eventos.Service{DB: db, Loc: cfg.Location}, guard, log),
		proyectos.NewHandler(proyectos.Service{
			DB: db, Loc: cfg.Location,
			Storage:    proyectos.Storage{Root: cfg.Uploads.Dir, MaxBytes: cfg.Uploads.MaxBytes},
			Requisitos: proyectos.Requisitos{MinDescripcion: cfg.Presel.MinDescripcion, RequireEvidence: cfg.Presel.RequireEvidence},
		}, guard, log),
		rubricas.NewHandler(rubricas.Service{DB: db}, guard, log),
		evaluaciones.NewHandler(evaluaciones.Service{DB: db}, guard, log),
		enlaces.NewHandler(enlaces.Service{DB: db, Tokens: tokens, Loc: cfg.Location}, guard,
			httpx.NewRateLimiter(cfg.Auth.LoginRatePerMinute), log),
		resultados.NewHandler(resultados.Service{DB: db}, guard, log),
		recuperacion.NewHandler(recuperacion.Service{
			DB: db, Hasher: hasher, Mailer: newMailer(cfg, log),
			FrontendURL: cfg.Mail.FrontendURL, TTL: cfg.Mail.ResetTTL, Log: log,
		}, httpx.NewRateLimiter(cfg.Auth.LoginRatePerMinute), log),
	}
	handler := server.NewRouter(server.Deps{Config: cfg, Log: log, Health: hs, Modules: modules})
	srv := server.New(cfg, handler, log)
	if cfg.TLS.Enabled() {
		tlsCfg, err := server.LoadTLS(cfg.TLS.CertFile, cfg.TLS.KeyFile)
		if err != nil {
			return err
		}
		srv.TLSConfig = tlsCfg
	} else if !cfg.TLS.BehindProxy {
		log.Warn("HTTPS desactivado: las contraseñas y los tokens viajan sin cifrar; usa SEI_TLS_CERT y SEI_TLS_KEY fuera de desarrollo")
	}

	// El publicador corre mientras el servidor esté activo y se detiene con la misma señal.
	var wg sync.WaitGroup
	if cfg.Outbox.Enabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			publisher.Run(ctx)
		}()
	} else {
		log.Warn("publicador de auditoría desactivado (SEI_OUTBOX_ENABLED=false): los eventos se acumulan en MySQL")
	}

	err = server.Run(ctx, srv, cfg.ShutdownTimeout, log)
	wg.Wait() // no cerrar las bases mientras el publicador tenga un lote en curso
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	log.Info("sei-api detenido correctamente")
	return nil
}

// auditReplay vuelve a copiar toda la bitacora a MongoDB (sin duplicados).
func auditReplay(ctx context.Context, db *sql.DB, mongo *mongodb.Client, out io.Writer) error {
	pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err := mongo.Ping(pctx)
	cancel()
	if err != nil {
		return fmt.Errorf("MongoDB no responde; no se puede reconstruir la auditoría: %w", err)
	}
	store := mongodb.NewAuditStore(mongo)
	before, _ := store.Count(ctx)
	fmt.Fprintf(out, "Reconstruyendo %s desde bitacora (documentos actuales: %d)...\n", mongodb.AuditCollection, before)

	n, err := audit.Replay(ctx, audit.MySQLOutbox{DB: db}, store, 500, func(done int) {
		fmt.Fprintf(out, "  %d eventos procesados\n", done)
	})
	if err != nil {
		return fmt.Errorf("replay interrumpido tras %d eventos: %w", n, err)
	}
	after, _ := store.Count(ctx)
	fmt.Fprintf(out, "Listo: %d eventos revisados; %s pasó de %d a %d documentos (sin duplicados).\n",
		n, mongodb.AuditCollection, before, after)
	return nil
}

// newMailer elige cómo enviar correos: SMTP si está configurado; si no, en desarrollo se
// escriben en el log y en producción la recuperación por correo queda desactivada (nil).
func newMailer(cfg config.Config, log *slog.Logger) mail.Sender {
	switch {
	case cfg.Mail.Enabled():
		return mail.NewSMTP(mail.SMTPConfig{
			Host: cfg.Mail.SMTPHost, Port: cfg.Mail.SMTPPort,
			User: cfg.Mail.SMTPUser, Password: cfg.Mail.SMTPPassword, From: cfg.Mail.From,
		})
	case cfg.IsProduction():
		log.Warn("sin SEI_SMTP_HOST: la recuperación de contraseña por correo está desactivada")
		return nil
	default:
		log.Warn("sin SEI_SMTP_HOST: los correos de recuperación se escriben en este log (solo desarrollo)")
		return mail.LogSender{Log: log}
	}
}

func newLogger(cfg config.Config, out io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var h slog.Handler
	if cfg.LogFormat == "json" {
		h = slog.NewJSONHandler(out, opts)
	} else {
		h = slog.NewTextHandler(out, opts)
	}
	return slog.New(h)
}
