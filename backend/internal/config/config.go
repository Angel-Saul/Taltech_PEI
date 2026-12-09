// Package config carga y valida la configuración del servidor a partir de
// variables de entorno. Ningún valor sensible tiene un valor por defecto.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Entornos válidos.
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// Config agrupa toda la configuración del proceso.
type Config struct {
	Env             string
	HTTPAddr        string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	CORSOrigins     []string
	LogLevel        slog.Level
	LogFormat       string // "text" o "json"
	// LogFile, si no está vacío, recibe también el log (además de la consola) para
	// revisarlo después o vigilarlo con scripts/monitor.ps1. Se recomienda SEI_LOG_FORMAT=json.
	LogFile       string
	HealthTimeout time.Duration
	// OutboxAlertThreshold: número de eventos de auditoría pendientes a partir del
	// cual /health marca la cola como problema (MongoDB lleva tiempo caído).
	OutboxAlertThreshold int64

	MySQL MySQLConfig
	Mongo MongoConfig
	Auth  AuthConfig
	// Publicador del outbox de auditoría hacia MongoDB.
	Outbox OutboxConfig
	// Zona horaria con la que se decide qué día es "hoy" para las fechas de los eventos.
	Location *time.Location
	Uploads  UploadsConfig
	Presel   PreselConfig
	// Correo y recuperación de contraseña.
	Mail MailConfig
	// HTTPS (cifrado en tránsito).
	TLS TLSConfig
}

// TLSConfig configura HTTPS. Con CertFile y KeyFile el servidor atiende solo por HTTPS
// (TLS 1.2 o superior) y envía la cabecera HSTS. BehindProxy indica que el cifrado lo
// termina un proxy inverso (IIS, Nginx, Caddy) y la API escucha en HTTP solo hacia él.
type TLSConfig struct {
	CertFile    string
	KeyFile     string
	BehindProxy bool
}

// Enabled indica si la API atiende directamente por HTTPS.
func (t TLSConfig) Enabled() bool { return t.CertFile != "" && t.KeyFile != "" }

// Secure indica si los clientes llegan por HTTPS, directo o a través del proxy.
func (t TLSConfig) Secure() bool { return t.Enabled() || t.BehindProxy }

// MailConfig configura el envío de correos y la recuperación de contraseña.
// Sin SMTPHost, en desarrollo los correos se escriben en el log; en producción la
// recuperación por correo queda desactivada (responde 503).
type MailConfig struct {
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	From         string
	// FrontendURL es la dirección del frontend; el enlace de recuperación apunta a
	// FrontendURL + "/restablecer#token=...".
	FrontendURL string
	ResetTTL    time.Duration
}

// Enabled indica si hay servidor SMTP configurado.
func (m MailConfig) Enabled() bool { return m.SMTPHost != "" }

// UploadsConfig configura el almacenamiento local de evidencias (RNF-C-04: sin infraestructura extra).
type UploadsConfig struct {
	Dir      string
	MaxBytes int64
}

// PreselConfig son los requisitos mínimos del filtro automático (RN-02, decisión 4).
type PreselConfig struct {
	MinDescripcion  int
	RequireEvidence bool
}

// OutboxConfig configura la copia de la auditoría de MySQL (bitacora) a MongoDB.
type OutboxConfig struct {
	Enabled    bool
	Interval   time.Duration
	BatchSize  int
	MaxBackoff time.Duration
}

// AuthConfig contiene la configuración de autenticación (RN-11, RNF-S-01).
type AuthConfig struct {
	// JWTSecret firma los access tokens con HMAC-SHA256. Mínimo 32 caracteres.
	JWTSecret  string
	Issuer     string
	Audience   string
	AccessTTL  time.Duration // RN-11: 1 hora
	RefreshTTL time.Duration // RN-11: 7 días
	// Bloqueo por intentos fallidos (protección contra fuerza bruta).
	MaxFailedLogins int
	LockoutDuration time.Duration
	BcryptCost      int
	// Límite de peticiones a /auth/login y /auth/refresh por IP y por minuto.
	LoginRatePerMinute int
}

