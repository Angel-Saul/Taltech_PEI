package usuarios

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
	"sei-api/internal/platform/mysqldb"
	"sei-api/internal/validate"
)

// Service implementa la administración de usuarios sobre MySQL.
type Service struct {
	DB     *sql.DB
	Hasher auth.Hasher
}

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

const userSelect = `SELECT u.id, u.nombre, u.apellido, u.email, u.foto_url, r.nombre, u.activo,
	(u.bloqueado_hasta IS NOT NULL AND u.bloqueado_hasta > UTC_TIMESTAMP()),
	u.debe_cambiar_password, u.ultimo_acceso, u.fecha_creacion,
	(SELECT GROUP_CONCAT(p.nombre ORDER BY p.bit_mask SEPARATOR ',')
	   FROM usuario_permisos up JOIN permisos p ON p.id = up.permiso_id WHERE up.usuario_id = u.id),
	e.matricula, e.grupo_id, g.nombre, g.periodo, g.carrera_id, c.siglas,
	ev.usuario_id IS NOT NULL, ev.tipo, ev.institucion, ev.especialidad`

const userFrom = ` FROM usuarios u
	JOIN roles r ON r.id = u.rol_id
	LEFT JOIN estudiantes e ON e.usuario_id = u.id
	LEFT JOIN grupos g ON g.id = e.grupo_id
	LEFT JOIN carreras c ON c.id = g.carrera_id
	LEFT JOIN evaluadores ev ON ev.usuario_id = u.id`

func scanUsuario(s interface{ Scan(...any) error }) (*Usuario, error) {
	var u Usuario
	var foto, extra, matricula, grupo, periodo, siglas, tipo, inst, esp sql.NullString
	var grupoID, carreraID sql.NullInt64
	var ultimo sql.NullTime
	var hasEval bool
	err := s.Scan(&u.ID, &u.Nombre, &u.Apellido, &u.Email, &foto, &u.Rol, &u.Activo, &u.Bloqueado,
		&u.MustChangePass, &ultimo, &u.FechaCreacion, &extra,
		&matricula, &grupoID, &grupo, &periodo, &carreraID, &siglas,
		&hasEval, &tipo, &inst, &esp)
	if err != nil {
		return nil, err
	}
	if foto.Valid {
		u.FotoURL = &foto.String
	}
	if ultimo.Valid {
		t := ultimo.Time.UTC()
		u.UltimoAcceso = &t
	}
	u.FechaCreacion = u.FechaCreacion.UTC()
	u.PermisosExtra = []string{}
	if extra.Valid && extra.String != "" {
		u.PermisosExtra = strings.Split(extra.String, ",")
	}
	if matricula.Valid {
		u.Estudiante = &PerfilEstudiante{Matricula: matricula.String, GrupoID: grupoID.Int64, Grupo: grupo.String,
			Periodo: periodo.String, CarreraID: carreraID.Int64, CarreraSiglas: siglas.String}
	}
	if hasEval {
		pe := &PerfilEvaluador{Tipo: tipo.String}
		if inst.Valid {
			pe.Institucion = &inst.String
		}
		if esp.Valid {
			pe.Especialidad = &esp.String
		}
		u.Evaluador = pe
	}
	return &u, nil
}

