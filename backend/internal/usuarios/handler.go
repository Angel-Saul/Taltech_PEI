package usuarios

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

const maxBody = 16 << 10

// Handler expone /api/v1/usuarios, /roles, /estudiantes y /evaluadores.
type Handler struct {
	svc   Service
	guard *auth.Guard
	log   *slog.Logger
}

// NewHandler crea el manejador.
func NewHandler(svc Service, guard *auth.Guard, log *slog.Logger) *Handler {
	return &Handler{svc: svc, guard: guard, log: log}
}

// Register registra las rutas.
//   - Usuarios, estudiantes y cambios de permisos: usuarios.gestionar (solo administrador).
//   - Ver roles: cualquier usuario con sesión.
//   - Listar evaluadores: usuarios.gestionar o evaluadores.asignar (el coordinador los asigna).
//   - Consultar estudiantes: usuarios.gestionar o proyectos.registrar (para armar el equipo de un proyecto).
//     Crear y editar estudiantes sigue siendo solo de usuarios.gestionar.
func (h *Handler) Register(mux *http.ServeMux) {
	admin := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(auth.PermUsuariosGestionar))
	}
	session := func(f http.HandlerFunc) http.Handler { return httpx.Chain(f, h.guard.Authenticate(false)) }
	studentRead := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false),
			h.guard.RequireAny(auth.PermUsuariosGestionar, auth.PermProyectosRegistrar))
	}
	evalRead := func(f http.HandlerFunc) http.Handler {
		return httpx.Chain(f, h.guard.Authenticate(false),
			h.guard.RequireAny(auth.PermUsuariosGestionar, auth.PermEvaluadoresAsignar))
	}

	mux.Handle("GET /api/v1/usuarios", admin(h.list(Filtro{})))
	mux.Handle("GET /api/v1/usuarios/{id}", admin(h.get))
	mux.Handle("POST /api/v1/usuarios", admin(h.create))
	mux.Handle("PATCH /api/v1/usuarios/{id}", admin(h.update))
	mux.Handle("PATCH /api/v1/usuarios/{id}/estado", admin(h.setActivo))
	mux.Handle("POST /api/v1/usuarios/{id}/password-temporal", admin(h.resetPassword))
	mux.Handle("PUT /api/v1/usuarios/{id}/permisos", admin(h.setPermisos))

	mux.Handle("GET /api/v1/roles", session(h.listRoles))
	mux.Handle("PUT /api/v1/roles/{id}/permisos", admin(h.setRolPermisos))

	mux.Handle("GET /api/v1/estudiantes", studentRead(h.list(Filtro{Rol: "estudiante"})))
	mux.Handle("GET /api/v1/estudiantes/{id}", studentRead(h.getAs("estudiante")))
	mux.Handle("POST /api/v1/estudiantes", admin(h.createEstudiante))
	mux.Handle("PATCH /api/v1/estudiantes/{id}", admin(h.updateEstudiante))

	mux.Handle("GET /api/v1/evaluadores", evalRead(h.list(Filtro{Rol: "docente"})))
	mux.Handle("GET /api/v1/evaluadores/{id}", evalRead(h.getAs("docente")))
	mux.Handle("POST /api/v1/evaluadores", admin(h.createEvaluador))
	mux.Handle("PATCH /api/v1/evaluadores/{id}", admin(h.updateEvaluador))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

// list sirve /usuarios, /estudiantes y /evaluadores; fixed fija el rol de los dos últimos.
func (h *Handler) list(fixed Filtro) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pg, err := httpx.ParsePaging(r)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		fields := map[string]string{}
		f := Filtro{
			Q:         r.URL.Query().Get("q"),
			Rol:       fixed.Rol,
			Activo:    httpx.QueryBool(r, "activo", fields),
			GrupoID:   httpx.QueryInt64(r, "grupo_id", fields),
			CarreraID: httpx.QueryInt64(r, "carrera_id", fields),
		}
		if f.Rol == "" {
			if rol := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("rol"))); rol != "" {
				if _, ok := rolIDs[rol]; !ok {
					fields["rol"] = "Debe ser administrador, coordinador, docente o estudiante."
				}
				f.Rol = rol
			}
		}
		if len([]rune(f.Q)) > 100 {
			fields["q"] = "La búsqueda no puede tener más de 100 caracteres."
		}
		if len(fields) > 0 {
			h.fail(w, r, apperr.Validation("Revisa los filtros.").WithDetails(fields))
			return
		}
		items, total, err := h.svc.List(r.Context(), f, pg)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, httpx.NewPage(items, total, pg))
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) { h.getAs("")(w, r) }