// MySQLConfig contiene los datos de conexión a MySQL.
type MySQLConfig struct {
	Host            string
	Port            int
	User            string
	Password        string
	Database        string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnectTimeout  time.Duration
	// SchemaVersion es la versión mínima de schema_migraciones que el backend espera.
	SchemaVersion string
}

// Addr devuelve host:puerto.
func (m MySQLConfig) Addr() string {
	return fmt.Sprintf("%s:%d", m.Host, m.Port)
}

// MongoConfig contiene los datos de conexión a MongoDB.
type MongoConfig struct {
	URI            string
	Database       string
	ConnectTimeout time.Duration
	// Required indica si el servidor debe negarse a arrancar sin MongoDB.
	// Por diseño (patrón outbox) la API funciona sin MongoDB, así que por defecto es false.
	Required bool
}

// IsProduction indica si el proceso corre en producción.
func (c Config) IsProduction() bool { return c.Env == EnvProduction }

// Load lee la configuración usando getenv (normalmente os.Getenv).
// Devuelve todos los errores de validación juntos, no solo el primero.
func Load(getenv func(string) string) (Config, error) {
	r := reader{getenv: getenv}

	cfg := Config{
		Env:                  r.str("SEI_ENV", EnvDevelopment),
		HTTPAddr:             r.str("SEI_HTTP_ADDR", ":8080"),
		ReadTimeout:          r.duration("SEI_HTTP_READ_TIMEOUT", 10*time.Second),
		WriteTimeout:         r.duration("SEI_HTTP_WRITE_TIMEOUT", 30*time.Second),
		IdleTimeout:          r.duration("SEI_HTTP_IDLE_TIMEOUT", 60*time.Second),
		ShutdownTimeout:      r.duration("SEI_SHUTDOWN_TIMEOUT", 15*time.Second),
		CORSOrigins:          r.list("SEI_CORS_ORIGINS", []string{"http://localhost:5173"}),
		LogLevel:             r.level("SEI_LOG_LEVEL", slog.LevelInfo),
		LogFormat:            strings.ToLower(r.str("SEI_LOG_FORMAT", "text")),
		LogFile:              r.str("SEI_LOG_FILE", ""),
		HealthTimeout:        r.duration("SEI_HEALTH_TIMEOUT", 3*time.Second),
		OutboxAlertThreshold: int64(r.integer("SEI_OUTBOX_ALERT_THRESHOLD", 1000)),
		MySQL: MySQLConfig{
			Host:            r.str("MYSQL_HOST", "127.0.0.1"),
			Port:            r.integer("MYSQL_PORT", 3306),
			User:            r.str("MYSQL_USER", ""),
			Password:        getenv("MYSQL_PASSWORD"),
			Database:        r.str("MYSQL_DATABASE", "pei_db"),
			MaxOpenConns:    r.integer("MYSQL_MAX_OPEN_CONNS", 20),
			MaxIdleConns:    r.integer("MYSQL_MAX_IDLE_CONNS", 10),
			ConnMaxLifetime: r.duration("MYSQL_CONN_MAX_LIFETIME", 30*time.Minute),
			ConnectTimeout:  r.duration("MYSQL_CONNECT_TIMEOUT", 10*time.Second),
			SchemaVersion:   r.str("MYSQL_SCHEMA_VERSION", "0004_v4"),
		},
		Mongo: MongoConfig{
			URI:            r.str("MONGO_URI", "mongodb://localhost:27017"),
			Database:       r.str("MONGO_DATABASE", "pei_docs"),
			ConnectTimeout: r.duration("MONGO_CONNECT_TIMEOUT", 5*time.Second),
			Required:       r.boolean("MONGO_REQUIRED", false),
		},
		Uploads: UploadsConfig{
			Dir:      r.str("SEI_UPLOAD_DIR", "uploads"),
			MaxBytes: int64(r.integer("SEI_UPLOAD_MAX_MB", 10)) << 20,
		},
		Presel: PreselConfig{
			MinDescripcion:  r.integer("SEI_PRESEL_MIN_DESCRIPCION", 100),
			RequireEvidence: r.boolean("SEI_PRESEL_REQUIERE_EVIDENCIA", true),
		},
		Outbox: OutboxConfig{
			Enabled:    r.boolean("SEI_OUTBOX_ENABLED", true),
			Interval:   r.duration("SEI_OUTBOX_INTERVAL", 2*time.Second),
			BatchSize:  r.integer("SEI_OUTBOX_BATCH", 100),
			MaxBackoff: r.duration("SEI_OUTBOX_MAX_BACKOFF", 5*time.Minute),
		},
		Mail: MailConfig{
			SMTPHost:     r.str("SEI_SMTP_HOST", ""),
			SMTPPort:     r.integer("SEI_SMTP_PORT", 587),
			SMTPUser:     r.str("SEI_SMTP_USER", ""),
			SMTPPassword: getenv("SEI_SMTP_PASSWORD"),
			From:         r.str("SEI_SMTP_FROM", ""),
			FrontendURL:  strings.TrimRight(r.str("SEI_FRONTEND_URL", "http://localhost:5173"), "/"),
			ResetTTL:     r.duration("SEI_RESET_TTL", time.Hour),
		},
		TLS: TLSConfig{
			CertFile:    r.str("SEI_TLS_CERT", ""),
			KeyFile:     r.str("SEI_TLS_KEY", ""),
			BehindProxy: r.boolean("SEI_TLS_PROXY", false),
		},
		Auth: AuthConfig{
			JWTSecret:          strings.TrimSpace(getenv("SEI_JWT_SECRET")),
			Issuer:             r.str("SEI_JWT_ISSUER", "sei-api"),
			Audience:           r.str("SEI_JWT_AUDIENCE", "pei"),
			AccessTTL:          r.duration("SEI_ACCESS_TOKEN_TTL", time.Hour),
			RefreshTTL:         r.duration("SEI_REFRESH_TOKEN_TTL", 7*24*time.Hour),
			MaxFailedLogins:    r.integer("SEI_MAX_FAILED_LOGINS", 5),
			LockoutDuration:    r.duration("SEI_LOCKOUT_DURATION", 15*time.Minute),
			BcryptCost:         r.integer("SEI_BCRYPT_COST", 12),
			LoginRatePerMinute: r.integer("SEI_LOGIN_RATE_PER_MINUTE", 20),
		},
	}

	// Validaciones semánticas
	switch cfg.Env {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		r.fail("SEI_ENV", "debe ser development, test o production")
	}
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		r.fail("SEI_LOG_FORMAT", "debe ser text o json")
	}
	if cfg.MySQL.User == "" {
		r.fail("MYSQL_USER", "es obligatorio")
	}
	if cfg.MySQL.Port < 1 || cfg.MySQL.Port > 65535 {
		r.fail("MYSQL_PORT", "debe estar entre 1 y 65535")
	}
	if cfg.MySQL.Database == "" {
		r.fail("MYSQL_DATABASE", "es obligatorio")
	}
	if cfg.MySQL.MaxOpenConns < 1 {
		r.fail("MYSQL_MAX_OPEN_CONNS", "debe ser mayor que 0")
	}
	if cfg.MySQL.MaxIdleConns < 0 || cfg.MySQL.MaxIdleConns > cfg.MySQL.MaxOpenConns {
		r.fail("MYSQL_MAX_IDLE_CONNS", "debe estar entre 0 y MYSQL_MAX_OPEN_CONNS")
	}
	if u, err := url.Parse(cfg.Mongo.URI); err != nil || (u.Scheme != "mongodb" && u.Scheme != "mongodb+srv") {
		r.fail("MONGO_URI", "debe empezar con mongodb:// o mongodb+srv://")
	}
	if cfg.Mongo.Database == "" {
		r.fail("MONGO_DATABASE", "es obligatorio")
	}
	switch {
	case cfg.Auth.JWTSecret == "":
		r.fail("SEI_JWT_SECRET", "es obligatorio (genera uno: ver .env.example)")
	case len(cfg.Auth.JWTSecret) < 32:
		r.fail("SEI_JWT_SECRET", "debe tener al menos 32 caracteres")
	case strings.Contains(strings.ToLower(cfg.Auth.JWTSecret), "cambia"):
		r.fail("SEI_JWT_SECRET", "todavía tiene el valor de ejemplo: genera uno propio")
	}
	if cfg.Auth.AccessTTL > cfg.Auth.RefreshTTL {
		r.fail("SEI_ACCESS_TOKEN_TTL", "no puede durar más que el refresh token")
	}
	tz := r.str("SEI_TIMEZONE", "America/Mexico_City")
	if loc, err := time.LoadLocation(tz); err != nil {
		r.fail("SEI_TIMEZONE", fmt.Sprintf("%q no es una zona horaria válida (ej. America/Mexico_City)", tz))
	} else {
		cfg.Location = loc
	}
	if cfg.Uploads.MaxBytes < 1<<20 || cfg.Uploads.MaxBytes > 100<<20 {
		r.fail("SEI_UPLOAD_MAX_MB", "debe estar entre 1 y 100")
	}
	if cfg.Presel.MinDescripcion < 0 || cfg.Presel.MinDescripcion > 5000 {
		r.fail("SEI_PRESEL_MIN_DESCRIPCION", "debe estar entre 0 y 5000")
	}
	if cfg.Outbox.BatchSize < 1 || cfg.Outbox.BatchSize > 1000 {
		r.fail("SEI_OUTBOX_BATCH", "debe estar entre 1 y 1000")
	}
	if cfg.Outbox.MaxBackoff < cfg.Outbox.Interval {
		r.fail("SEI_OUTBOX_MAX_BACKOFF", "no puede ser menor que SEI_OUTBOX_INTERVAL")
	}
	if cfg.Auth.MaxFailedLogins < 1 {
		r.fail("SEI_MAX_FAILED_LOGINS", "debe ser mayor que 0")
	}
	if cfg.Auth.BcryptCost < 10 || cfg.Auth.BcryptCost > 14 {
		r.fail("SEI_BCRYPT_COST", "debe estar entre 10 y 14")
	}
	if cfg.Auth.LoginRatePerMinute < 1 {
		r.fail("SEI_LOGIN_RATE_PER_MINUTE", "debe ser mayor que 0")
	}
	if u, err := url.Parse(cfg.Mail.FrontendURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		r.fail("SEI_FRONTEND_URL", "debe ser una URL http:// o https:// (p. ej. http://localhost:5173)")
	} else if cfg.IsProduction() && u.Scheme != "https" {
		r.fail("SEI_FRONTEND_URL", "debe usar https en producción (el enlace de recuperación viaja en ella)")
	}
	if cfg.Mail.ResetTTL < 10*time.Minute || cfg.Mail.ResetTTL > 24*time.Hour {
		r.fail("SEI_RESET_TTL", "debe estar entre 10m y 24h")
	}
	if cfg.Mail.Enabled() {
		if cfg.Mail.SMTPPort < 1 || cfg.Mail.SMTPPort > 65535 {
			r.fail("SEI_SMTP_PORT", "debe estar entre 1 y 65535")
		}
		if a, err := mail.ParseAddress(cfg.Mail.From); err != nil || !strings.Contains(a.Address, "@") {
			r.fail("SEI_SMTP_FROM", "es obligatorio con SEI_SMTP_HOST (p. ej. PEI <no-responder@utxj.edu.mx>)")
		}
		if cfg.Mail.SMTPUser != "" && cfg.Mail.SMTPPassword == "" {
			r.fail("SEI_SMTP_PASSWORD", "es obligatoria si hay SEI_SMTP_USER")
		}
	}
	switch {
	case (cfg.TLS.CertFile == "") != (cfg.TLS.KeyFile == ""):
		r.fail("SEI_TLS_CERT", "SEI_TLS_CERT y SEI_TLS_KEY se configuran juntas")
	case cfg.TLS.Enabled():
		for _, f := range []struct{ name, path string }{{"SEI_TLS_CERT", cfg.TLS.CertFile}, {"SEI_TLS_KEY", cfg.TLS.KeyFile}} {
			if st, err := os.Stat(f.path); err != nil || st.IsDir() {
				r.fail(f.name, fmt.Sprintf("no se encontró el archivo %q", f.path))
			}
		}
	case cfg.IsProduction() && !cfg.TLS.BehindProxy:
		r.fail("SEI_TLS_CERT", "en producción se exige HTTPS: configura SEI_TLS_CERT y SEI_TLS_KEY, "+
			"o SEI_TLS_PROXY=true si un proxy inverso termina el cifrado")
	}
	if cfg.IsProduction() && len(cfg.CORSOrigins) == 1 && cfg.CORSOrigins[0] == "*" {
		r.fail("SEI_CORS_ORIGINS", "no puede ser * en producción")
	}

	if len(r.errs) > 0 {
		return Config{}, fmt.Errorf("configuración inválida:\n%w", errors.Join(r.errs...))
	}
	return cfg, nil
}

