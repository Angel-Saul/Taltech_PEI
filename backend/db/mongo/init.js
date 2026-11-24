// =====================================================================
// PEI · Inicialización de MongoDB (base pei_docs)
// Ejecutar con mongosh (se puede repetir sin efectos secundarios):
//   mongosh "mongodb://localhost:27017" db/mongo/init.js
//
// Colección audit_events: historial de auditoría (RN-05).
// La fuente de verdad del envío es la tabla bitacora de MySQL (outbox);
// esta colección se puede reconstruir completa con `sei-api audit replay`.
// =====================================================================

const dbName = "pei_docs";
const pei = db.getSiblingDB(dbName);

const auditValidator = {
  $jsonSchema: {
    bsonType: "object",
    required: ["event_id", "ocurrido_en", "categoria", "accion", "entidad"],
    properties: {
      event_id:    { bsonType: "string", minLength: 36, maxLength: 36,
                     description: "UUID de bitacora.evento_uuid en MySQL" },
      ocurrido_en: { bsonType: "date" },
      categoria:   { enum: ["autenticacion", "usuario", "catalogo", "evento", "proyecto",
                            "rubrica", "evaluacion", "resultado", "general"] },
      accion:      { bsonType: "string", maxLength: 40 },
      actor: {
        bsonType: ["object", "null"],
        properties: {
          usuario_id: { bsonType: ["long", "int", "null"] },
          email:      { bsonType: ["string", "null"] },
          rol:        { bsonType: ["string", "null"] }
        }
      },
      entidad: {
        bsonType: "object",
        required: ["tipo"],
        properties: {
          tipo: { bsonType: "string", maxLength: 50 },
          id:   { bsonType: ["long", "int", "null"] }
        }
      },
      contexto: { bsonType: ["object", "null"] },
      cambios:  { bsonType: ["object", "null"] },
      request:  { bsonType: ["object", "null"] },
      mysql_id: { bsonType: ["long", "int"], description: "bitacora.id en MySQL" }
    }
  }
};

const existentes = pei.getCollectionNames();

if (!existentes.includes("audit_events")) {
  pei.createCollection("audit_events", {
    validator: auditValidator,
    validationLevel: "strict",
    validationAction: "error"
  });
  print("Colección audit_events creada.");
} else {
  pei.runCommand({ collMod: "audit_events", validator: auditValidator,
                   validationLevel: "strict", validationAction: "error" });
  print("Colección audit_events ya existía: validador actualizado.");
}

const audit = pei.getCollection("audit_events");

// event_id único: hace idempotente la publicación desde el outbox
audit.createIndex({ event_id: 1 }, { unique: true, name: "uq_event_id" });
// Historial de una entidad (p. ej. línea de tiempo de un proyecto)
audit.createIndex({ "entidad.tipo": 1, "entidad.id": 1, ocurrido_en: -1 }, { name: "idx_entidad_fecha" });
// Actividad de un usuario
audit.createIndex({ "actor.usuario_id": 1, ocurrido_en: -1 }, { name: "idx_actor_fecha" });
// Todo lo ocurrido en un evento o en un proyecto
audit.createIndex({ "contexto.evento_id": 1, ocurrido_en: -1 }, { name: "idx_evento_fecha" });
audit.createIndex({ "contexto.proyecto_id": 1, ocurrido_en: -1 }, { name: "idx_proyecto_fecha" });
// Filtro por categoría
audit.createIndex({ categoria: 1, ocurrido_en: -1 }, { name: "idx_categoria_fecha" });

print("Índices de audit_events:");
audit.getIndexes().forEach(i => print("  - " + i.name));
print("Documentos en audit_events: " + audit.countDocuments());
