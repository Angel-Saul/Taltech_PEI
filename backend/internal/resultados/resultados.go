package resultados

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/eventos"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// Límites de los resultados de un evento.
const (
	MaxResultados  = 50
	MaxLugar       = 1000
	MaxLugaresAuto = 10
)

// Resultado es un lugar o una mención de un proyecto.
type Resultado struct {
	ID            int64    `json:"id"`
	ProyectoID    int64    `json:"proyecto_id"`
	Proyecto      string   `json:"proyecto"`
	CarreraSiglas string   `json:"carrera_siglas"`
	Grupo         string   `json:"grupo"`
	PuntajeFinal  *float64 `json:"puntaje_final"`
	Lugar         *int     `json:"lugar"`
	Mencion       *string  `json:"mencion"`
}

// Resultados son los resultados de un evento.
type Resultados struct {
	EventoID    int64       `json:"evento_id"`
	Evento      string      `json:"evento"`
	Publicado   bool        `json:"publicado"`
	PublicadoEn *time.Time  `json:"publicado_en"`
	Items       []Resultado `json:"items"`
	// Advertencias señala lugares que no siguen el orden del puntaje (no impiden guardar).
	Advertencias []string `json:"advertencias,omitempty"`
}

// ResultadoInput es un lugar o una mención (al menos uno de los dos).
type ResultadoInput struct {
	ProyectoID int64   `json:"proyecto_id"`
	Lugar      *int    `json:"lugar"`
	Mencion    *string `json:"mencion"`
}

// ValidateResultados revisa la lista y la deja limpia.
func ValidateResultados(v validate.Errors, in []ResultadoInput) []ResultadoInput {
	if len(in) > MaxResultados {
		v.Add("resultados", fmt.Sprintf("Como máximo %d resultados por evento.", MaxResultados))
		return in
	}
	out := make([]ResultadoInput, len(in))
	proyectos, lugares := map[int64]int{}, map[int]int{}
	for i, r := range in {
		f := fmt.Sprintf("resultados[%d]", i)
		v.Positive(f+".proyecto_id", r.ProyectoID)
		if j, dup := proyectos[r.ProyectoID]; dup && r.ProyectoID > 0 {
			v.Add(f+".proyecto_id", fmt.Sprintf("El proyecto ya aparece en resultados[%d]: pon el lugar y la mención en el mismo renglón.", j))
		}
		proyectos[r.ProyectoID] = i
		if r.Mencion != nil {
			t := v.Text(f+".mencion", *r.Mencion, false, 0, 150)
			r.Mencion = nil
			if t != "" {
				r.Mencion = &t
			}
		}
		if r.Lugar != nil {
			v.IntRange(f+".lugar", *r.Lugar, 1, MaxLugar)
			if j, dup := lugares[*r.Lugar]; dup {
				v.Add(f+".lugar", fmt.Sprintf("El lugar %d ya es de resultados[%d].", *r.Lugar, j))
			}
			lugares[*r.Lugar] = i
		}
		if r.Lugar == nil && r.Mencion == nil {
			v.Add(f, "Indica un lugar, una mención o ambos.")
		}
		out[i] = r
	}
	return out
}

// Advertencias compara los lugares con el puntaje: un proyecto con mejor lugar no debería
// tener menos puntaje que otro con peor lugar.
func Advertencias(items []Resultado) []string {
	var conLugar []Resultado
	for _, r := range items {
		if r.Lugar != nil && r.PuntajeFinal != nil {
			conLugar = append(conLugar, r)
		}
	}
	sort.Slice(conLugar, func(i, j int) bool { return *conLugar[i].Lugar < *conLugar[j].Lugar })
	var out []string
	for i := 1; i < len(conLugar); i++ {
		a, b := conLugar[i-1], conLugar[i]
		if cents(*a.PuntajeFinal) < cents(*b.PuntajeFinal) {
			out = append(out, fmt.Sprintf("\"%s\" (lugar %d, %.2f) tiene menos puntaje que \"%s\" (lugar %d, %.2f).",
				a.Proyecto, *a.Lugar, *a.PuntajeFinal, b.Proyecto, *b.Lugar, *b.PuntajeFinal))
		}
	}
	return out
}

func (s Service) load(ctx context.Context, q querier, eventoID int64) (*Resultados, error) {
	nombre, _, err := evento(ctx, q, eventoID, false)
	if err != nil {
		return nil, err
	}
	out := &Resultados{EventoID: eventoID, Evento: nombre, Items: []Resultado{}}
	rows, err := q.QueryContext(ctx, `SELECT r.id, r.proyecto_id, p.nombre, c.siglas, g.nombre, p.puntaje_final, r.lugar, r.mencion, r.publicado_en
		FROM resultados r JOIN proyectos p ON p.id = r.proyecto_id
		JOIN carreras c ON c.id = p.carrera_id JOIN grupos g ON g.id = p.grupo_id
		WHERE r.evento_id = ? ORDER BY r.lugar IS NULL, r.lugar, p.nombre, r.id`, eventoID)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r Resultado
		var pf sql.NullFloat64
		var lugar sql.NullInt64
		var mencion sql.NullString
		var pub sql.NullTime
		if err := rows.Scan(&r.ID, &r.ProyectoID, &r.Proyecto, &r.CarreraSiglas, &r.Grupo, &pf, &lugar, &mencion, &pub); err != nil {
			return nil, mysqldb.Translate(err)
		}
		if pf.Valid {
			r.PuntajeFinal = &pf.Float64
		}
		if lugar.Valid {
			n := int(lugar.Int64)
			r.Lugar = &n
		}
		if mencion.Valid {
			r.Mencion = &mencion.String
		}
		if pub.Valid {
			t := pub.Time.UTC()
			out.Publicado, out.PublicadoEn = true, &t
		}
		out.Items = append(out.Items, r)
	}
	if err := rows.Err(); err != nil {
		return nil, mysqldb.Translate(err)
	}
	out.Advertencias = Advertencias(out.Items)
	return out, nil
}

