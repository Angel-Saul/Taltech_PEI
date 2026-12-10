// Package usuarios administra usuarios, roles y permisos, estudiantes y evaluadores
// (Manual 12.1). Solo el administrador (permiso usuarios.gestionar) puede modificarlos.
package usuarios

import (
	"crypto/rand"
	"math/big"
	"regexp"
	"time"

	"sei-api/internal/auth"
)

// Usuario es la vista de un usuario para la administración. Nunca incluye el hash.
type Usuario struct {
	ID             int64             `json:"id"`
	Nombre         string            `json:"nombre"`
	Apellido       string            `json:"apellido"`
	Email          string            `json:"email"`
	FotoURL        *string           `json:"foto_url"`
	Rol            string            `json:"rol"`
	Activo         bool              `json:"activo"`
	Bloqueado      bool              `json:"bloqueado"` // bloqueo temporal por intentos fallidos
	MustChangePass bool              `json:"debe_cambiar_password"`
	UltimoAcceso   *time.Time        `json:"ultimo_acceso"`
	FechaCreacion  time.Time         `json:"fecha_creacion"`
	PermisosExtra  []string          `json:"permisos_extra"`
	Estudiante     *PerfilEstudiante `json:"estudiante,omitempty"`
	Evaluador      *PerfilEvaluador  `json:"evaluador,omitempty"`
}

// PerfilEstudiante son los datos académicos del estudiante.
type PerfilEstudiante struct {
	Matricula     string `json:"matricula"`
	GrupoID       int64  `json:"grupo_id"`
	Grupo         string `json:"grupo"`
	Periodo       string `json:"periodo"`
	CarreraID     int64  `json:"carrera_id"`
	CarreraSiglas string `json:"carrera_siglas"`
}

// PerfilEvaluador son los datos del docente o evaluador externo (RN-16).
type PerfilEvaluador struct {
	Tipo         string  `json:"tipo"` // interno | externo
	Institucion  *string `json:"institucion"`
	Especialidad *string `json:"especialidad"`
}

// Creado es la respuesta al crear un usuario o reiniciar su contraseña.
// La contraseña temporal se muestra UNA sola vez y no se guarda en ningún log.
type Creado struct {
	Usuario          *Usuario `json:"usuario"`
	PasswordTemporal string   `json:"password_temporal,omitempty"`
	Aviso            string   `json:"aviso,omitempty"`
}

// Rol es un rol con sus permisos.
type Rol struct {
	ID          int      `json:"id"`
	Nombre      string   `json:"nombre"`
	Descripcion *string  `json:"descripcion"`
	Permisos    []string `json:"permisos"`
	Grants      uint64   `json:"grants"`
	Usuarios    int64    `json:"usuarios"`
}

// Filtro del listado de usuarios.
type Filtro struct {
	Q         string
	Rol       string
	Activo    *bool
	GrupoID   *int64
	CarreraID *int64
}

// IDs fijos de los roles (migración 0004).
const (
	rolAdministradorID = 1
	rolCoordinadorID   = 2
	rolDocenteID       = 3
	rolEstudianteID    = 4
)

var rolIDs = map[string]int{
	"administrador": rolAdministradorID, "coordinador": rolCoordinadorID,
	"docente": rolDocenteID, "estudiante": rolEstudianteID,
}

var matriculaRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{2,19}$`)

// Mensajes de duplicados por restricción única.
var usuarioDup = map[string][2]string{
	"uq_usuarios_email":        {"email", "Ya existe un usuario con ese correo."},
	"uq_estudiantes_matricula": {"matricula", "Ya existe un estudiante con esa matrícula."},
}

// TempPassword genera una contraseña temporal de 12 caracteres que cumple la política
// (mayúscula, minúscula, número y símbolo).
func TempPassword() (string, error) {
	// Sin caracteres que se confunden al dictarlos o copiarlos (0/O, 1/l/I).
	const lower = "abcdefghjkmnpqrstuvwxyz"
	const upper = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	const digits = "23456789"
	const symbols = "!#$%*?+=-_"
	const all = lower + upper + digits + symbols
	pick := func(set string) (byte, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		if err != nil {
			return 0, err
		}
		return set[n.Int64()], nil
	}
	// Las posiciones fijas garantizan cada tipo de carácter que exige la política; si al
	// azar sale una secuencia débil (p. ej. "utxj") se genera otra.
	for {
		b := make([]byte, 12)
		for i := range b {
			set := all
			switch i {
			case 0:
				set = lower
			case 5:
				set = upper
			case 3, 8:
				set = digits
			case 10:
				set = symbols
			}
			c, err := pick(set)
			if err != nil {
				return "", err
			}
			b[i] = c
		}
		if p := string(b); auth.ValidatePassword(p) == "" {
			return p, nil
		}
	}
}