func getUsuario(ctx context.Context, q querier, id int64) (*Usuario, error) {
	u, err := scanUsuario(q.QueryRowContext(ctx, userSelect+userFrom+` WHERE u.id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El usuario no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	return u, nil
}

// Get devuelve un usuario.
func (s Service) Get(ctx context.Context, id int64) (*Usuario, error) {
	return getUsuario(ctx, s.DB, id)
}

// List lista usuarios con filtros y paginación.
func (s Service) List(ctx context.Context, f Filtro, pg httpx.Paging) ([]*Usuario, int64, error) {
	var where []string
	var args []any
	if q := strings.TrimSpace(f.Q); q != "" {
		like := httpx.LikePattern(q)
		where = append(where, `(u.nombre LIKE ? OR u.apellido LIKE ? OR u.email LIKE ?
			OR CONCAT(u.nombre, ' ', u.apellido) LIKE ? OR e.matricula LIKE ?)`)
		args = append(args, like, like, like, like, like)
	}
	if f.Rol != "" {
		where, args = append(where, "r.nombre = ?"), append(args, f.Rol)
	}
	if f.Activo != nil {
		where, args = append(where, "u.activo = ?"), append(args, *f.Activo)
	}
	if f.GrupoID != nil {
		where, args = append(where, "e.grupo_id = ?"), append(args, *f.GrupoID)
	}
	if f.CarreraID != nil {
		where, args = append(where, "g.carrera_id = ?"), append(args, *f.CarreraID)
	}
	w := ""
	if len(where) > 0 {
		w = " WHERE " + strings.Join(where, " AND ")
	}
	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+userFrom+w, args...).Scan(&total); err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	rows, err := s.DB.QueryContext(ctx, userSelect+userFrom+w+` ORDER BY u.apellido, u.nombre, u.id LIMIT ? OFFSET ?`,
		append(args, pg.Limit, pg.Offset())...)
	if err != nil {
		return nil, 0, mysqldb.Translate(err)
	}
	defer rows.Close()
	var out []*Usuario
	for rows.Next() {
		u, err := scanUsuario(rows)
		if err != nil {
			return nil, 0, mysqldb.Translate(err)
		}
		out = append(out, u)
	}
	return out, total, mysqldb.Translate(rows.Err())
}

// ---------------------------------------------------------------- Crear

// CreateInput son los datos para crear un usuario administrativo, coordinador o docente.
// Los estudiantes se crean con CreateEstudiante (necesitan matrícula y grupo).
type CreateInput struct {
	Nombre   string `json:"nombre"`
	Apellido string `json:"apellido"`
	Email    string `json:"email"`
	Rol      string `json:"rol"`
	// PasswordTemporal es opcional: si no se envía, se genera una.
	PasswordTemporal string `json:"password_temporal"`
}

func (in *CreateInput) validate(v validate.Errors, allowedRoles ...string) {
	in.Nombre = v.Text("nombre", in.Nombre, true, 1, 100)
	in.Apellido = v.Text("apellido", in.Apellido, true, 1, 100)
	in.Email = v.Email("email", in.Email)
	if len(allowedRoles) > 0 {
		in.Rol = strings.ToLower(strings.TrimSpace(in.Rol))
		v.OneOf("rol", in.Rol, allowedRoles...)
	}
	if in.PasswordTemporal != "" {
		if msg := auth.ValidatePassword(in.PasswordTemporal, in.Email, in.Nombre, in.Apellido); msg != "" {
			v.Add("password_temporal", msg)
		}
	}
}

// Create crea un usuario con contraseña temporal; deberá cambiarla al primer acceso.
func (s Service) Create(ctx context.Context, p auth.Principal, in CreateInput, meta audit.Meta) (*Creado, error) {
	v := validate.New()
	in.validate(v, "administrador", "coordinador", "docente")
	if in.Rol == "estudiante" {
		v["rol"] = "Los estudiantes se registran en /api/v1/estudiantes (requieren matrícula y grupo)."
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Creado
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		var err error
		out, err = s.insertUser(ctx, tx, in, rolIDs[in.Rol])
		if err != nil {
			return err
		}
		return s.audit(ctx, tx, p, meta, "crear", out.Usuario.ID, nil, out.Usuario)
	})
	if err != nil {
		return nil, validate.Conflict(err, usuarioDup)
	}
	return out, nil
}

func (s Service) insertUser(ctx context.Context, tx *sql.Tx, in CreateInput, rolID int) (*Creado, error) {
	pass, generated := in.PasswordTemporal, false
	if pass == "" {
		var err error
		if pass, err = TempPassword(); err != nil {
			return nil, err
		}
		generated = true
	}
	hash, err := s.Hasher.Hash(pass)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO usuarios (nombre, apellido, email, password_hash, rol_id, debe_cambiar_password)
		VALUES (?, ?, ?, ?, ?, 1)`, in.Nombre, in.Apellido, in.Email, hash, rolID)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	u, err := getUsuario(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	out := &Creado{Usuario: u, Aviso: "Deberá cambiar la contraseña en su primer inicio de sesión."}
	if generated {
		out.PasswordTemporal = pass
		out.Aviso = "Entrega esta contraseña temporal al usuario: no se volverá a mostrar. " + out.Aviso
	}
	return out, nil
}

// ---------------------------------------------------------------- Editar

// UpdateInput son los cambios de un usuario (nil = no cambia).
type UpdateInput struct {
	Nombre   *string `json:"nombre"`
	Apellido *string `json:"apellido"`
	Email    *string `json:"email"`
	Rol      *string `json:"rol"`
}

// Update edita datos básicos y el rol. No permite convertir a alguien en estudiante
// ni sacarlo de ese rol (el perfil de estudiante depende de él), ni quitarse a uno
// mismo el rol de administrador, ni dejar el sistema sin administradores activos.
func (s Service) Update(ctx context.Context, p auth.Principal, id int64, in UpdateInput, meta audit.Meta) (*Usuario, error) {
	v := validate.New()
	in.Nombre = v.OptText("nombre", in.Nombre, 1, 100)
	in.Apellido = v.OptText("apellido", in.Apellido, 1, 100)
	if in.Email != nil {
		e := v.Email("email", *in.Email)
		in.Email = &e
	}
	if in.Rol != nil {
		r := strings.ToLower(strings.TrimSpace(*in.Rol))
		v.OneOf("rol", r, "administrador", "coordinador", "docente", "estudiante")
		in.Rol = &r
	}
	if in.Nombre == nil && in.Apellido == nil && in.Email == nil && in.Rol == nil {
		v.Add("_", "No se envió ningún campo para actualizar.")
	}
	if err := v.Err(); err != nil {
		return nil, err
	}

	var out *Usuario
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		var rolID any
		if in.Rol != nil && *in.Rol != before.Rol {
			if *in.Rol == "estudiante" || before.Rol == "estudiante" {
				return apperr.Conflict("No se puede cambiar un usuario hacia o desde el rol estudiante: el perfil académico depende del rol.")
			}
			if before.Rol == "administrador" {
				if id == p.UserID {
					return apperr.Conflict("No puedes quitarte el rol de administrador a ti mismo.")
				}
				if err := requireOtherAdmin(ctx, tx, id); err != nil {
					return err
				}
			}
			rolID = rolIDs[*in.Rol]
		}
		set, args := []string{}, []any{}
		add := func(col string, val *string) {
			if val != nil {
				set, args = append(set, col+" = ?"), append(args, *val)
			}
		}
		add("nombre", in.Nombre)
		add("apellido", in.Apellido)
		add("email", in.Email)
		if rolID != nil {
			set, args = append(set, "rol_id = ?"), append(args, rolID)
		}
		if len(set) > 0 {
			if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET `+strings.Join(set, ", ")+` WHERE id = ?`,
				append(args, id)...); err != nil {
				return err
			}
		}
		// Si cambió el rol, sus sesiones se cierran para que el nuevo token refleje los permisos.
		if rolID != nil {
			if err := revokeSessions(ctx, tx, id); err != nil {
				return err
			}
		}
		if out, err = getUsuario(ctx, tx, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, p, meta, "actualizar", id, before, out)
	})
	if err != nil {
		return nil, validate.Conflict(err, usuarioDup)
	}
	return out, nil
}

// SetActivo activa o desactiva un usuario (Manual 12.1: "desactivar o eliminar").
// Desactivar no borra el historial y cierra sus sesiones. Activar también levanta un
// bloqueo por intentos fallidos.
func (s Service) SetActivo(ctx context.Context, p auth.Principal, id int64, activo bool, meta audit.Meta) (*Usuario, error) {
	var out *Usuario
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if !activo {
			if id == p.UserID {
				return apperr.Conflict("No puedes desactivar tu propia cuenta.")
			}
			if before.Rol == "administrador" {
				if err := requireOtherAdmin(ctx, tx, id); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET activo = 0 WHERE id = ?`, id); err != nil {
				return err
			}
			if err := revokeSessions(ctx, tx, id); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx,
			`UPDATE usuarios SET activo = 1, intentos_fallidos = 0, bloqueado_hasta = NULL WHERE id = ?`, id); err != nil {
			return err
		}
		if out, err = getUsuario(ctx, tx, id); err != nil {
			return err
		}
		action := map[bool]string{true: "activar", false: "desactivar"}[activo]
		return s.audit(ctx, tx, p, meta, action, id, before, out)
	})
	return out, err
}