// LogValue permite registrar la configuración sin exponer secretos.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("entorno", c.Env),
		slog.String("http", c.HTTPAddr),
		slog.Any("cors", c.CORSOrigins),
		slog.String("mysql", fmt.Sprintf("%s@%s/%s", c.MySQL.User, c.MySQL.Addr(), c.MySQL.Database)),
		slog.String("mysql_esquema_esperado", c.MySQL.SchemaVersion),
		slog.String("mongo", RedactURI(c.Mongo.URI)+"/"+c.Mongo.Database),
		slog.Bool("mongo_obligatorio", c.Mongo.Required),
		slog.String("jwt", fmt.Sprintf("HS256 acceso=%s refresh=%s", c.Auth.AccessTTL, c.Auth.RefreshTTL)),
		slog.String("correo", c.mailSummary()),
		slog.String("https", c.tlsSummary()),
		slog.String("archivo_log", map[bool]string{true: c.LogFile, false: "(solo consola)"}[c.LogFile != ""]),
	)
}

// RedactURI oculta la contraseña de una URI (p. ej. mongodb://user:secreto@host).
func RedactURI(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "(uri inválida)"
	}
	if u.User != nil {
		if _, has := u.User.Password(); has {
			u.User = url.UserPassword(u.User.Username(), "xxxxx")
		}
	}
	return u.String()
}

