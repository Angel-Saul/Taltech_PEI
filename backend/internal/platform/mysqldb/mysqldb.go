// Package mysqldb abre y administra el pool de conexiones a MySQL.
package mysqldb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-sql-driver/mysql"

	"sei-api/internal/apperr"
	"sei-api/internal/config"
	"sei-api/internal/platform/mysqldb/mysqlerr"
)

// DSN construye la cadena de conexión con las opciones que el backend necesita:
//   - parseTime y loc=UTC: DATETIME se lee como time.Time en UTC.
//   - time_zone='+00:00': CURRENT_TIMESTAMP de las columnas por defecto queda en UTC.
//   - utf8mb4_unicode_ci: igual que el esquema.
//
// Se arma con mysql.Config para que una contraseña con caracteres especiales no rompa la cadena.
func DSN(c config.MySQLConfig) string {
	mc := mysql.NewConfig()
	mc.User = c.User
	mc.Passwd = c.Password
	mc.Net = "tcp"
	mc.Addr = c.Addr()
	mc.DBName = c.Database
	mc.ParseTime = true
	mc.Loc = time.UTC
	mc.Collation = "utf8mb4_unicode_ci"
	mc.Timeout = c.ConnectTimeout
	mc.ReadTimeout = 30 * time.Second
	mc.WriteTimeout = 30 * time.Second
	mc.MultiStatements = false // evita apilar sentencias en una inyección
	mc.Params = map[string]string{"time_zone": "'+00:00'"}
	return mc.FormatDSN()
}

// Open crea el pool y espera a que MySQL responda, reintentando hasta ConnectTimeout.
// Si no responde a tiempo devuelve error: sin MySQL el backend no puede funcionar.
func Open(ctx context.Context, c config.MySQLConfig, log *slog.Logger) (*sql.DB, error) {
	db, err := sql.Open("mysql", DSN(c))
	if err != nil {
		return nil, fmt.Errorf("configurar conexión a MySQL: %w", err)
	}
	db.SetMaxOpenConns(c.MaxOpenConns)
	db.SetMaxIdleConns(c.MaxIdleConns)
	db.SetConnMaxLifetime(c.ConnMaxLifetime)
	db.SetConnMaxIdleTime(5 * time.Minute)

	deadline := time.Now().Add(c.ConnectTimeout)
	wait := 500 * time.Millisecond
	for attempt := 1; ; attempt++ {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err = db.PingContext(pctx)
		cancel()
		if err == nil {
			return db, nil
		}
		// Credenciales o base inexistente: reintentar no sirve.
		var me *mysql.MySQLError
		if errors.As(err, &me) && (me.Number == mysqlerr.ErAccessDenied || me.Number == mysqlerr.ErBadDB) {
			_ = db.Close()
			return nil, fmt.Errorf("MySQL rechazó la conexión a %s: %w", c.Addr(), err)
		}
		if time.Now().Add(wait).After(deadline) || ctx.Err() != nil {
			_ = db.Close()
			return nil, fmt.Errorf("MySQL no respondió en %s (%s, %d intentos): %w", c.Addr(), c.ConnectTimeout, attempt, err)
		}
		log.Warn("MySQL aún no responde; reintentando", "intento", attempt, "error", err)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			_ = db.Close()
			return nil, ctx.Err()
		}
		if wait < 2*time.Second {
			wait *= 2
		}
	}
}

// SchemaVersion devuelve la última versión registrada en schema_migraciones.
func SchemaVersion(ctx context.Context, db *sql.DB) (string, error) {
	var v string
	err := db.QueryRowContext(ctx,
		"SELECT version FROM schema_migraciones ORDER BY version DESC LIMIT 1").Scan(&v)
	if err != nil {
		return "", fmt.Errorf("leer schema_migraciones: %w", err)
	}
	return v, nil
}

// PendingOutbox cuenta los eventos de auditoría aún no copiados a MongoDB.
func PendingOutbox(ctx context.Context, db *sql.DB) (int64, error) {
	var n int64
	err := db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM bitacora WHERE publicado_en IS NULL").Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("contar outbox pendiente: %w", err)
	}
	return n, nil
}

// Translate convierte errores de database/sql y del driver en *apperr.Error.
// Los repositorios deben devolver siempre Translate(err).
func Translate(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae
	}
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.NotFound("El registro no existe.").WithCause(err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return apperr.Unavailable("La base de datos tardó demasiado en responder.").WithCause(err)
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		return mysqlerr.Classify(me.Number, string(me.SQLState[:]), me.Message)
	}
	return apperr.Internal(err)
}

// WithTx ejecuta fn dentro de una transacción. Si fn devuelve error o entra en pánico,
// hace rollback; si termina bien, hace commit. El error se devuelve ya traducido.
func WithTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Translate(err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = fn(tx); err != nil {
		return Translate(err)
	}
	if err = tx.Commit(); err != nil {
		return Translate(err)
	}
	return nil
}