func (h *Handler) getAs(rol string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := httpx.PathID(r, "id")
		if err != nil {
			h.fail(w, r, err)
			return
		}
		u, err := h.svc.Get(r.Context(), id)
		if err == nil && rol != "" && u.Rol != rol {
			err = apperr.NotFound("El registro no existe.")
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, u)
	}
}

// decode lee el cuerpo, el principal y la meta de auditoría.
func decode[T any](h *Handler, w http.ResponseWriter, r *http.Request, dst *T) (auth.Principal, bool) {
	if err := httpx.DecodeJSON(w, r, dst, maxBody); err != nil {
		h.fail(w, r, err)
		return auth.Principal{}, false
	}
	p, err := auth.MustPrincipal(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return p, false
	}
	return p, true
}

func pathID(h *Handler, w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return 0, false
	}
	return id, true
}

func (h *Handler) created(w http.ResponseWriter, path string, c *Creado) {
	w.Header().Set("Location", path+strconv.FormatInt(c.Usuario.ID, 10))
	w.Header().Set("Cache-Control", "no-store") // contiene una contraseña temporal
	httpx.JSON(w, http.StatusCreated, c)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	c, err := h.svc.Create(r.Context(), p, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.created(w, "/api/v1/usuarios/", c)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(h, w, r)
	if !ok {
		return
	}
	var in UpdateInput
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	u, err := h.svc.Update(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) setActivo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(h, w, r)
	if !ok {
		return
	}
	var in struct {
		Activo *bool `json:"activo"`
	}
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	if in.Activo == nil {
		h.fail(w, r, apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"activo": "Es obligatorio (true o false)."}))
		return
	}
	u, err := h.svc.SetActivo(r.Context(), p, id, *in.Activo, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(h, w, r)
	if !ok {
		return
	}
	p, err := auth.MustPrincipal(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	c, err := h.svc.ResetPassword(r.Context(), p, id, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) setPermisos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(h, w, r)
	if !ok {
		return
	}
	var in struct {
		Permisos []string `json:"permisos"`
	}
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	if in.Permisos == nil {
		h.fail(w, r, apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"permisos": "Es obligatorio (usa [] para quitar todos)."}))
		return
	}
	u, err := h.svc.SetPermisosExtra(r.Context(), p, id, in.Permisos, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.svc.ListRoles(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": roles})
}

func (h *Handler) setRolPermisos(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(h, w, r)
	if !ok {
		return
	}
	var in struct {
		Permisos []string `json:"permisos"`
	}
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	if in.Permisos == nil {
		h.fail(w, r, apperr.Validation("Revisa los campos marcados.").WithDetails(map[string]string{"permisos": "Es obligatorio."}))
		return
	}
	rol, err := h.svc.SetRolPermisos(r.Context(), p, int(id), in.Permisos, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, rol)
}

func (h *Handler) createEstudiante(w http.ResponseWriter, r *http.Request) {
	var in EstudianteInput
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	c, err := h.svc.CreateEstudiante(r.Context(), p, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.created(w, "/api/v1/estudiantes/", c)
}

func (h *Handler) updateEstudiante(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(h, w, r)
	if !ok {
		return
	}
	var in EstudianteUpdate
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	u, err := h.svc.UpdateEstudiante(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

func (h *Handler) createEvaluador(w http.ResponseWriter, r *http.Request) {
	var in EvaluadorInput
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	c, err := h.svc.CreateEvaluador(r.Context(), p, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.created(w, "/api/v1/evaluadores/", c)
}

func (h *Handler) updateEvaluador(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(h, w, r)
	if !ok {
		return
	}
	var in EvaluadorUpdate
	p, ok := decode(h, w, r, &in)
	if !ok {
		return
	}
	u, err := h.svc.UpdateEvaluador(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}
