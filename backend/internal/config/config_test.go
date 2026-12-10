package config

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testSecret = "0123456789abcdef0123456789abcdef-secreto-de-prueba"

// env simula variables de entorno; agrega un SEI_JWT_SECRET válido si no se indica.
func env(m map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := m[k]; ok {
			return v
		}
		if k == "SEI_JWT_SECRET" {
			return testSecret
		}
		return ""
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"MYSQL_USER": "sei_app"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	checks := []struct {
		name      string
		got, want any
	}{
		{"Env", cfg.Env, EnvDevelopment},
		{"HTTPAddr", cfg.HTTPAddr, ":8080"},
		{"MySQL.Host", cfg.MySQL.Host, "127.0.0.1"},
		{"MySQL.Database", cfg.MySQL.Database, "pei_db"},
		{"MySQL.SchemaVersion", cfg.MySQL.SchemaVersion, "0004_v4"},
		{"Mongo.URI", cfg.Mongo.URI, "mongodb://localhost:27017"},
		{"Mongo.Database", cfg.Mongo.Database, "pei_docs"},
		{"Mongo.Required", cfg.Mongo.Required, false},
		{"ShutdownTimeout", cfg.ShutdownTimeout, 15 * time.Second},
		{"LogLevel", cfg.LogLevel, slog.LevelInfo},
		{"Auth.AccessTTL", cfg.Auth.AccessTTL, time.Hour},
		{"Auth.RefreshTTL", cfg.Auth.RefreshTTL, 7 * 24 * time.Hour},
		{"Auth.MaxFailedLogins", cfg.Auth.MaxFailedLogins, 5},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, se esperaba %v", c.name, c.got, c.want)
		}
	}
}

func TestLoadCustomPort(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"MYSQL_USER": "sei_app", "MYSQL_PORT": "40343", "MYSQL_PASSWORD": "p@ss:w/rd",
		"SEI_CORS_ORIGINS": "http://localhost:5173, http://127.0.0.1:5173",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MySQL.Port != 40343 || cfg.MySQL.Addr() != "127.0.0.1:40343" {
		t.Errorf("puerto/addr = %d/%s", cfg.MySQL.Port, cfg.MySQL.Addr())
	}
	if len(cfg.CORSOrigins) != 2 || cfg.CORSOrigins[1] != "http://127.0.0.1:5173" {
		t.Errorf("CORSOrigins = %v", cfg.CORSOrigins)
	}
}

func TestLoadReportsAllErrors(t *testing.T) {
	_, err := Load(env(map[string]string{
		"SEI_ENV":       "staging",
		"MYSQL_PORT":    "abc",
		"MONGO_URI":     "http://localhost",
		"SEI_LOG_LEVEL": "verbose",
	}))
	if err == nil {
		t.Fatal("se esperaba error")
	}
	msg := err.Error()
	for _, key := range []string{"SEI_ENV", "MYSQL_PORT", "MYSQL_USER", "MONGO_URI", "SEI_LOG_LEVEL"} {
		if !strings.Contains(msg, key) {
			t.Errorf("el error no menciona %s:\n%s", key, msg)
		}
	}
}

func TestJWTSecretValidation(t *testing.T) {
	cases := map[string]string{
		"":      "es obligatorio",
		"corto": "al menos 32",
		"cambia_esto_por_un_secreto_largo_y_aleatorio": "valor de ejemplo",
	}
	for secret, want := range cases {
		_, err := Load(env(map[string]string{"MYSQL_USER": "u", "SEI_JWT_SECRET": secret}))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("secreto %q: se esperaba %q, se obtuvo %v", secret, want, err)
		}
	}
}

func TestLogValueHidesJWTSecret(t *testing.T) {
	cfg, err := Load(env(map[string]string{"MYSQL_USER": "u"}))
	if err != nil {
		t.Fatal(err)
	}
	if out := fmt.Sprint(cfg.LogValue().Resolve()); strings.Contains(out, testSecret) {
		t.Errorf("el log expone el secreto JWT: %s", out)
	}
}

func TestProductionRejectsWildcardCORS(t *testing.T) {
	_, err := Load(env(map[string]string{"MYSQL_USER": "u", "SEI_ENV": "production", "SEI_CORS_ORIGINS": "*"}))
	if err == nil || !strings.Contains(err.Error(), "SEI_CORS_ORIGINS") {
		t.Fatalf("se esperaba error de CORS en producción, se obtuvo %v", err)
	}
}