// ResetPassword asigna una contraseña temporal nueva, obliga a cambiarla y cierra sus sesiones.
func (s Service) ResetPassword(ctx context.Context, p auth.Principal, id int64, meta audit.Meta) (*Creado, error) {
	pass, err := TempPassword()
	if err != nil {
		return nil, apperr.Internal(err)
	}
	hash, err := s.Hasher.Hash(pass)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	var out *Creado
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if _, err := lockUser(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE usuarios SET password_hash = ?, debe_cambiar_password = 1,
			intentos_fallidos = 0, bloqueado_hasta = NULL WHERE id = ?`, hash, id); err != nil {
			return err
		}
		if err := revokeSessions(ctx, tx, id); err != nil {
			return err
		}
		u, err := getUsuario(ctx, tx, id)
		if err != nil {
			return err
		}
		out = &Creado{Usuario: u, PasswordTemporal: pass,
			Aviso: "Entrega esta contraseña temporal al usuario: no se volverá a mostrar. Sus sesiones abiertas se cerraron."}
		return s.audit(ctx, tx, p, meta, "reiniciar_password", id, nil, nil)
	})
	return out, err
}

// SetPermisosExtra reemplaza los permisos adicionales del usuario (RN-10: grants).
func (s Service) SetPermisosExtra(ctx context.Context, p auth.Principal, id int64, nombres []string, meta audit.Meta) (*Usuario, error) {
	ids, err := permissionIDs(nombres)
	if err != nil {
		return nil, err
	}
	var out *Usuario
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM usuario_permisos WHERE usuario_id = ?`, id); err != nil {
			return err
		}
		for _, bit := range ids {
			if _, err := tx.ExecContext(ctx, `INSERT INTO usuario_permisos (usuario_id, permiso_id, otorgado_por)
				SELECT ?, id, ? FROM permisos WHERE bit_mask = ?`, id, p.UserID, bit); err != nil {
				return err
			}
		}
		if out, err = getUsuario(ctx, tx, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, p, meta, "cambiar_permisos", id,
			map[string]any{"permisos_extra": before.PermisosExtra}, map[string]any{"permisos_extra": out.PermisosExtra})
	})
	return out, err
}

