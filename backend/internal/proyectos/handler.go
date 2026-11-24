package proyectos

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"sei-api/internal/apperr"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

const maxBody = 64 << 10

// Handler expone los proyectos, sus evidencias y la preselección.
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
//   - Consulta: cualquier sesión. Con proyectos.ver_todos se ven todos; sin él, solo los
//     proyectos donde el usuario es integrante o evaluador asignado (Manual 8.2 y 8.3).
//   - Registro y edición: proyectos.registrar (coordinador y administrador, decisión D2).
//   - Estatus y preselección: proyectos.cambiar_estatus (Manual 12.4, RN-02).
func (h *Handler) Register(mux *http.ServeMux) {
	session := func(f http.HandlerFunc) http.Handler { return httpx.Chain(f, h.guard.Authenticate(false)) }
	with := func(p auth.Permission) func(http.HandlerFunc) http.Handler {
		return func(f http.HandlerFunc) http.Handler {
			return httpx.Chain(f, h.guard.Authenticate(false), h.guard.Require(p))
		}
	}
	register, status := with(auth.PermProyectosRegistrar), with(auth.PermProyectosCambiarEstatus)

	mux.Handle("GET /api/v1/proyectos", session(h.list))
	mux.Handle("GET /api/v1/proyectos/{id}", session(h.get))
	mux.Handle("POST /api/v1/eventos/{id}/proyectos", register(h.create))
	mux.Handle("PATCH /api/v1/proyectos/{id}", register(h.update))
	mux.Handle("PUT /api/v1/proyectos/{id}/integrantes", register(h.setIntegrantes))
	mux.Handle("PUT /api/v1/proyectos/{id}/ods", register(h.setODS))
	mux.Handle("DELETE /api/v1/proyectos/{id}", register(h.delete))

	mux.Handle("GET /api/v1/proyectos/{id}/evidencias", session(h.listEvidencias))
	mux.Handle("POST /api/v1/proyectos/{id}/evidencias", register(h.upload))
	mux.Handle("GET /api/v1/evidencias/{id}/archivo", session(h.download))
	mux.Handle("DELETE /api/v1/evidencias/{id}", register(h.deleteEvidencia))

	mux.Handle("PATCH /api/v1/proyectos/{id}/estatus", status(h.setEstatus))
	mux.Handle("POST /api/v1/eventos/{id}/preseleccion", status(h.preseleccion))
}

// viewer devuelve nil si el usuario puede ver todos los proyectos, o su id si solo puede
// ver aquellos en los que participa o que evalúa.
func viewer(r *http.Request) *int64 {
	p, ok := auth.PrincipalFrom(r.Context())
	if ok && p.Grants.Has(auth.PermProyectosVerTodos) {
		return nil
	}
	id := p.UserID
	return &id
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.log, err)
}

