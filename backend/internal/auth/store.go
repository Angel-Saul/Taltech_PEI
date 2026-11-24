package auth

import (
	"context"
	"time"

	"sei-api/internal/audit"
)

// User son los datos de un usuario que necesita la autenticación.
type User struct {
	ID             int64
	Nombre         string
	Apellido       string
	Email          string
	FotoURL        *string
	PasswordHash   string
	RolID          int
	Rol            string
	Activo         bool
	FailedAttempts int
	LockedUntil    *time.Time
	LastAccess     *time.Time
	MustChangePass bool
}

// RefreshToken es una fila de tokens_refresh.
type RefreshToken struct {
	ID        int64
	UserID    int64
	ExpiresAt time.Time
	Revoked   bool
}

// ProfileUpdate son los campos que el usuario puede cambiar en su perfil (Manual 11.3).
type ProfileUpdate struct {
	Nombre   *string
	Apellido *string
	FotoURL  **string // nil: no cambia; puntero a nil: se borra
}

// Store abre una unidad de trabajo transaccional.
// Todo lo que se haga dentro de fn se confirma junto o se revierte junto.
type Store interface {
	InTx(ctx context.Context, fn func(tx TxStore) error) error
}

// TxStore son las operaciones disponibles dentro de una transacción.
// Los "no encontrado" se devuelven como *apperr.Error 404.
type TxStore interface {
	UserByEmail(ctx context.Context, email string) (*User, error)
	// UserByIDForUpdate bloquea la fila del usuario hasta el fin de la transacción.
	UserByIDForUpdate(ctx context.Context, id int64) (*User, error)
	UserByID(ctx context.Context, id int64) (*User, error)
	// Grants combina los permisos del rol y los adicionales del usuario (usuario_permisos).
	Grants(ctx context.Context, userID int64, rolID int) (Grants, error)

	SetLoginFailure(ctx context.Context, userID int64, attempts int, lockedUntil *time.Time) error
	SetLoginSuccess(ctx context.Context, userID int64, at time.Time) error

	InsertRefreshToken(ctx context.Context, userID int64, hash string, expiresAt time.Time) error
	// RefreshTokenForUpdate bloquea la fila: dos renovaciones simultáneas del mismo token
	// no pueden pasar las dos (la segunda verá el token revocado).
	RefreshTokenForUpdate(ctx context.Context, hash string) (*RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, id int64) error
	RevokeAllRefreshTokens(ctx context.Context, userID int64) (int64, error)

	UpdatePassword(ctx context.Context, userID int64, hash string) error
	UpdateProfile(ctx context.Context, userID int64, p ProfileUpdate) error

	Audit(ctx context.Context, e audit.Event) error
}
