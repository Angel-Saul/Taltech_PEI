package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
)

// Options configura el servicio (valores de config.AuthConfig).
type Options struct {
	RefreshTTL      time.Duration
	MaxFailedLogins int
	LockoutDuration time.Duration
}

// Service implementa los casos de uso de autenticación.
type Service struct {
	store     Store
	tokens    *TokenManager
	hasher    Hasher
	opts      Options
	now       func() time.Time
	dummyHash string // para que un correo inexistente tarde lo mismo que uno existente
}

// NewService crea el servicio. Calcula un hash de referencia (tarda lo que cueste bcrypt).
func NewService(store Store, tokens *TokenManager, hasher Hasher, opts Options) (*Service, error) {
	dummy, err := hasher.Hash("contraseña-de-referencia-para-igualar-tiempos-1")
	if err != nil {
		return nil, err
	}
	return &Service{store: store, tokens: tokens, hasher: hasher, opts: opts, now: time.Now, dummyHash: dummy}, nil
}

// Profile es la información del usuario autenticado (Manual 11.2).
type Profile struct {
	ID             int64      `json:"id"`
	Nombre         string     `json:"nombre"`
	Apellido       string     `json:"apellido"`
	Email          string     `json:"email"`
	FotoURL        *string    `json:"foto_url"`
	Rol            string     `json:"rol"`
	Permisos       []string   `json:"permisos"`
	Grants         Grants     `json:"grants"`
	MustChangePass bool       `json:"debe_cambiar_password"`
	UltimoAcceso   *time.Time `json:"ultimo_acceso"`
}