// ---------------------------------------------------------------- Roles

// ListRoles devuelve los roles con sus permisos y cuántos usuarios tiene cada uno.
func (s Service) ListRoles(ctx context.Context) ([]Rol, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT r.id, r.nombre, r.descripcion,
		       COALESCE((SELECT BIT_OR(p.bit_mask) FROM rol_permisos rp JOIN permisos p ON p.id = rp.permiso_id
		                 WHERE rp.rol_id = r.id), 0),
		       (SELECT COUNT(*) FROM usuarios u WHERE u.rol_id = r.id)
		FROM roles r ORDER BY r.id`)
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	defer rows.Close()
	out := []Rol{}
	for rows.Next() {
		var r Rol
		var d sql.NullString
		if err := rows.Scan(&r.ID, &r.Nombre, &d, &r.Grants, &r.Usuarios); err != nil {
			return nil, mysqldb.Translate(err)
		}
		if d.Valid {
			r.Descripcion = &d.String
		}
		r.Permisos = auth.Grants(r.Grants).Names()
		out = append(out, r)
	}
	return out, mysqldb.Translate(rows.Err())
}

// SetRolPermisos reemplaza los permisos de un rol. El administrador no puede perder
// usuarios.gestionar (nadie podría volver a administrar). Los tokens ya emitidos
// conservan sus permisos hasta que expiran (máximo 1 hora) o se renuevan.
func (s Service) SetRolPermisos(ctx context.Context, p auth.Principal, rolID int, nombres []string, meta audit.Meta) (*Rol, error) {
	bits, err := permissionIDs(nombres)
	if err != nil {
		return nil, err
	}
	if rolID == rolAdministradorID && !slices.Contains(bits, uint64(auth.PermUsuariosGestionar)) {
		return nil, apperr.Conflict("El rol administrador debe conservar el permiso usuarios.gestionar.")
	}
	var out *Rol
	err = mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		var before uint64
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(BIT_OR(p.bit_mask), 0) FROM roles r
			LEFT JOIN rol_permisos rp ON rp.rol_id = r.id LEFT JOIN permisos p ON p.id = rp.permiso_id
			WHERE r.id = ? GROUP BY r.id`, rolID).Scan(&before)
		if err == sql.ErrNoRows {
			return apperr.NotFound("El rol no existe.")
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM rol_permisos WHERE rol_id = ?`, rolID); err != nil {
			return err
		}
		for _, bit := range bits {
			if _, err := tx.ExecContext(ctx, `INSERT INTO rol_permisos (rol_id, permiso_id)
				SELECT ?, id FROM permisos WHERE bit_mask = ?`, rolID, bit); err != nil {
				return err
			}
		}
		_, err = audit.Insert(ctx, tx, audit.Event{
			Category: audit.CatUsuario, Action: "cambiar_permisos_rol", Entity: "roles", EntityID: audit.Int64(int64(rolID)),
			Actor: p.Actor(), Meta: meta,
			Before: map[string]any{"permisos": auth.Grants(before).Names()},
			After:  map[string]any{"permisos": nombres},
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	roles, err := s.ListRoles(ctx)
	if err != nil {
		return nil, err
	}
	for i := range roles {
		if roles[i].ID == rolID {
			out = &roles[i]
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- Estudiantes

// EstudianteInput son los datos para registrar un estudiante.
type EstudianteInput struct {
	CreateInput
	Matricula string `json:"matricula"`
	GrupoID   int64  `json:"grupo_id"`
}

// EstudianteUpdate son los cambios de un estudiante (nil = no cambia).
type EstudianteUpdate struct {
	Nombre    *string `json:"nombre"`
	Apellido  *string `json:"apellido"`
	Email     *string `json:"email"`
	Matricula *string `json:"matricula"`
	GrupoID   *int64  `json:"grupo_id"`
}

// CreateEstudiante crea el usuario (rol estudiante) y su perfil académico en una transacción.
func (s Service) CreateEstudiante(ctx context.Context, p auth.Principal, in EstudianteInput, meta audit.Meta) (*Creado, error) {
	v := validate.New()
	in.CreateInput.validate(v)
	in.Matricula = strings.ToUpper(v.Text("matricula", in.Matricula, true, 3, 20))
	v.Match("matricula", in.Matricula, matriculaRe, "Solo letras mayúsculas, números y guiones.")
	v.Positive("grupo_id", in.GrupoID)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Creado
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		if err := requireActiveGroup(ctx, tx, in.GrupoID); err != nil {
			return err
		}
		var err error
		if out, err = s.insertUser(ctx, tx, in.CreateInput, rolEstudianteID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO estudiantes (usuario_id, matricula, grupo_id) VALUES (?, ?, ?)`,
			out.Usuario.ID, in.Matricula, in.GrupoID); err != nil {
			return err
		}
		if out.Usuario, err = getUsuario(ctx, tx, out.Usuario.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, p, meta, "crear", out.Usuario.ID, nil, out.Usuario)
	})
	if err != nil {
		return nil, validate.Conflict(err, usuarioDup)
	}
	return out, nil
}

