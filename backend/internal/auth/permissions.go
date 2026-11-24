// Package auth implementa la autenticación (JWT HS256 + refresh tokens con rotación)
// y la autorización RBAC con máscaras de bits (RN-09, RN-10, RN-11, RNF-S-01, RNF-S-02).
package auth

import (
	"math/bits"
	"sort"
)

// Permission es un permiso individual. El valor es su bit_mask en la tabla permisos.
// La prueba de integración TestPermissionCatalogMatchesDB verifica que coincidan con MySQL.
type Permission uint64

const (
	PermUsuariosGestionar       Permission = 1 << 0  // 1
	PermCatalogosGestionar      Permission = 1 << 1  // 2
	PermEventosGestionar        Permission = 1 << 2  // 4
	PermRubricasGestionar       Permission = 1 << 3  // 8
	PermEvaluadoresAsignar      Permission = 1 << 4  // 16
	PermProyectosRegistrar      Permission = 1 << 5  // 32
	PermProyectosVerTodos       Permission = 1 << 6  // 64
	PermProyectosCambiarEstatus Permission = 1 << 7  // 128
	PermEvaluacionesCapturar    Permission = 1 << 8  // 256
	PermResultadosPublicar      Permission = 1 << 9  // 512
	PermReportesVer             Permission = 1 << 10 // 1024
)

// PermissionNames relaciona cada bit con su nombre en la tabla permisos.
var PermissionNames = map[Permission]string{
	PermUsuariosGestionar:       "usuarios.gestionar",
	PermCatalogosGestionar:      "catalogos.gestionar",
	PermEventosGestionar:        "eventos.gestionar",
	PermRubricasGestionar:       "rubricas.gestionar",
	PermEvaluadoresAsignar:      "evaluadores.asignar",
	PermProyectosRegistrar:      "proyectos.registrar",
	PermProyectosVerTodos:       "proyectos.ver_todos",
	PermProyectosCambiarEstatus: "proyectos.cambiar_estatus",
	PermEvaluacionesCapturar:    "evaluaciones.capturar",
	PermResultadosPublicar:      "resultados.publicar",
	PermReportesVer:             "reportes.ver",
}

// Grants es la combinación (OR) de los permisos del rol y los adicionales del usuario.
type Grants uint64

// Has indica si están TODOS los permisos indicados.
func (g Grants) Has(perms ...Permission) bool {
	for _, p := range perms {
		if uint64(g)&uint64(p) == 0 {
			return false
		}
	}
	return true
}

// HasAny indica si está AL MENOS uno de los permisos indicados.
func (g Grants) HasAny(perms ...Permission) bool {
	for _, p := range perms {
		if uint64(g)&uint64(p) != 0 {
			return true
		}
	}
	return false
}

// Names devuelve los nombres de los permisos, ordenados. Los bits desconocidos se ignoran.
func (g Grants) Names() []string {
	out := make([]string, 0, bits.OnesCount64(uint64(g)))
	for p, name := range PermissionNames {
		if g.Has(p) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// PermissionInfo describe un permiso para el frontend (RN-10: ocultar lo que no se puede usar).
type PermissionInfo struct {
	Name    string `json:"nombre"`
	BitMask uint64 `json:"bit_mask"`
}

// Catalog devuelve todos los permisos conocidos, ordenados por bit.
func Catalog() []PermissionInfo {
	out := make([]PermissionInfo, 0, len(PermissionNames))
	for p, name := range PermissionNames {
		out = append(out, PermissionInfo{Name: name, BitMask: uint64(p)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BitMask < out[j].BitMask })
	return out
}

// Nombres de los roles (RN-09; IDs fijos en la tabla roles tras la migración 0004).
const (
	RolAdministrador = "administrador"
	RolCoordinador   = "coordinador"
	RolDocente       = "docente"
	RolEstudiante    = "estudiante"
)