// Session es la respuesta de login, refresh y cambio de contraseña.
type Session struct {
	AccessToken      string    `json:"access_token"`
	TokenType        string    `json:"token_type"`
	ExpiresIn        int64     `json:"expires_in"`
	ExpiresAt        time.Time `json:"expira_en"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresIn int64     `json:"refresh_expires_in"`
	User             Profile   `json:"usuario"`
}

var (
	errBadCredentials = apperr.Unauthorized("Correo o contraseña incorrectos.")
	errBadRefresh     = apperr.Unauthorized("La sesión no es válida. Inicia sesión de nuevo.")
)

// NormalizeEmail recorta espacios y pasa a minúsculas (RN-12: el correo es el identificador).
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// Login valida las credenciales y abre una sesión.
//
// Reglas:
//   - Correo inexistente y contraseña incorrecta dan el mismo mensaje y tardan lo mismo.
//   - Tras MaxFailedLogins intentos fallidos la cuenta se bloquea LockoutDuration.
//   - Una cuenta inactiva no puede iniciar sesión (solo se informa si la contraseña es correcta).
//   - Cada intento queda en la auditoría.
func (s *Service) Login(ctx context.Context, email, password string, meta audit.Meta) (*Session, error) {
	email = NormalizeEmail(email)
	fields := map[string]string{}
	if email == "" {
		fields["email"] = "El correo es obligatorio."
	}
	if password == "" {
		fields["password"] = "La contraseña es obligatoria."
	}
	if len(fields) > 0 {
		return nil, apperr.Validation("Revisa los campos marcados.").WithDetails(fields)
	}

	var session *Session
	var outcome error // error de negocio que se devuelve DESPUÉS de confirmar la transacción

	err := s.store.InTx(ctx, func(tx TxStore) error {
		now := s.now().UTC()
		u, err := tx.UserByEmail(ctx, email)
		if isNotFound(err) {
			_ = s.hasher.Compare(s.dummyHash, password)
			outcome = errBadCredentials
			return tx.Audit(ctx, audit.Event{
				Category: audit.CatAutenticacion, Action: "login_fallido", Entity: "usuarios",
				Extra: map[string]any{"email_intentado": truncateRunes(email, 150), "motivo": "correo_inexistente"},
				Meta:  meta,
			})
		}
		if err != nil {
			return err
		}
		actor := audit.Actor{UserID: u.ID, Email: u.Email, Rol: u.Rol}

		if u.LockedUntil != nil && now.Before(*u.LockedUntil) {
			outcome = lockedError(u.LockedUntil.Sub(now))
			return tx.Audit(ctx, audit.Event{
				Category: audit.CatAutenticacion, Action: "login_bloqueado", Entity: "usuarios",
				EntityID: audit.Int64(u.ID), Actor: actor, Meta: meta,
			})
		}

		if err := s.hasher.Compare(u.PasswordHash, password); err != nil {
			if !errors.Is(err, ErrPasswordMismatch) {
				return fmt.Errorf("verificar contraseña: %w", err)
			}
			attempts := u.FailedAttempts + 1
			var lockedUntil *time.Time
			outcome = errBadCredentials
			action := "login_fallido"
			if attempts >= s.opts.MaxFailedLogins {
				t := now.Add(s.opts.LockoutDuration)
				lockedUntil = &t
				attempts = 0
				outcome = lockedError(s.opts.LockoutDuration)
				action = "cuenta_bloqueada"
			}
			if err := tx.SetLoginFailure(ctx, u.ID, attempts, lockedUntil); err != nil {
				return err
			}
			return tx.Audit(ctx, audit.Event{
				Category: audit.CatAutenticacion, Action: action, Entity: "usuarios",
				EntityID: audit.Int64(u.ID), Actor: actor, Meta: meta,
				Extra: map[string]any{"motivo": "password_incorrecta", "intentos": u.FailedAttempts + 1},
			})
		}

		if !u.Activo {
			outcome = apperr.Forbidden("La cuenta está desactivada. Contacta al administrador.")
			return tx.Audit(ctx, audit.Event{
				Category: audit.CatAutenticacion, Action: "login_rechazado", Entity: "usuarios",
				EntityID: audit.Int64(u.ID), Actor: actor, Meta: meta,
				Extra: map[string]any{"motivo": "cuenta_inactiva"},
			})
		}

		if err := tx.SetLoginSuccess(ctx, u.ID, now); err != nil {
			return err
		}
		u.LastAccess = &now
		session, err = s.openSession(ctx, tx, u, now)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, audit.Event{
			Category: audit.CatAutenticacion, Action: "login", Entity: "usuarios",
			EntityID: audit.Int64(u.ID), Actor: actor, Meta: meta,
		})
	})
	if err != nil {
		return nil, err
	}
	if outcome != nil {
		return nil, outcome
	}
	return session, nil
}

// Refresh cambia un refresh token válido por una sesión nueva (rotación).
//
// Si llega un token ya revocado, se asume que fue robado y reutilizado:
// se cierran TODAS las sesiones del usuario.
func (s *Service) Refresh(ctx context.Context, token string, meta audit.Meta) (*Session, error) {
	if strings.TrimSpace(token) == "" {
		return nil, apperr.Validation("Revisa los campos marcados.").
			WithDetails(map[string]string{"refresh_token": "Es obligatorio."})
	}
	var session *Session
	var outcome error

	err := s.store.InTx(ctx, func(tx TxStore) error {
		now := s.now().UTC()
		rt, err := tx.RefreshTokenForUpdate(ctx, HashRefreshToken(token))
		if isNotFound(err) {
			outcome = errBadRefresh
			return nil
		}
		if err != nil {
			return err
		}

		if rt.Revoked {
			n, err := tx.RevokeAllRefreshTokens(ctx, rt.UserID)
			if err != nil {
				return err
			}
			outcome = apperr.Unauthorized("Por seguridad se cerraron todas tus sesiones. Inicia sesión de nuevo.")
			return tx.Audit(ctx, audit.Event{
				Category: audit.CatAutenticacion, Action: "refresh_reutilizado", Entity: "usuarios",
				EntityID: audit.Int64(rt.UserID), Actor: audit.Actor{UserID: rt.UserID}, Meta: meta,
				Extra: map[string]any{"sesiones_cerradas": n},
			})
		}
		if !now.Before(rt.ExpiresAt) {
			outcome = apperr.Unauthorized("La sesión expiró. Inicia sesión de nuevo.")
			return tx.RevokeRefreshToken(ctx, rt.ID)
		}

		u, err := tx.UserByIDForUpdate(ctx, rt.UserID)
		if err != nil {
			return err
		}
		if !u.Activo {
			if _, err := tx.RevokeAllRefreshTokens(ctx, u.ID); err != nil {
				return err
			}
			outcome = apperr.Unauthorized("La cuenta está desactivada.")
			return nil
		}

		if err := tx.RevokeRefreshToken(ctx, rt.ID); err != nil {
			return err
		}
		session, err = s.openSession(ctx, tx, u, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	if outcome != nil {
		return nil, outcome
	}
	return session, nil
}

// Logout revoca un refresh token. Es idempotente: un token desconocido no es error.
func (s *Service) Logout(ctx context.Context, token string, meta audit.Meta) error {
	if strings.TrimSpace(token) == "" {
		return apperr.Validation("Revisa los campos marcados.").
			WithDetails(map[string]string{"refresh_token": "Es obligatorio."})
	}
	return s.store.InTx(ctx, func(tx TxStore) error {
		rt, err := tx.RefreshTokenForUpdate(ctx, HashRefreshToken(token))
		if isNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if rt.Revoked {
			return nil
		}
		if err := tx.RevokeRefreshToken(ctx, rt.ID); err != nil {
			return err
		}
		actor := audit.Actor{UserID: rt.UserID}
		if u, err := tx.UserByID(ctx, rt.UserID); err == nil {
			actor.Email, actor.Rol = u.Email, u.Rol
		}
		return tx.Audit(ctx, audit.Event{
			Category: audit.CatAutenticacion, Action: "logout", Entity: "usuarios",
			EntityID: audit.Int64(rt.UserID), Actor: actor, Meta: meta,
		})
	})
}

// LogoutAll cierra todas las sesiones del usuario (Manual 11.4).
// El access token actual sigue siendo válido hasta que expire (máximo AccessTTL).
func (s *Service) LogoutAll(ctx context.Context, p Principal, meta audit.Meta) (int64, error) {
	var n int64
	err := s.store.InTx(ctx, func(tx TxStore) error {
		var err error
		n, err = tx.RevokeAllRefreshTokens(ctx, p.UserID)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, audit.Event{
			Category: audit.CatAutenticacion, Action: "logout_todos", Entity: "usuarios",
			EntityID: audit.Int64(p.UserID), Actor: p.Actor(), Meta: meta,
			Extra: map[string]any{"sesiones_cerradas": n},
		})
	})
	return n, err
}

// Me devuelve el perfil actual del usuario, con sus permisos vigentes en la base.
func (s *Service) Me(ctx context.Context, userID int64) (*Profile, error) {
	var prof *Profile
	err := s.store.InTx(ctx, func(tx TxStore) error {
		u, err := tx.UserByID(ctx, userID)
		if err != nil {
			return err
		}
		g, err := tx.Grants(ctx, u.ID, u.RolID)
		if err != nil {
			return err
		}
		prof = profileOf(u, g)
		return nil
	})
	return prof, err
}

// ProfileInput son los cambios pedidos al perfil. FotoURLSet distingue "no enviado" de "null".
type ProfileInput struct {
	Nombre     *string
	Apellido   *string
	FotoURLSet bool
	FotoURL    *string
}

// UpdateProfile cambia nombre, apellido o foto del propio usuario (Manual 11.3).
func (s *Service) UpdateProfile(ctx context.Context, p Principal, in ProfileInput, meta audit.Meta) (*Profile, error) {
	upd, fields := validateProfile(in)
	if len(fields) > 0 {
		return nil, apperr.Validation("Revisa los campos marcados.").WithDetails(fields)
	}
	err := s.store.InTx(ctx, func(tx TxStore) error {
		before, err := tx.UserByIDForUpdate(ctx, p.UserID)
		if err != nil {
			return err
		}
		if err := tx.UpdateProfile(ctx, p.UserID, upd); err != nil {
			return err
		}
		after, err := tx.UserByID(ctx, p.UserID)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, audit.Event{
			Category: audit.CatUsuario, Action: "actualizar_perfil", Entity: "usuarios",
			EntityID: audit.Int64(p.UserID), Actor: p.Actor(), Meta: meta,
			Before: profileFields(before), After: profileFields(after),
		})
	})
	if err != nil {
		return nil, err
	}
	return s.Me(ctx, p.UserID)
}

// ChangePassword cambia la contraseña, cierra las demás sesiones y devuelve una sesión
// nueva para que el dispositivo actual siga conectado.
func (s *Service) ChangePassword(ctx context.Context, p Principal, current, next string, meta audit.Meta) (*Session, error) {
	fields := map[string]string{}
	if current == "" {
		fields["password_actual"] = "Es obligatoria."
	}
	if msg := ValidatePassword(next, p.Email); msg != "" {
		fields["password_nueva"] = msg
	} else if next == current {
		fields["password_nueva"] = "Debe ser distinta de la actual."
	}
	if len(fields) > 0 {
		return nil, apperr.Validation("Revisa los campos marcados.").WithDetails(fields)
	}

	newHash, err := s.hasher.Hash(next)
	if err != nil {
		return nil, apperr.Internal(err)
	}

	var session *Session
	var outcome error
	err = s.store.InTx(ctx, func(tx TxStore) error {
		now := s.now().UTC()
		u, err := tx.UserByIDForUpdate(ctx, p.UserID)
		if err != nil {
			return err
		}
		if err := s.hasher.Compare(u.PasswordHash, current); err != nil {
			if !errors.Is(err, ErrPasswordMismatch) {
				return err
			}
			outcome = apperr.Validation("Revisa los campos marcados.").
				WithDetails(map[string]string{"password_actual": "La contraseña actual es incorrecta."})
			return nil
		}
		if err := tx.UpdatePassword(ctx, u.ID, newHash); err != nil {
			return err
		}
		n, err := tx.RevokeAllRefreshTokens(ctx, u.ID)
		if err != nil {
			return err
		}
		u.MustChangePass = false
		session, err = s.openSession(ctx, tx, u, now)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, audit.Event{
			Category: audit.CatAutenticacion, Action: "cambio_password", Entity: "usuarios",
			EntityID: audit.Int64(u.ID), Actor: p.Actor(), Meta: meta,
			Extra: map[string]any{"sesiones_cerradas": n},
		})
	})
	if err != nil {
		return nil, err
	}
	if outcome != nil {
		return nil, outcome
	}
	return session, nil
}

// openSession emite el access token y guarda un refresh token nuevo.
func (s *Service) openSession(ctx context.Context, tx TxStore, u *User, now time.Time) (*Session, error) {
	grants, err := tx.Grants(ctx, u.ID, u.RolID)
	if err != nil {
		return nil, err
	}
	access, exp, err := s.tokens.Issue(u.ID, u.Email, u.Rol, grants, u.MustChangePass)
	if err != nil {
		return nil, err
	}
	refresh, hash, err := NewRefreshToken()
	if err != nil {
		return nil, err
	}
	if err := tx.InsertRefreshToken(ctx, u.ID, hash, now.Add(s.opts.RefreshTTL)); err != nil {
		return nil, err
	}
	return &Session{
		AccessToken:      access,
		TokenType:        "Bearer",
		ExpiresIn:        int64(s.tokens.TTL().Seconds()),
		ExpiresAt:        exp,
		RefreshToken:     refresh,
		RefreshExpiresIn: int64(s.opts.RefreshTTL.Seconds()),
		User:             *profileOf(u, grants),
	}, nil
}

func profileOf(u *User, g Grants) *Profile {
	return &Profile{
		ID: u.ID, Nombre: u.Nombre, Apellido: u.Apellido, Email: u.Email, FotoURL: u.FotoURL,
		Rol: u.Rol, Permisos: g.Names(), Grants: g, MustChangePass: u.MustChangePass, UltimoAcceso: u.LastAccess,
	}
}

func profileFields(u *User) map[string]any {
	return map[string]any{"nombre": u.Nombre, "apellido": u.Apellido, "foto_url": u.FotoURL}
}

func validateProfile(in ProfileInput) (ProfileUpdate, map[string]string) {
	var upd ProfileUpdate
	fields := map[string]string{}
	checkName := func(field string, v *string) *string {
		if v == nil {
			return nil
		}
		t := strings.TrimSpace(*v)
		switch n := utf8.RuneCountInString(t); {
		case n == 0:
			fields[field] = "No puede estar vacío."
		case n > 100:
			fields[field] = "No puede tener más de 100 caracteres."
		}
		return &t
	}
	upd.Nombre = checkName("nombre", in.Nombre)
	upd.Apellido = checkName("apellido", in.Apellido)

	if in.FotoURLSet {
		foto := in.FotoURL
		if foto != nil {
			t := strings.TrimSpace(*foto)
			if t == "" {
				foto = nil
			} else if msg := validatePhotoURL(t); msg != "" {
				fields["foto_url"] = msg
			} else {
				foto = &t
			}
		}
		upd.FotoURL = &foto
	}
	if upd.Nombre == nil && upd.Apellido == nil && upd.FotoURL == nil && len(fields) == 0 {
		fields["_"] = "No se envió ningún campo para actualizar (nombre, apellido o foto_url)."
	}
	return upd, fields
}

func validatePhotoURL(s string) string {
	if utf8.RuneCountInString(s) > 500 {
		return "No puede tener más de 500 caracteres."
	}
	if strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") {
		return "" // ruta local, p. ej. /uploads/fotos/12.jpg
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "Debe ser una URL http(s) o una ruta que empiece con /."
	}
	return ""
}

func lockedError(remaining time.Duration) error {
	min := int(remaining.Round(time.Minute).Minutes())
	if min < 1 {
		min = 1
	}
	return apperr.TooManyRequests(fmt.Sprintf(
		"Demasiados intentos fallidos. La cuenta está bloqueada; intenta de nuevo en %d minuto(s).", min))
}

func isNotFound(err error) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