// Get devuelve los resultados. Publicados: los ve cualquiera (Manual 10.2). Sin publicar:
// solo quien puede publicarlos; para los demás, 404.
func (s Service) Get(ctx context.Context, eventoID int64, puedePublicar bool) (*Resultados, error) {
	r, err := s.load(ctx, s.DB, eventoID)
	if err != nil {
		return nil, err
	}
	if !r.Publicado {
		if !puedePublicar {
			return nil, apperr.NotFound("Los resultados del evento todavía no se publican.")
		}
		return r, nil
	}
	r.Advertencias = nil
	return r, nil
}

// requireEditable exige un evento en curso o concluido con los resultados sin publicar.
func (s Service) requireEditable(ctx context.Context, tx *sql.Tx, eventoID int64) error {
	_, estado, err := evento(ctx, tx, eventoID, true)
	if err != nil {
		return err
	}
	if estado != eventos.EstEnCurso && estado != eventos.EstConcluido {
		return apperr.BusinessRule("El evento está " + estado + ": no tiene resultados.")
	}
	var publicados int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resultados WHERE evento_id = ? AND publicado_en IS NOT NULL`, eventoID).
		Scan(&publicados); err != nil {
		return err
	}
	if publicados > 0 {
		return apperr.BusinessRule("Los resultados ya están publicados: despublícalos antes de cambiarlos.")
	}
	return nil
}

// Save reemplaza el borrador de resultados del evento. Solo los proyectos evaluados del
// evento pueden recibir lugar o mención. Una lista vacía borra el borrador.
func (s Service) Save(ctx context.Context, p auth.Principal, eventoID int64, in []ResultadoInput, meta audit.Meta) (*Resultados, error) {
	v := validate.New()
	in = ValidateResultados(v, in)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Resultados
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if err := s.requireEditable(ctx, tx, eventoID); err != nil {
			return err
		}
		if err := checkProyectos(ctx, tx, eventoID, in); err != nil {
			return err
		}
		before, err := s.load(ctx, tx, eventoID)
		if err != nil {
			return err
		}
		if err := replace(ctx, tx, eventoID, in); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, eventoID); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "guardar_resultados", eventoID, auditItems(before.Items), auditItems(out.Items))
	})
	return out, err
}

func replace(ctx context.Context, tx *sql.Tx, eventoID int64, in []ResultadoInput) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM resultados WHERE evento_id = ?`, eventoID); err != nil {
		return err
	}
	for _, r := range in {
		if _, err := tx.ExecContext(ctx, `INSERT INTO resultados (evento_id, proyecto_id, lugar, mencion) VALUES (?, ?, ?, ?)`,
			eventoID, r.ProyectoID, r.Lugar, r.Mencion); err != nil {
			return err
		}
	}
	return nil
}

func checkProyectos(ctx context.Context, tx *sql.Tx, eventoID int64, in []ResultadoInput) error {
	v := validate.New()
	for i, r := range in {
		var ev int64
		var estatus string
		err := tx.QueryRowContext(ctx, `SELECT evento_id, estatus FROM proyectos WHERE id = ? AND eliminado_en IS NULL`, r.ProyectoID).
			Scan(&ev, &estatus)
		f := fmt.Sprintf("resultados[%d].proyecto_id", i)
		switch {
		case err == sql.ErrNoRows:
			v.Add(f, "El proyecto no existe.")
		case err != nil:
			return err
		case ev != eventoID:
			v.Add(f, "El proyecto no pertenece a este evento.")
		case estatus != "evaluado":
			v.Add(f, "El proyecto está "+estatus+": solo los proyectos evaluados reciben lugar o mención.")
		}
	}
	return v.Err()
}