func TestLogValueHidesSecrets(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"MYSQL_USER": "sei_app", "MYSQL_PASSWORD": "SuperSecreta123",
		"MONGO_URI": "mongodb://admin:MongoSecreta@localhost:27017",
	}))
	if err != nil {
		t.Fatal(err)
	}
	out := fmt.Sprint(cfg.LogValue().Resolve())
	for _, secret := range []string{"SuperSecreta123", "MongoSecreta"} {
		if strings.Contains(out, secret) {
			t.Errorf("el log expone %q: %s", secret, out)
		}
	}
}

func TestRedactURI(t *testing.T) {
	cases := map[string]string{
		"mongodb://localhost:27017":        "mongodb://localhost:27017",
		"mongodb://user:secret@db:27017/x": "mongodb://user:xxxxx@db:27017/x",
		"mongodb://soloUsuario@db:27017":   "mongodb://soloUsuario@db:27017",
	}
	for in, want := range cases {
		if got := RedactURI(in); got != want {
			t.Errorf("RedactURI(%q) = %q, se esperaba %q", in, got, want)
		}
	}
}

func TestParseDotEnv(t *testing.T) {
	src := "\uFEFF# comentario\n" +
		"MYSQL_USER=sei_app\n" +
		"export MYSQL_PORT=40343\n" +
		"MYSQL_PASSWORD=\"con espacios # y numeral\"\n" +
		"MONGO_URI='mongodb://localhost:27017'\n" +
		"SEI_ENV=development # comentario final\n" +
		"\n" +
		"VACIA=\n"
	vars, err := parseDotEnv(bufio.NewScanner(strings.NewReader(src)))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"MYSQL_USER":     "sei_app",
		"MYSQL_PORT":     "40343",
		"MYSQL_PASSWORD": "con espacios # y numeral",
		"MONGO_URI":      "mongodb://localhost:27017",
		"SEI_ENV":        "development",
		"VACIA":          "",
	}
	for k, v := range want {
		if vars[k] != v {
			t.Errorf("%s = %q, se esperaba %q", k, vars[k], v)
		}
	}
}

func TestParseDotEnvInvalidLine(t *testing.T) {
	_, err := parseDotEnv(bufio.NewScanner(strings.NewReader("SIN_IGUAL\n")))
	if err == nil {
		t.Fatal("se esperaba error para una línea sin '='")
	}
}

func TestLoadDotEnvRespectsExistingVars(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("SEI_TEST_A=archivo\nSEI_TEST_B=archivo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SEI_TEST_A", "sistema")
	os.Unsetenv("SEI_TEST_B")
	t.Cleanup(func() { os.Unsetenv("SEI_TEST_B") })

	loaded, err := LoadDotEnv(path)
	if err != nil || !loaded {
		t.Fatalf("LoadDotEnv = %v, %v", loaded, err)
	}
	if got := os.Getenv("SEI_TEST_A"); got != "sistema" {
		t.Errorf("la variable del sistema debe tener prioridad, se obtuvo %q", got)
	}
	if got := os.Getenv("SEI_TEST_B"); got != "archivo" {
		t.Errorf("SEI_TEST_B = %q, se esperaba %q", got, "archivo")
	}
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	loaded, err := LoadDotEnv(filepath.Join(t.TempDir(), "no-existe.env"))
	if err != nil || loaded {
		t.Fatalf("un archivo inexistente no es error: loaded=%v err=%v", loaded, err)
	}
}