// UpdateEstudiante edita un estudiante. No se puede cambiar de grupo si participa en un
// proyecto, porque los integrantes deben ser del grupo del proyecto.
func (s Service) UpdateEstudiante(ctx context.Context, p auth.Principal, id int64, in EstudianteUpdate, meta audit.Meta) (*Usuario, error) {
	v := validate.New()
	in.Nombre = v.OptText("nombre", in.Nombre, 1, 100)
	in.Apellido = v.OptText("apellido", in.Apellido, 1, 100)
	if in.Email != nil {
		e := v.Email("email", *in.Email)
		in.Email = &e
	}
	if in.Matricula != nil {
		m := strings.ToUpper(v.Text("matricula", *in.Matricula, true, 3, 20))
		v.Match("matricula", m, matriculaRe, "Solo letras mayúsculas, números y guiones.")
		in.Matricula = &m
	}
	if in.GrupoID != nil {
		v.Positive("grupo_id", *in.GrupoID)
	}
	if in.Nombre == nil && in.Apellido == nil && in.Email == nil && in.Matricula == nil && in.GrupoID == nil {
		v.Add("_", "No se envió ningún campo para actualizar.")
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Usuario
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Estudiante == nil {
			return apperr.NotFound("El estudiante no existe.")
		}
		if in.GrupoID != nil && *in.GrupoID != before.Estudiante.GrupoID {
			if err := requireActiveGroup(ctx, tx, *in.GrupoID); err != nil {
				return err
			}
			var enProyecto bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM proyecto_estudiantes pe
				JOIN proyectos pr ON pr.id = pe.proyecto_id WHERE pe.estudiante_id = ? AND pr.eliminado_en IS NULL)`,
				id).Scan(&enProyecto); err != nil {
				return err
			}
			if enProyecto {
				return apperr.Conflict("El estudiante participa en un proyecto: no se puede cambiar de grupo.")
			}
		}
		if err := updateFields(ctx, tx, "usuarios", "id", id,
			field{"nombre", in.Nombre}, field{"apellido", in.Apellido}, field{"email", in.Email}); err != nil {
			return err
		}
		if err := updateFields(ctx, tx, "estudiantes", "usuario_id", id,
			field{"matricula", in.Matricula}, field{"grupo_id", in.GrupoID}); err != nil {
			return err
		}
		if out, err = getUsuario(ctx, tx, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, p, meta, "actualizar", id, before, out)
	})
	if err != nil {
		return nil, validate.Conflict(err, usuarioDup)
	}
	return out, nil
}

// ---------------------------------------------------------------- Evaluadores

// EvaluadorInput son los datos para registrar un docente o evaluador externo (rol docente).
type EvaluadorInput struct {
	CreateInput
	Tipo         string  `json:"tipo"`
	Institucion  *string `json:"institucion"`
	Especialidad *string `json:"especialidad"`
}

// EvaluadorUpdate son los cambios de un evaluador (nil = no cambia).
type EvaluadorUpdate struct {
	Nombre       *string `json:"nombre"`
	Apellido     *string `json:"apellido"`
	Email        *string `json:"email"`
	Tipo         *string `json:"tipo"`
	Institucion  *string `json:"institucion"`
	Especialidad *string `json:"especialidad"`
}

func validatePerfilEvaluador(v validate.Errors, tipo string, inst, esp *string) (*string, *string) {
	v.OneOf("tipo", tipo, "interno", "externo")
	clean := func(field string, s *string, max int) *string {
		if s == nil {
			return nil
		}
		t := v.Text(field, *s, false, 0, max)
		if t == "" {
			return nil
		}
		return &t
	}
	inst, esp = clean("institucion", inst, 150), clean("especialidad", esp, 150)
	if tipo == "externo" && inst == nil {
		v.Add("institucion", "Es obligatoria para evaluadores externos.")
	}
	return inst, esp
}

// CreateEvaluador crea un usuario con rol docente y su perfil de evaluador (RN-16).
func (s Service) CreateEvaluador(ctx context.Context, p auth.Principal, in EvaluadorInput, meta audit.Meta) (*Creado, error) {
	v := validate.New()
	in.CreateInput.validate(v)
	in.Tipo = strings.ToLower(strings.TrimSpace(in.Tipo))
	if in.Tipo == "" {
		in.Tipo = "interno"
	}
	in.Institucion, in.Especialidad = validatePerfilEvaluador(v, in.Tipo, in.Institucion, in.Especialidad)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Creado
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		var err error
		if out, err = s.insertUser(ctx, tx, in.CreateInput, rolDocenteID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO evaluadores (usuario_id, tipo, institucion, especialidad)
			VALUES (?, ?, ?, ?)`, out.Usuario.ID, in.Tipo, in.Institucion, in.Especialidad); err != nil {
			return err
		}
		if out.Usuario, err = getUsuario(ctx, tx, out.Usuario.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, p, meta, "crear", out.Usuario.ID, nil, out.Usuario)
	})
	if err != nil {
		return nil, validate.Conflict(err, usuarioDup)
	}
	return out, nil
}

