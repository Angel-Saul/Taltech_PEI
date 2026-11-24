package mongodb

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"sei-api/internal/audit"
)

// AuditStore implementa audit.Sink y audit.Reader sobre la colección audit_events.
type AuditStore struct{ coll *mongo.Collection }

// NewAuditStore crea el acceso a audit_events.
func NewAuditStore(c *Client) *AuditStore {
	return &AuditStore{coll: c.db.Collection(AuditCollection)}
}

// Upsert inserta los documentos que no existan, identificados por event_id.
// $setOnInsert hace que reenviar un evento ya publicado no lo modifique ni lo duplique.
func (s *AuditStore) Upsert(ctx context.Context, docs []audit.Doc) error {
	if len(docs) == 0 {
		return nil
	}
	models := make([]mongo.WriteModel, len(docs))
	for i, d := range docs {
		models[i] = mongo.NewUpdateOneModel().
			SetFilter(bson.D{{Key: "event_id", Value: d.EventID}}).
			SetUpdate(bson.D{{Key: "$setOnInsert", Value: d}}).
			SetUpsert(true)
	}
	_, err := s.coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	// Dos publicaciones simultáneas del mismo evento pueden chocar en el índice único:
	// el documento ya existe, que es el resultado buscado.
	if err != nil && !mongo.IsDuplicateKeyError(err) {
		return fmt.Errorf("escribir en %s: %w", AuditCollection, err)
	}
	return nil
}

// Find consulta audit_events con filtros fijos (nunca se pasa JSON del cliente
// como filtro, lo que evita la inyección NoSQL).
func (s *AuditStore) Find(ctx context.Context, q audit.Query) ([]audit.Doc, int64, error) {
	filter := mongoFilter(q)
	total, err := s.coll.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("contar %s: %w", AuditCollection, err)
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "ocurrido_en", Value: -1}, {Key: "mysql_id", Value: -1}}).
		SetSkip(q.Offset()).
		SetLimit(int64(q.Limit))
	cur, err := s.coll.Find(ctx, filter, opts)
	if err != nil {
		return nil, 0, fmt.Errorf("consultar %s: %w", AuditCollection, err)
	}
	var docs []audit.Doc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, fmt.Errorf("leer %s: %w", AuditCollection, err)
	}
	return docs, total, nil
}

// Count devuelve cuántos documentos hay en la colección.
func (s *AuditStore) Count(ctx context.Context) (int64, error) {
	return s.coll.CountDocuments(ctx, bson.D{})
}

func mongoFilter(q audit.Query) bson.D {
	f := bson.D{}
	if q.UsuarioID != nil {
		f = append(f, bson.E{Key: "actor.usuario_id", Value: *q.UsuarioID})
	}
	if q.Entidad != "" {
		f = append(f, bson.E{Key: "entidad.tipo", Value: q.Entidad})
	}
	if q.EntidadID != nil {
		f = append(f, bson.E{Key: "entidad.id", Value: *q.EntidadID})
	}
	if q.EventoID != nil {
		f = append(f, bson.E{Key: "contexto.evento_id", Value: *q.EventoID})
	}
	if q.ProyectoID != nil {
		f = append(f, bson.E{Key: "$or", Value: bson.A{
			bson.D{{Key: "entidad.tipo", Value: "proyectos"}, {Key: "entidad.id", Value: *q.ProyectoID}},
			bson.D{{Key: "contexto.proyecto_id", Value: *q.ProyectoID}},
		}})
	}
	if q.Categoria != "" {
		f = append(f, bson.E{Key: "categoria", Value: q.Categoria})
	}
	if q.Accion != "" {
		f = append(f, bson.E{Key: "accion", Value: q.Accion})
	}
	if q.Desde != nil || q.Hasta != nil {
		r := bson.D{}
		if q.Desde != nil {
			r = append(r, bson.E{Key: "$gte", Value: q.Desde.UTC()})
		}
		if q.Hasta != nil {
			r = append(r, bson.E{Key: "$lt", Value: q.Hasta.UTC()})
		}
		f = append(f, bson.E{Key: "ocurrido_en", Value: r})
	}
	return f
}