// DesdeRanking arma el borrador con los primeros n lugares del ranking. Si hay un empate
// dentro de esos lugares, no decide: pide asignarlos a mano.
func (s Service) DesdeRanking(ctx context.Context, p auth.Principal, eventoID int64, lugares int, meta audit.Meta) (*Resultados, error) {
	v := validate.New()
	v.IntRange("lugares", lugares, 1, MaxLugaresAuto)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Resultados
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if err := s.requireEditable(ctx, tx, eventoID); err != nil {
			return err
		}
		rk, err := s.ranking(ctx, tx, eventoID)
		if err != nil {
			return err
		}
		if len(rk.Evaluados) == 0 {
			return apperr.BusinessRule("El evento todavía no tiene proyectos evaluados.")
		}
		in, err := TopN(rk.Evaluados, lugares)
		if err != nil {
			return err
		}
		before, err := s.load(ctx, tx, eventoID)
		if err != nil {
			return err
		}
		if err := replace(ctx, tx, eventoID, in); err != nil {
			return err
		}
		if out, err = s.load(ctx, tx, eventoID); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "generar_resultados", eventoID, auditItems(before.Items), auditItems(out.Items))
	})
	return out, err
}

// TopN toma los primeros n lugares del ranking. Error 409 si dos proyectos empatan dentro
// de esos lugares (la tabla no admite dos proyectos en el mismo lugar).
func TopN(ranking []Lugar, n int) ([]ResultadoInput, error) {
	var out []ResultadoInput
	for i, l := range ranking {
		if l.Posicion > n {
			break
		}
		if l.Empate {
			var empatados []string
			for _, o := range ranking[i:] {
				if o.Posicion != l.Posicion {
					break
				}
				empatados = append(empatados, "\""+o.Nombre+"\"")
			}
			return nil, apperr.BusinessRule(fmt.Sprintf("Hay un empate en el lugar %d entre %s: asigna esos lugares a mano.",
				l.Posicion, strings.Join(empatados, " y ")))
		}
		lugar := l.Posicion
		out = append(out, ResultadoInput{ProyectoID: l.ProyectoID, Lugar: &lugar})
	}
	return out, nil
}

// Publish publica los resultados (quedan visibles para todos). No se publica mientras haya
// evaluaciones finales abiertas, porque el puntaje todavía puede cambiar.
func (s Service) Publish(ctx context.Context, p auth.Principal, eventoID int64, meta audit.Meta) (*Resultados, error) {
	var out *Resultados
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if err := s.requireEditable(ctx, tx, eventoID); err != nil {
			return err
		}
		var total, abiertas int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resultados WHERE evento_id = ?`, eventoID).Scan(&total); err != nil {
			return err
		}
		if total == 0 {
			return apperr.BusinessRule("No hay resultados para publicar: guárdalos primero.")
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM evaluaciones x JOIN rubricas rb ON rb.id = x.rubrica_id
			JOIN proyectos p ON p.id = x.proyecto_id
			WHERE x.evento_id = ? AND rb.fase = 'final' AND x.estado = 'en_proceso' AND p.eliminado_en IS NULL`, eventoID).
			Scan(&abiertas); err != nil {
			return err
		}
		if abiertas > 0 {
			return apperr.BusinessRule(fmt.Sprintf("Hay %d evaluación(es) final(es) en proceso: complétalas antes de publicar.", abiertas))
		}
		var noEvaluados int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resultados r JOIN proyectos p ON p.id = r.proyecto_id
			WHERE r.evento_id = ? AND (p.estatus <> 'evaluado' OR p.eliminado_en IS NOT NULL)`, eventoID).Scan(&noEvaluados); err != nil {
			return err
		}
		if noEvaluados > 0 {
			return apperr.BusinessRule(fmt.Sprintf("%d proyecto(s) del borrador ya no están evaluados (se reabrió su evaluación): corrige el borrador.", noEvaluados))
		}
		if _, err := tx.ExecContext(ctx, `UPDATE resultados SET publicado_en = UTC_TIMESTAMP() WHERE evento_id = ?`, eventoID); err != nil {
			return err
		}
		var err error
		if out, err = s.load(ctx, tx, eventoID); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "publicar_resultados", eventoID, nil, auditItems(out.Items))
	})
	return out, err
}

// Unpublish retira la publicación para corregir los resultados.
func (s Service) Unpublish(ctx context.Context, p auth.Principal, eventoID int64, meta audit.Meta) (*Resultados, error) {
	var out *Resultados
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, _, err := evento(ctx, tx, eventoID, true); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE resultados SET publicado_en = NULL WHERE evento_id = ? AND publicado_en IS NOT NULL`, eventoID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return apperr.BusinessRule("Los resultados no están publicados.")
		}
		if out, err = s.load(ctx, tx, eventoID); err != nil {
			return err
		}
		return record(ctx, tx, p, meta, "despublicar_resultados", eventoID, nil, nil)
	})
	return out, err
}

func auditItems(items []Resultado) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, r := range items {
		out = append(out, map[string]any{"proyecto_id": r.ProyectoID, "lugar": r.Lugar, "mencion": r.Mencion})
	}
	return out
}

func record(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, action string, eventoID int64, before, after any) error {
	e := audit.Event{Category: audit.CatResultado, Action: action, Entity: "eventos", EntityID: audit.Int64(eventoID),
		Actor: p.Actor(), Meta: meta, Extra: map[string]any{"evento_id": eventoID}}
	if before != nil {
		e.Before = map[string]any{"resultados": before}
	}
	if after != nil {
		e.After = map[string]any{"resultados": after}
	}
	_, err := audit.Insert(ctx, tx, e)
	return err
}