// UpdateEvaluador edita un docente/evaluador; si no tenía perfil, lo crea.
func (s Service) UpdateEvaluador(ctx context.Context, p auth.Principal, id int64, in EvaluadorUpdate, meta audit.Meta) (*Usuario, error) {
	v := validate.New()
	in.Nombre = v.OptText("nombre", in.Nombre, 1, 100)
	in.Apellido = v.OptText("apellido", in.Apellido, 1, 100)
	if in.Email != nil {
		e := v.Email("email", *in.Email)
		in.Email = &e
	}
	if in.Nombre == nil && in.Apellido == nil && in.Email == nil && in.Tipo == nil && in.Institucion == nil && in.Especialidad == nil {
		v.Add("_", "No se envió ningún campo para actualizar.")
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out *Usuario
	err := mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		before, err := lockUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Rol != "docente" {
			return apperr.NotFound("El evaluador no existe (el usuario no tiene rol docente).")
		}
		// Perfil resultante = actual + cambios, validado como un todo
		tipo, inst, esp := "interno", (*string)(nil), (*string)(nil)
		if before.Evaluador != nil {
			tipo, inst, esp = before.Evaluador.Tipo, before.Evaluador.Institucion, before.Evaluador.Especialidad
		}
		if in.Tipo != nil {
			tipo = strings.ToLower(strings.TrimSpace(*in.Tipo))
		}
		if in.Institucion != nil {
			inst = in.Institucion
		}
		if in.Especialidad != nil {
			esp = in.Especialidad
		}
		pv := validate.New()
		inst, esp = validatePerfilEvaluador(pv, tipo, inst, esp)
		if err := pv.Err(); err != nil {
			return err
		}
		if err := updateFields(ctx, tx, "usuarios", "id", id,
			field{"nombre", in.Nombre}, field{"apellido", in.Apellido}, field{"email", in.Email}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO evaluadores (usuario_id, tipo, institucion, especialidad)
			VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE tipo = VALUES(tipo), institucion = VALUES(institucion),
			especialidad = VALUES(especialidad)`, id, tipo, inst, esp); err != nil {
			return err
		}
		if out, err = getUsuario(ctx, tx, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, p, meta, "actualizar", id, before, out)
	})
	if err != nil {
		return nil, validate.Conflict(err, usuarioDup)
	}
	return out, nil
}

// ---------------------------------------------------------------- utilidades

func lockUser(ctx context.Context, tx *sql.Tx, id int64) (*Usuario, error) {
	var x int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM usuarios WHERE id = ? FOR UPDATE`, id).Scan(&x)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El usuario no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	return getUsuario(ctx, tx, id)
}

func requireOtherAdmin(ctx context.Context, tx *sql.Tx, exceptID int64) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM usuarios WHERE rol_id = ? AND activo = 1 AND id <> ? FOR UPDATE`,
		rolAdministradorID, exceptID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return apperr.Conflict("Debe quedar al menos un administrador activo.")
	}
	return nil
}

func requireActiveGroup(ctx context.Context, tx *sql.Tx, id int64) error {
	var activo bool
	err := tx.QueryRowContext(ctx, `SELECT activo FROM grupos WHERE id = ?`, id).Scan(&activo)
	if err == sql.ErrNoRows {
		return apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"grupo_id": "El grupo no existe."})
	}
	if err != nil {
		return err
	}
	if !activo {
		return apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"grupo_id": "El grupo está desactivado."})
	}
	return nil
}

func revokeSessions(ctx context.Context, tx *sql.Tx, userID int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE tokens_refresh SET revocado = 1 WHERE usuario_id = ? AND revocado = 0`, userID)
	return err
}

