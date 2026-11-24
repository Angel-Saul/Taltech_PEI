package usuarios

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/auth"
	"sei-api/internal/httpx"
)

func TestTempPassword(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		p, err := TempPassword()
		if err != nil {
			t.Fatal(err)
		}
		if len(p) != 12 || auth.ValidatePassword(p) != "" || strings.ContainsAny(p, "0O1lI") || seen[p] {
			t.Fatalf("contraseña temporal inválida o repetida: %q", p)
		}
		seen[p] = true
	}
}

func TestCreateValidation(t *testing.T) {
	s := Service{} // la validación ocurre antes de tocar la base
	admin := auth.Principal{UserID: 1, Rol: auth.RolAdministrador}
	cases := []struct {
		in     CreateInput
		fields []string
	}{
		{CreateInput{}, []string{"nombre", "apellido", "email", "rol"}},
		{CreateInput{Nombre: "A", Apellido: "B", Email: "no-es-correo", Rol: "docente"}, []string{"email"}},
		{CreateInput{Nombre: "A", Apellido: "B", Email: "a@utxj.edu.mx", Rol: "estudiante"}, []string{"rol"}},
		{CreateInput{Nombre: "A", Apellido: "B", Email: "a@utxj.edu.mx", Rol: "docente", PasswordTemporal: "corta"}, []string{"password_temporal"}},
	}
	for _, c := range cases {
		_, err := s.Create(context.Background(), admin, c.in, audit.Meta{})
		ae := apperr.From(err)
		if ae == nil || ae.Status != http.StatusUnprocessableEntity {
			t.Errorf("%+v: se esperaba 422, se obtuvo %v", c.in, err)
			continue
		}
		d := ae.Details.(map[string]string)
		for _, f := range c.fields {
			if d[f] == "" {
				t.Errorf("%+v: falta error en %s (%v)", c.in, f, d)
			}
		}
	}
	// El mensaje para estudiante orienta al endpoint correcto
	_, err := s.Create(context.Background(), admin, CreateInput{Nombre: "A", Apellido: "B", Email: "a@b.mx", Rol: "estudiante"}, audit.Meta{})
	if !strings.Contains(apperr.From(err).Details.(map[string]string)["rol"], "/api/v1/estudiantes") {
		t.Errorf("mensaje: %v", err)
	}
}

func TestEstudianteYEvaluadorValidation(t *testing.T) {
	s := Service{}
	p := auth.Principal{UserID: 1}
	_, err := s.CreateEstudiante(context.Background(), p, EstudianteInput{
		CreateInput: CreateInput{Nombre: "Ana", Apellido: "López", Email: "ana@utxj.edu.mx"},
		Matricula:   "ab", GrupoID: 0}, audit.Meta{})
	d := apperr.From(err).Details.(map[string]string)
	if d["matricula"] == "" || d["grupo_id"] == "" {
		t.Errorf("estudiante: %v", d)
	}

	_, err = s.CreateEvaluador(context.Background(), p, EvaluadorInput{
		CreateInput: CreateInput{Nombre: "Pat", Apellido: "Ruiz", Email: "pat@empresa.mx"}, Tipo: "externo"}, audit.Meta{})
	if d := apperr.From(err).Details.(map[string]string); d["institucion"] == "" {
		t.Errorf("un evaluador externo requiere institución: %v", d)
	}
	_, err = s.CreateEvaluador(context.Background(), p, EvaluadorInput{
		CreateInput: CreateInput{Nombre: "Pat", Apellido: "Ruiz", Email: "pat@empresa.mx"}, Tipo: "invitado"}, audit.Meta{})
	if d := apperr.From(err).Details.(map[string]string); d["tipo"] == "" {
		t.Errorf("tipo inválido: %v", d)
	}
}

func TestPermissionNamesValidation(t *testing.T) {
	bits, err := permissionIDs([]string{"reportes.ver", "reportes.ver", " eventos.gestionar "})
	if err != nil || len(bits) != 2 {
		t.Fatalf("bits=%v err=%v", bits, err)
	}
	_, err = permissionIDs([]string{"reportes.ver", "borrar.todo"})
	if d := apperr.From(err).Details.(map[string]string); !strings.Contains(d["permisos"], "borrar.todo") {
		t.Errorf("debe nombrar el permiso desconocido: %v", d)
	}
	// El administrador no puede perder usuarios.gestionar (se valida antes de tocar la base)
	_, err = Service{}.SetRolPermisos(context.Background(), auth.Principal{UserID: 1}, rolAdministradorID,
		[]string{"reportes.ver"}, audit.Meta{})
	if ae := apperr.From(err); ae == nil || ae.Status != http.StatusConflict {
		t.Errorf("se esperaba 409: %v", err)
	}
}

func TestPermissions(t *testing.T) {
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := auth.NewTokenManager("0123456789abcdef0123456789abcdef-secreto", "sei-api", "pei", time.Hour)
	mux := http.NewServeMux()
	NewHandler(Service{}, auth.NewGuard(tm, quiet), quiet).Register(mux)
	h := httpx.Chain(mux, httpx.RequestID(), httpx.JSONFallback(quiet))

	coordGrants := auth.Grants(auth.PermEventosGestionar | auth.PermEvaluadoresAsignar | auth.PermProyectosRegistrar)
	coord, _, _ := tm.Issue(2, "c@pei.demo", auth.RolCoordinador, coordGrants, false)
	docente, _, _ := tm.Issue(3, "d@pei.demo", auth.RolDocente, auth.Grants(auth.PermEvaluacionesCapturar), false)
	admin, _, _ := tm.Issue(1, "a@pei.demo", auth.RolAdministrador, auth.Grants(2047), false)

	cases := []struct {
		name, method, path, token, body string
		want                            int
	}{
		// Decisión 5: solo el administrador gestiona usuarios
		{"coordinador lista usuarios", "GET", "/api/v1/usuarios", coord, "", 403},
		{"coordinador crea estudiante", "POST", "/api/v1/estudiantes", coord, `{}`, 403},
		{"coordinador crea evaluador", "POST", "/api/v1/evaluadores", coord, `{}`, 403},
		// ...pero sí ve evaluadores para asignarlos (llega a la validación del filtro: 422)
		{"coordinador ve evaluadores", "GET", "/api/v1/evaluadores?activo=quizas", coord, "", 422},
		{"docente ve evaluadores", "GET", "/api/v1/evaluadores", docente, "", 403},
		{"admin crea usuario inválido", "POST", "/api/v1/usuarios", admin, `{"email":"x"}`, 422},
		{"admin estado sin campo", "PATCH", "/api/v1/usuarios/5/estado", admin, `{}`, 422},
		{"admin permisos sin lista", "PUT", "/api/v1/usuarios/5/permisos", admin, `{}`, 422},
		{"campos desconocidos", "POST", "/api/v1/usuarios", admin, `{"nombre":"A","password_hash":"x"}`, 400},
		{"filtro de rol inválido", "GET", "/api/v1/usuarios?rol=rector", admin, "", 422},
		{"id no numérico", "GET", "/api/v1/usuarios/abc", admin, "", 404},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: %d, se esperaba %d (%s)", c.name, rec.Code, c.want, rec.Body.String())
		}
	}
}
