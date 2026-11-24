// Package mongodb administra la conexión a MongoDB (base pei_docs).
package mongodb

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"

	"sei-api/internal/config"
)

// AuditCollection es la colección que crea db/mongo/init.js.
const AuditCollection = "audit_events"

// Client envuelve el cliente oficial y la base de datos de trabajo.
type Client struct {
	client *mongo.Client
	db     *mongo.Database
}

// Connect crea el cliente y comprueba la conexión.
//
// El driver se reconecta solo, así que si MongoDB no responde al arrancar y no es
// obligatorio (MONGO_REQUIRED=false) se devuelve el cliente igualmente y solo se
// registra una advertencia: /health mostrará "degradado" hasta que MongoDB vuelva.
func Connect(ctx context.Context, c config.MongoConfig, log *slog.Logger) (*Client, error) {
	opts := options.Client().
		ApplyURI(c.URI).
		SetAppName("sei-api").
		SetConnectTimeout(c.ConnectTimeout).
		SetServerSelectionTimeout(c.ConnectTimeout).
		// Los subdocumentos se leen como mapas (bson.M) para que se serialicen a JSON limpio.
		SetBSONOptions(&options.BSONOptions{DefaultDocumentM: true})

	mc, err := mongo.Connect(opts)
	if err != nil {
		return nil, fmt.Errorf("configurar cliente de MongoDB: %w", err)
	}
	cl := &Client{client: mc, db: mc.Database(c.Database)}

	pctx, cancel := context.WithTimeout(ctx, c.ConnectTimeout)
	defer cancel()
	if err := cl.Ping(pctx); err != nil {
		if c.Required {
			_ = mc.Disconnect(context.Background())
			return nil, fmt.Errorf("MongoDB no responde en %s: %w", config.RedactURI(c.URI), err)
		}
		log.Warn("MongoDB no responde; la API arranca en modo degradado (la auditoría se acumulará en MySQL)",
			"uri", config.RedactURI(c.URI), "error", err)
	}
	return cl, nil
}

// Ping comprueba que el servidor responde.
func (c *Client) Ping(ctx context.Context) error {
	return c.client.Ping(ctx, readpref.Primary())
}

// HasCollection indica si existe una colección en la base de trabajo.
func (c *Client) HasCollection(ctx context.Context, name string) (bool, error) {
	names, err := c.db.ListCollectionNames(ctx, bson.D{{Key: "name", Value: name}})
	if err != nil {
		return false, err
	}
	return len(names) > 0, nil
}

// Database devuelve la base de trabajo (pei_docs).
func (c *Client) Database() *mongo.Database { return c.db }

// Close cierra las conexiones; espera a que terminen las operaciones en curso hasta que ctx expire.
func (c *Client) Close(ctx context.Context) error {
	return c.client.Disconnect(ctx)
}

// Timeout por defecto para operaciones simples.
const opTimeout = 5 * time.Second

// OpContext deriva un contexto con el timeout por defecto.
func OpContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, opTimeout)
}