type field struct {
	col string
	val any // *string o *int64; nil = no cambia
}

func updateFields(ctx context.Context, tx *sql.Tx, table, key string, id int64, fields ...field) error {
	var set []string
	var args []any
	for _, f := range fields {
		switch v := f.val.(type) {
		case *string:
			if v != nil {
				set, args = append(set, f.col+" = ?"), append(args, *v)
			}
		case *int64:
			if v != nil {
				set, args = append(set, f.col+" = ?"), append(args, *v)
			}
		}
	}
	if len(set) == 0 {
		return nil
	}
	// table, key y columnas son constantes del código; los valores van como parámetros.
	_, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s WHERE %s = ?`, table, strings.Join(set, ", "), key),
		append(args, id)...)
	return err
}

func permissionIDs(nombres []string) ([]uint64, error) {
	byName := map[string]uint64{}
	for bit, n := range auth.PermissionNames {
		byName[n] = uint64(bit)
	}
	var out []uint64
	var unknown []string
	seen := map[string]bool{}
	for _, n := range nombres {
		n = strings.TrimSpace(n)
		if seen[n] {
			continue
		}
		seen[n] = true
		bit, ok := byName[n]
		if !ok {
			unknown = append(unknown, n)
			continue
		}
		out = append(out, bit)
	}
	if len(unknown) > 0 {
		return nil, apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{
			"permisos": "Permisos desconocidos: " + strings.Join(unknown, ", ") + ". Consulta GET /api/v1/auth/permisos."})
	}
	return out, nil
}

func (s Service) audit(ctx context.Context, tx *sql.Tx, p auth.Principal, meta audit.Meta, action string, id int64, before, after any) error {
	e := audit.Event{Category: audit.CatUsuario, Action: action, Entity: "usuarios", EntityID: audit.Int64(id),
		Actor: p.Actor(), Meta: meta}
	if before != nil {
		e.Before = before
	}
	if after != nil {
		e.After = after
	}
	_, err := audit.Insert(ctx, tx, e)
	return err
}