var estatusValidos = []string{StRegistrado, StPreseleccionado, StEvaluado, StDescartado}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	pg, err := httpx.ParsePaging(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	fields := map[string]string{}
	f := Filtro{
		Q:         q.Get("q"),
		EventoID:  httpx.QueryInt64(r, "evento_id", fields),
		CarreraID: httpx.QueryInt64(r, "carrera_id", fields),
		Estatus:   strings.TrimSpace(q.Get("estatus")),
		Orden:     strings.TrimSpace(q.Get("orden")),
		Viewer:    viewer(r),
	}
	if f.Estatus != "" && !slices.Contains(estatusValidos, f.Estatus) {
		fields["estatus"] = "Debe ser uno de: " + strings.Join(estatusValidos, ", ") + "."
	}
	if f.Orden != "" && !slices.Contains([]string{"puntaje", "-puntaje", "fecha_registro", "-fecha_registro", "nombre", "-nombre"}, f.Orden) {
		fields["orden"] = "Debe ser puntaje, fecha_registro o nombre (con - para descendente)."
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
	if items == nil {
		items = []*Proyecto{}
	}
	httpx.JSON(w, http.StatusOK, httpx.NewPage(items, total, pg))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, err := h.svc.Get(r.Context(), id, viewer(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	eventoID, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in CreateInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Create(r.Context(), p, eventoID, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/proyectos/"+strconv.FormatInt(out.ID, 10))
	httpx.JSON(w, http.StatusCreated, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in UpdateInput
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Update(r.Context(), p, id, in, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) setIntegrantes(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		Integrantes []IntegranteInput `json:"integrantes"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.SetIntegrantes(r.Context(), p, id, in.Integrantes, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) setODS(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		ODS []int `json:"ods"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.SetODS(r.Context(), p, id, in.ODS, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.Delete(r.Context(), p, id, httpx.AuditMeta(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setEstatus(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		Estatus string `json:"estatus"`
		Motivo  string `json:"motivo"`
	}
	if err := httpx.DecodeJSON(w, r, &in, maxBody); err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.SetEstatus(r.Context(), p, id, in.Estatus, in.Motivo, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) preseleccion(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	fields := map[string]string{}
	simular := httpx.QueryBool(r, "simular", fields)
	if len(fields) > 0 {
		h.fail(w, r, apperr.Validation("Revisa los parámetros.").WithDetails(fields))
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	out, err := h.svc.Preseleccionar(r.Context(), p, id, simular != nil && *simular, httpx.AuditMeta(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// ---------------------------------------------------------------- evidencias

func (h *Handler) listEvidencias(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, err := h.svc.Get(r.Context(), id, viewer(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items := p.Evidencias
	if items == nil {
		items = []Evidencia{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// upload recibe multipart/form-data con el campo "archivo". El archivo se lee en
// streaming (no se guarda completo en memoria ni en temporales de net/http).
func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "multipart/form-data" {
		h.fail(w, r, apperr.BadRequest("Envía el archivo como multipart/form-data en el campo \"archivo\"."))
		return
	}
	limit := h.svc.Storage.MaxBytes
	r.Body = http.MaxBytesReader(w, r.Body, limit+(1<<20)) // margen para las cabeceras multipart
	mr, err := r.MultipartReader()
	if err != nil {
		h.fail(w, r, apperr.BadRequest("El cuerpo multipart no es válido."))
		return
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			h.fail(w, r, uploadErr(err, limit))
			return
		}
		if part.FormName() != "archivo" || part.FileName() == "" {
			part.Close()
			continue
		}
		p, _ := auth.PrincipalFrom(r.Context())
		ev, err := h.svc.AddEvidencia(r.Context(), p, id, part.FileName(), part, httpx.AuditMeta(r))
		part.Close()
		if err != nil {
			// Se descarta lo que falte del cuerpo (acotado por MaxBytesReader) para que el
			// cliente reciba la respuesta de error en lugar de una conexión cortada.
			_, _ = io.Copy(io.Discard, r.Body)
			h.fail(w, r, uploadErr(err, limit))
			return
		}
		w.Header().Set("Location", ev.URL)
		httpx.JSON(w, http.StatusCreated, ev)
		return
	}
	h.fail(w, r, apperr.Validation("Falta el archivo.").WithDetails(map[string]string{"archivo": "Adjunta un archivo en el campo \"archivo\"."}))
}

func uploadErr(err error, limit int64) error {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return &apperr.Error{Status: http.StatusRequestEntityTooLarge, Code: apperr.CodeTooLarge,
			Message: fmt.Sprintf("El archivo supera el máximo de %d MB.", limit>>20)}
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return err
	}
	if strings.Contains(err.Error(), "multipart") {
		return apperr.BadRequest("El cuerpo multipart no es válido.")
	}
	return err
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ev, err := h.svc.EvidenciaFile(r.Context(), id, viewer(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	f, err := h.svc.Storage.Open(ev.RelPath())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer f.Close()
	disp := "attachment"
	if InlineType(ev.TipoMime) {
		disp = "inline"
	}
	w.Header().Set("Content-Type", ev.TipoMime)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": ev.Nombre}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=0")
	http.ServeContent(w, r, "", ev.FechaCarga, f)
}

func (h *Handler) deleteEvidencia(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, _ := auth.PrincipalFrom(r.Context())
	if err := h.svc.DeleteEvidencia(r.Context(), p, id, httpx.AuditMeta(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
