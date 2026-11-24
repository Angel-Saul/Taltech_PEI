package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"sei-api/internal/health"
	"sei-api/internal/platform/mongodb"
	"sei-api/internal/platform/mysqldb"
)

// MySQLCheck comprueba que MySQL responde y que el esquema es la versión esperada.
// Es crítica: sin MySQL la API no puede operar.
func MySQLCheck(db *sql.DB, expectedSchema string) health.Check {
	return health.Check{
		Name:     "mysql",
		Critical: true,
		Run: func(ctx context.Context) (map[string]any, error) {
			if err := db.PingContext(ctx); err != nil {
				return nil, fmt.Errorf("sin conexión: %w", err)
			}
			version, err := mysqldb.SchemaVersion(ctx, db)
			details := map[string]any{"esquema_esperado": expectedSchema}
			if err != nil {
				return details, err
			}
			details["esquema"] = version
			st := db.Stats()
			details["conexiones_abiertas"] = st.OpenConnections
			details["conexiones_en_uso"] = st.InUse
			if version < expectedSchema {
				return details, fmt.Errorf("esquema %s desactualizado: se requiere %s", version, expectedSchema)
			}
			return details, nil
		},
	}
}

// MongoCheck comprueba que MongoDB responde y que existe la colección de auditoría.
// No es crítica salvo que MONGO_REQUIRED=true: la auditoría se acumula en MySQL (outbox).
func MongoCheck(m *mongodb.Client, database string, critical bool) health.Check {
	return health.Check{
		Name:     "mongodb",
		Critical: critical,
		Run: func(ctx context.Context) (map[string]any, error) {
			details := map[string]any{"base": database}
			if m == nil {
				return details, errors.New("cliente no inicializado")
			}
			if err := m.Ping(ctx); err != nil {
				return details, fmt.Errorf("sin conexión: %w", err)
			}
			ok, err := m.HasCollection(ctx, mongodb.AuditCollection)
			if err != nil {
				return details, fmt.Errorf("listar colecciones: %w", err)
			}
			details["coleccion_auditoria"] = ok
			if !ok {
				return details, fmt.Errorf("falta la colección %s: ejecuta db/mongo/init.js", mongodb.AuditCollection)
			}
			return details, nil
		},
	}
}

// OutboxCheck informa cuántos eventos de auditoría esperan copiarse a MongoDB.
// Falla (sin ser crítica) si la cola supera el umbral, señal de que MongoDB lleva tiempo caído.
// stats (opcional) agrega el estado del publicador: última publicación y último error.
func OutboxCheck(db *sql.DB, threshold int64, stats func() map[string]any) health.Check {
	return health.Check{
		Name:     "outbox_auditoria",
		Critical: false,
		Run: func(ctx context.Context) (map[string]any, error) {
			n, err := mysqldb.PendingOutbox(ctx, db)
			if err != nil {
				return nil, err
			}
			details := map[string]any{"pendientes": n, "umbral": threshold}
			if stats != nil {
				details["publicador"] = stats()
			}
			if n > threshold {
				return details, fmt.Errorf("%d eventos pendientes de publicar en MongoDB", n)
			}
			return details, nil
		},
	}
}