// reader acumula errores de conversión para informarlos todos a la vez.
type reader struct {
	getenv func(string) string
	errs   []error
}

func (r *reader) fail(key, msg string) {
	r.errs = append(r.errs, fmt.Errorf("  %s: %s", key, msg))
}

func (r *reader) str(key, def string) string {
	if v := strings.TrimSpace(r.getenv(key)); v != "" {
		return v
	}
	return def
}

func (r *reader) integer(key string, def int) int {
	v := strings.TrimSpace(r.getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		r.fail(key, fmt.Sprintf("%q no es un número entero", v))
		return def
	}
	return n
}

func (r *reader) boolean(key string, def bool) bool {
	v := strings.TrimSpace(r.getenv(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.fail(key, fmt.Sprintf("%q no es true/false", v))
		return def
	}
	return b
}

func (r *reader) duration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(r.getenv(key))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		r.fail(key, fmt.Sprintf("%q no es una duración válida (ej. 10s, 1m)", v))
		return def
	}
	return d
}

func (r *reader) list(key string, def []string) []string {
	v := strings.TrimSpace(r.getenv(key))
	if v == "" {
		return def
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (r *reader) level(key string, def slog.Level) slog.Level {
	v := strings.TrimSpace(r.getenv(key))
	if v == "" {
		return def
	}
	var l slog.Level
	if err := l.UnmarshalText([]byte(v)); err != nil {
		r.fail(key, "debe ser debug, info, warn o error")
		return def
	}
	return l
}

func (c Config) mailSummary() string {
	if !c.Mail.Enabled() {
		if c.IsProduction() {
			return "sin SMTP: recuperación por correo desactivada"
		}
		return "sin SMTP: los correos se escriben en el log (desarrollo)"
	}
	return fmt.Sprintf("smtp %s:%d", c.Mail.SMTPHost, c.Mail.SMTPPort)
}

func (c Config) tlsSummary() string {
	switch {
	case c.TLS.Enabled():
		return "activo (TLS 1.2+, HSTS)"
	case c.TLS.BehindProxy:
		return "terminado en el proxy inverso"
	default:
		return "desactivado (solo para desarrollo)"
	}
}