func TestMailConfig(t *testing.T) {
	cfg, err := Load(env(map[string]string{"MYSQL_USER": "u"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mail.Enabled() || cfg.Mail.FrontendURL != "http://localhost:5173" || cfg.Mail.ResetTTL != time.Hour {
		t.Errorf("valores por defecto del correo: %+v", cfg.Mail)
	}

	cfg, err = Load(env(map[string]string{"MYSQL_USER": "u", "SEI_SMTP_HOST": "smtp.utxj.edu.mx",
		"SEI_SMTP_FROM": "PEI <no-responder@utxj.edu.mx>", "SEI_SMTP_USER": "pei", "SEI_SMTP_PASSWORD": "SmtpSecreta1",
		"SEI_FRONTEND_URL": "https://pei.utxj.edu.mx/"}))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Mail.Enabled() || cfg.Mail.SMTPPort != 587 || cfg.Mail.FrontendURL != "https://pei.utxj.edu.mx" {
		t.Errorf("SMTP configurado: %+v", cfg.Mail)
	}
	if out := fmt.Sprint(cfg.LogValue().Resolve()); strings.Contains(out, "SmtpSecreta1") {
		t.Errorf("el log expone la contraseña SMTP: %s", out)
	}

	cases := []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{"SEI_SMTP_HOST": "smtp.x.mx"}, "SEI_SMTP_FROM"},
		{map[string]string{"SEI_SMTP_HOST": "smtp.x.mx", "SEI_SMTP_FROM": "a@x.mx", "SEI_SMTP_USER": "a"}, "SEI_SMTP_PASSWORD"},
		{map[string]string{"SEI_FRONTEND_URL": "localhost:5173"}, "SEI_FRONTEND_URL"},
		{map[string]string{"SEI_ENV": "production", "SEI_FRONTEND_URL": "http://pei.utxj.edu.mx"}, "SEI_FRONTEND_URL"},
		{map[string]string{"SEI_RESET_TTL": "5m"}, "SEI_RESET_TTL"},
	}
	for _, c := range cases {
		c.vars["MYSQL_USER"] = "u"
		if _, err := Load(env(c.vars)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: se esperaba error en %s, se obtuvo %v", c.vars, c.want, err)
		}
	}
}

func TestTLSConfig(t *testing.T) {
	dir := t.TempDir()
	cert, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	for _, f := range []string{cert, key} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	cfg, err := Load(env(map[string]string{"MYSQL_USER": "u"}))
	if err != nil || cfg.TLS.Enabled() || cfg.TLS.Secure() {
		t.Fatalf("por defecto HTTPS debe estar desactivado en desarrollo: %+v %v", cfg.TLS, err)
	}
	cfg, err = Load(env(map[string]string{"MYSQL_USER": "u", "SEI_TLS_CERT": cert, "SEI_TLS_KEY": key}))
	if err != nil || !cfg.TLS.Enabled() || !cfg.TLS.Secure() {
		t.Fatalf("HTTPS configurado: %+v %v", cfg.TLS, err)
	}
	if out := fmt.Sprint(cfg.LogValue().Resolve()); !strings.Contains(out, "TLS 1.2+") {
		t.Errorf("el log no indica HTTPS: %s", out)
	}
	cfg, err = Load(env(map[string]string{"MYSQL_USER": "u", "SEI_ENV": "production",
		"SEI_FRONTEND_URL": "https://pei.utxj.edu.mx", "SEI_TLS_PROXY": "true"}))
	if err != nil || cfg.TLS.Enabled() || !cfg.TLS.Secure() {
		t.Fatalf("producción detrás de proxy: %+v %v", cfg.TLS, err)
	}

	cases := []struct {
		vars map[string]string
		want string
	}{
		{map[string]string{"SEI_TLS_CERT": cert}, "SEI_TLS_CERT y SEI_TLS_KEY"},
		{map[string]string{"SEI_TLS_KEY": key}, "SEI_TLS_CERT y SEI_TLS_KEY"},
		{map[string]string{"SEI_TLS_CERT": cert, "SEI_TLS_KEY": filepath.Join(dir, "no.pem")}, "SEI_TLS_KEY"},
		{map[string]string{"SEI_TLS_CERT": dir, "SEI_TLS_KEY": key}, "SEI_TLS_CERT"},
		{map[string]string{"SEI_ENV": "production", "SEI_FRONTEND_URL": "https://pei.utxj.edu.mx"}, "se exige HTTPS"},
	}
	for _, c := range cases {
		c.vars["MYSQL_USER"] = "u"
		if _, err := Load(env(c.vars)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: se esperaba error con %q, se obtuvo %v", c.vars, c.want, err)
		}
	}
}

func TestLogFile(t *testing.T) {
	cfg, err := Load(env(map[string]string{"MYSQL_USER": "u"}))
	if err != nil || cfg.LogFile != "" {
		t.Fatalf("por defecto el log va solo a la consola: %q %v", cfg.LogFile, err)
	}
	cfg, err = Load(env(map[string]string{"MYSQL_USER": "u", "SEI_LOG_FILE": "logs/sei-api.log"}))
	if err != nil || cfg.LogFile != "logs/sei-api.log" {
		t.Fatalf("SEI_LOG_FILE: %q %v", cfg.LogFile, err)
	}
	if out := fmt.Sprint(cfg.LogValue().Resolve()); !strings.Contains(out, "logs/sei-api.log") {
		t.Errorf("el log de arranque no indica el archivo: %s", out)
	}
}
