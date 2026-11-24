package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// LoadDotEnv lee un archivo .env (KEY=VALUE por línea) y define en el proceso
// las variables que todavía no existan. Las variables ya definidas en el sistema
// tienen prioridad, de modo que en producción se pueden pasar por el entorno.
//
// Si el archivo no existe no es un error: devuelve (false, nil).
func LoadDotEnv(path string) (bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("abrir %s: %w", path, err)
	}
	defer f.Close()

	vars, err := parseDotEnv(bufio.NewScanner(f))
	if err != nil {
		return true, fmt.Errorf("leer %s: %w", path, err)
	}
	for k, v := range vars {
		if _, exists := os.LookupEnv(k); exists {
			continue
		}
		if err := os.Setenv(k, v); err != nil {
			return true, fmt.Errorf("definir %s: %w", k, err)
		}
	}
	return true, nil
}

func parseDotEnv(sc *bufio.Scanner) (map[string]string, error) {
	vars := make(map[string]string)
	line := 0
	for sc.Scan() {
		line++
		raw := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\uFEFF"))
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		raw = strings.TrimPrefix(raw, "export ")
		key, value, ok := strings.Cut(raw, "=")
		if !ok {
			return nil, fmt.Errorf("línea %d: se esperaba CLAVE=VALOR", line)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("línea %d: clave vacía", line)
		}
		value = strings.TrimSpace(value)
		switch {
		case len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"':
			value = strings.NewReplacer(`\n`, "\n", `\"`, `"`, `\\`, `\`).Replace(value[1 : len(value)-1])
		case len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'':
			value = value[1 : len(value)-1]
		default:
			// Comentario al final de la línea: VALOR # comentario
			if i := strings.Index(value, " #"); i >= 0 {
				value = strings.TrimSpace(value[:i])
			}
		}
		vars[key] = value
	}
	return vars, sc.Err()
}
