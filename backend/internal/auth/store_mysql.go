package auth

import (
	"context"
	"database/sql"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
	"sei-api/internal/platform/mysqldb"
)

// MySQLStore implementa Store sobre pei_db.
type MySQLStore struct{ DB *sql.DB }

// InTx ejecuta fn en una transacción de MySQL.
func (s MySQLStore) InTx(ctx context.Context, fn func(TxStore) error) error {
	return mysqldb.WithTx(ctx, s.DB, func(tx *sql.Tx) error {
		return fn(mysqlTx{tx})
	})
}

type mysqlTx struct{ tx *sql.Tx }

const userColumns = `
	u.id, u.nombre, u.apellido, u.email, u.foto_url, u.password_hash, u.rol_id, r.nombre,
	u.activo, u.intentos_fallidos, u.bloqueado_hasta, u.ultimo_acceso, u.debe_cambiar_password`

func scanUser(row *sql.Row) (*User, error) {
	var u User
	var foto sql.NullString
	var locked, last sql.NullTime
	err := row.Scan(&u.ID, &u.Nombre, &u.Apellido, &u.Email, &foto, &u.PasswordHash, &u.RolID, &u.Rol,
		&u.Activo, &u.FailedAttempts, &locked, &last, &u.MustChangePass)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El usuario no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	if foto.Valid {
		u.FotoURL = &foto.String
	}
	if locked.Valid {
		t := locked.Time.UTC()
		u.LockedUntil = &t
	}
	if last.Valid {
		t := last.Time.UTC()
		u.LastAccess = &t
	}
	return &u, nil
}

func (t mysqlTx) UserByEmail(ctx context.Context, email string) (*User, error) {
	return scanUser(t.tx.QueryRowContext(ctx,
		`SELECT`+userColumns+` FROM usuarios u JOIN roles r ON r.id = u.rol_id WHERE u.email = ? FOR UPDATE`, email))
}

func (t mysqlTx) UserByID(ctx context.Context, id int64) (*User, error) {
	return scanUser(t.tx.QueryRowContext(ctx,
		`SELECT`+userColumns+` FROM usuarios u JOIN roles r ON r.id = u.rol_id WHERE u.id = ?`, id))
}

func (t mysqlTx) UserByIDForUpdate(ctx context.Context, id int64) (*User, error) {
	return scanUser(t.tx.QueryRowContext(ctx,
		`SELECT`+userColumns+` FROM usuarios u JOIN roles r ON r.id = u.rol_id WHERE u.id = ? FOR UPDATE`, id))
}

func (t mysqlTx) Grants(ctx context.Context, userID int64, rolID int) (Grants, error) {
	var g uint64
	err := t.tx.QueryRowContext(ctx, `
		SELECT COALESCE(BIT_OR(p.bit_mask), 0)
		FROM permisos p
		WHERE p.id IN (SELECT permiso_id FROM rol_permisos     WHERE rol_id = ?)
		   OR p.id IN (SELECT permiso_id FROM usuario_permisos WHERE usuario_id = ?)`,
		rolID, userID).Scan(&g)
	if err != nil {
		return 0, mysqldb.Translate(err)
	}
	return Grants(g), nil
}

func (t mysqlTx) SetLoginFailure(ctx context.Context, userID int64, attempts int, lockedUntil *time.Time) error {
	var lu any
	if lockedUntil != nil {
		lu = lockedUntil.UTC()
	}
	_, err := t.tx.ExecContext(ctx,
		`UPDATE usuarios SET intentos_fallidos = ?, bloqueado_hasta = ? WHERE id = ?`, attempts, lu, userID)
	return mysqldb.Translate(err)
}

func (t mysqlTx) SetLoginSuccess(ctx context.Context, userID int64, at time.Time) error {
	_, err := t.tx.ExecContext(ctx,
		`UPDATE usuarios SET intentos_fallidos = 0, bloqueado_hasta = NULL, ultimo_acceso = ? WHERE id = ?`,
		at.UTC(), userID)
	return mysqldb.Translate(err)
}

func (t mysqlTx) InsertRefreshToken(ctx context.Context, userID int64, hash string, expiresAt time.Time) error {
	_, err := t.tx.ExecContext(ctx,
		`INSERT INTO tokens_refresh (usuario_id, token_hash, expira_en) VALUES (?, ?, ?)`,
		userID, hash, expiresAt.UTC())
	return mysqldb.Translate(err)
}

func (t mysqlTx) RefreshTokenForUpdate(ctx context.Context, hash string) (*RefreshToken, error) {
	var rt RefreshToken
	err := t.tx.QueryRowContext(ctx,
		`SELECT id, usuario_id, expira_en, revocado FROM tokens_refresh WHERE token_hash = ? FOR UPDATE`, hash).
		Scan(&rt.ID, &rt.UserID, &rt.ExpiresAt, &rt.Revoked)
	if err == sql.ErrNoRows {
		return nil, apperr.NotFound("El token no existe.")
	}
	if err != nil {
		return nil, mysqldb.Translate(err)
	}
	rt.ExpiresAt = rt.ExpiresAt.UTC()
	return &rt, nil
}

func (t mysqlTx) RevokeRefreshToken(ctx context.Context, id int64) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE tokens_refresh SET revocado = 1 WHERE id = ?`, id)
	return mysqldb.Translate(err)
}

func (t mysqlTx) RevokeAllRefreshTokens(ctx context.Context, userID int64) (int64, error) {
	res, err := t.tx.ExecContext(ctx,
		`UPDATE tokens_refresh SET revocado = 1 WHERE usuario_id = ? AND revocado = 0`, userID)
	if err != nil {
		return 0, mysqldb.Translate(err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (t mysqlTx) UpdatePassword(ctx context.Context, userID int64, hash string) error {
	_, err := t.tx.ExecContext(ctx,
		`UPDATE usuarios SET password_hash = ?, debe_cambiar_password = 0 WHERE id = ?`, hash, userID)
	return mysqldb.Translate(err)
}

func (t mysqlTx) UpdateProfile(ctx context.Context, userID int64, p ProfileUpdate) error {
	set := ""
	var args []any
	if p.Nombre != nil {
		set += "nombre = ?, "
		args = append(args, *p.Nombre)
	}
	if p.Apellido != nil {
		set += "apellido = ?, "
		args = append(args, *p.Apellido)
	}
	if p.FotoURL != nil {
		set += "foto_url = ?, "
		if *p.FotoURL == nil {
			args = append(args, nil)
		} else {
			args = append(args, **p.FotoURL)
		}
	}
	if set == "" {
		return nil
	}
	// Los nombres de columna son fijos (no vienen del cliente); los valores van como parámetros.
	args = append(args, userID)
	_, err := t.tx.ExecContext(ctx, `UPDATE usuarios SET `+set[:len(set)-2]+` WHERE id = ?`, args...)
	return mysqldb.Translate(err)
}

func (t mysqlTx) Audit(ctx context.Context, e audit.Event) error {
	_, err := audit.Insert(ctx, t.tx, e)
	return err
}
