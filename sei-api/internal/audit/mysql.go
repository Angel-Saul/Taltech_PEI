package audit

import (
	"context"
	"database/sql"
	"strings"

	"sei-api/internal/platform/mysqldb"
)

// MySQLOutbox implementa Outbox y Reader (respaldo) sobre la tabla bitacora.
type MySQLOutbox struct{ DB *sql.DB }

const recordColumns = `
	id, evento_uuid, usuario_id, categoria, entidad, entidad_id, accion,
	CAST(valores_anteriores AS CHAR), CAST(valores_nuevos AS CHAR), CAST(contexto AS CHAR),
	ip, creado_en`

type rowScanner interface{ Scan(dest ...any) error }

func scanRecord(s rowScanner) (Record, error) {
	var r Record
	var uid, eid sql.NullInt64
	var antes, despues, contexto, ip sql.NullString
	if err := s.Scan(&r.ID, &r.UUID, &uid, &r.Categoria, &r.Entidad, &eid, &r.Accion,
		&antes, &despues, &contexto, &ip, &r.CreadoEn); err != nil {
		return r, err
	}
	if uid.Valid {
		r.UsuarioID = &uid.Int64
	}
	if eid.Valid {
		r.EntidadID = &eid.Int64
	}
	if antes.Valid {
		r.Antes = []byte(antes.String)
	}
	if despues.Valid {
		r.Despues = []byte(despues.String)
	}
	if contexto.Valid {
		r.Contexto = []byte(contexto.String)
	}
	r.IP = ip.String
	r.CreadoEn = r.CreadoEn.UTC()
	return r, nil
}

func scanRecords(rows *sql.Rows) ([]Record, error) {
	defer rows.Close()
	var out []Record
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Process: ver Outbox. Usa FOR UPDATE SKIP LOCKED, así que si algún día corren dos
// instancias del backend, cada una toma lotes distintos sin bloquearse.
func (o MySQLOutbox) Process(ctx context.Context, limit int, handle func(context.Context, []Record) error) (int, error) {
	var published int
	var handleErr error
	err := mysqldb.WithTx(ctx, o.DB, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT`+recordColumns+`
			FROM bitacora WHERE publicado_en IS NULL
			ORDER BY id LIMIT ? FOR UPDATE SKIP LOCKED`, limit)
		if err != nil {
			return err
		}
		recs, err := scanRecords(rows)
		if err != nil || len(recs) == 0 {
			return err
		}
		ids := make([]any, len(recs))
		for i, r := range recs {
			ids[i] = r.ID
		}
		in := placeholders(len(ids))

		if handleErr = handle(ctx, recs); handleErr != nil {
			msg := handleErr.Error()
			if len(msg) > 500 {
				msg = msg[:500]
			}
			// Se guarda el intento fallido y se confirma: los eventos siguen pendientes.
			_, err = tx.ExecContext(ctx,
				`UPDATE bitacora SET intentos = intentos + 1, ultimo_error = ? WHERE id IN (`+in+`)`,
				append([]any{msg}, ids...)...)
			return err
		}
		if _, err = tx.ExecContext(ctx,
			`UPDATE bitacora SET publicado_en = UTC_TIMESTAMP(), ultimo_error = NULL WHERE id IN (`+in+`)`,
			ids...); err != nil {
			return err
		}
		published = len(recs)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return published, handleErr
}

// Page: ver Outbox.
func (o MySQLOutbox) Page(ctx context.Context, afterID int64, limit int) ([]Record, error) {
	rows, err := o.DB.QueryContext(ctx,
		`SELECT`+recordColumns+` FROM bitacora WHERE id > ? ORDER BY id LIMIT ?`, afterID, limit)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	recs, err := scanRecords(rows)
	return recs, mysqldb.Translate(err)
}

// MarkPublished: ver Outbox.
func (o MySQLOutbox) MarkPublished(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	_, err := o.DB.ExecContext(ctx, `UPDATE bitacora SET publicado_en = UTC_TIMESTAMP(), ultimo_error = NULL
		WHERE publicado_en IS NULL AND id IN (`+placeholders(len(ids))+`)`, args...)
	return mysqldb.Translate(err)
}

// Pending: ver Outbox.
func (o MySQLOutbox) Pending(ctx context.Context) (int64, error) {
	return mysqldb.PendingOutbox(ctx, o.DB)
}

// Find implementa Reader directamente sobre bitacora (respaldo cuando MongoDB no está).
func (o MySQLOutbox) Find(ctx context.Context, q Query) ([]Doc, int64, error) {
	where, args := mysqlFilter(q)
	var total int64
	if err := o.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM bitacora`+where, args...).Scan(&total); err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	rows, err := o.DB.QueryContext(ctx, `SELECT`+recordColumns+` FROM bitacora`+where+
		` ORDER BY creado_en DESC, id DESC LIMIT ? OFFSET ?`, append(args, q.Limit, q.Offset())...)
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	recs, err := scanRecords(rows)
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	docs := make([]Doc, len(recs))
	for i, r := range recs {
		docs[i] = ToDoc(r)
	}
	return docs, total, nil
}

// mysqlFilter traduce Query a SQL. Los nombres de columna son fijos; los valores van como parámetros.
func mysqlFilter(q Query) (string, []any) {
	var conds []string
	var args []any
	add := func(cond string, vals ...any) {
		conds = append(conds, cond)
		args = append(args, vals...)
	}
	const jsonInt = "CAST(JSON_UNQUOTE(JSON_EXTRACT(contexto, '$.%s')) AS SIGNED)"
	if q.UsuarioID != nil {
		add("usuario_id = ?", *q.UsuarioID)
	}
	if q.Entidad != "" {
		add("entidad = ?", q.Entidad)
	}
	if q.EntidadID != nil {
		add("entidad_id = ?", *q.EntidadID)
	}
	if q.EventoID != nil {
		add(strings.Replace(jsonInt, "%s", "evento_id", 1)+" = ?", *q.EventoID)
	}
	if q.ProyectoID != nil {
		add("((entidad = 'proyectos' AND entidad_id = ?) OR "+
			strings.Replace(jsonInt, "%s", "proyecto_id", 1)+" = ?)", *q.ProyectoID, *q.ProyectoID)
	}
	if q.Categoria != "" {
		add("categoria = ?", q.Categoria)
	}
	if q.Accion != "" {
		add("accion = ?", q.Accion)
	}
	if q.Desde != nil {
		add("creado_en >= ?", q.Desde.UTC())
	}
	if q.Hasta != nil {
		add("creado_en < ?", q.Hasta.UTC())
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
