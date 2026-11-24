package proyectos

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"sei-api/internal/apperr"
)

// Storage guarda las evidencias en una carpeta local (prototipo, RNF-C-04).
// En la base solo se guarda la ruta relativa: así la carpeta puede moverse.
type Storage struct {
	Root     string
	MaxBytes int64
}

// allowedTypes: tipo detectado por contenido → extensión que se usa al guardar.
// El tipo se detecta leyendo el archivo, no confiando en la extensión ni en lo que diga el navegador.
var allowedTypes = map[string]string{
	"application/pdf": ".pdf",
	"image/png":       ".png",
	"image/jpeg":      ".jpg",
	"image/webp":      ".webp",
	"video/mp4":       ".mp4",
}

// Los documentos de Office son ZIP por dentro: se aceptan solo con estas extensiones.
var officeTypes = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// AllowedDescription describe los tipos permitidos para los mensajes de error.
const AllowedDescription = "PDF, PNG, JPG, WEBP, MP4, DOCX, PPTX o XLSX"

// Saved es el resultado de guardar un archivo.
type Saved struct {
	RelPath string
	Mime    string
	Size    int64
	SHA256  string
}

// Save guarda el contenido de r para el proyecto indicado. Valida tamaño y tipo mientras
// lee; si algo falla, no deja archivos a medias.
func (s Storage) Save(projectID int64, originalName string, r io.Reader) (*Saved, error) {
	dir := filepath.Join(s.Root, "proyectos", fmt.Sprint(projectID))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("crear carpeta de evidencias: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".subida-*")
	if err != nil {
		return nil, fmt.Errorf("crear archivo temporal: %w", err)
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()

	// Primeros 512 bytes para detectar el tipo
	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("leer archivo: %w", err)
	}
	head = head[:n]
	if n == 0 {
		return nil, apperr.Validation("El archivo está vacío.").WithDetails(map[string]string{"archivo": "El archivo está vacío."})
	}
	mime, ext, okType := detectType(head, originalName)
	if !okType {
		return nil, apperr.Validation("Tipo de archivo no permitido.").
			WithDetails(map[string]string{"archivo": "Solo se aceptan archivos " + AllowedDescription + "."})
	}

	h := sha256.New()
	limited := io.LimitReader(io.MultiReader(bytes.NewReader(head), r), s.MaxBytes+1)
	size, err := io.Copy(io.MultiWriter(tmp, h), limited)
	if err != nil {
		return nil, fmt.Errorf("guardar archivo: %w", err)
	}
	if size > s.MaxBytes {
		return nil, &apperr.Error{Status: http.StatusRequestEntityTooLarge, Code: apperr.CodeTooLarge,
			Message: fmt.Sprintf("El archivo supera el máximo de %d MB.", s.MaxBytes>>20)}
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("cerrar archivo: %w", err)
	}

	name, err := randomName()
	if err != nil {
		return nil, err
	}
	rel := path.Join("proyectos", fmt.Sprint(projectID), name+ext)
	if err := os.Rename(tmpName, filepath.Join(s.Root, filepath.FromSlash(rel))); err != nil {
		return nil, fmt.Errorf("mover archivo: %w", err)
	}
	ok = true
	return &Saved{RelPath: rel, Mime: mime, Size: size, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// Open abre un archivo guardado. Rechaza rutas absolutas o con "..": aunque la ruta
// viene de la base, nunca se sale de la carpeta de evidencias.
func (s Storage) Open(rel string) (*os.File, error) {
	full, err := s.resolve(rel)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil, apperr.NotFound("El archivo de la evidencia no está disponible en el servidor.")
	}
	return f, err
}

// Remove borra un archivo guardado (si no existe, no es error).
func (s Storage) Remove(rel string) error {
	full, err := s.resolve(rel)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s Storage) resolve(rel string) (string, error) {
	clean := path.Clean("/" + strings.ReplaceAll(rel, `\`, "/"))[1:]
	if rel == "" || path.IsAbs(rel) || strings.Contains(rel, "..") || clean != rel {
		return "", apperr.NotFound("El archivo de la evidencia no está disponible en el servidor.")
	}
	root, err := filepath.Abs(s.Root)
	if err != nil {
		return "", err
	}
	full := filepath.Join(root, filepath.FromSlash(clean))
	if r, err := filepath.Rel(root, full); err != nil || strings.HasPrefix(r, "..") {
		return "", apperr.NotFound("El archivo de la evidencia no está disponible en el servidor.")
	}
	return full, nil
}

func detectType(head []byte, name string) (mime, ext string, ok bool) {
	detected := http.DetectContentType(head)
	if i := strings.IndexByte(detected, ';'); i >= 0 {
		detected = detected[:i]
	}
	if e, found := allowedTypes[detected]; found {
		return detected, e, true
	}
	if detected == "application/zip" {
		e := strings.ToLower(filepath.Ext(name))
		if m, found := officeTypes[e]; found {
			return m, e, true
		}
	}
	return "", "", false
}

// CleanFileName deja solo el nombre base, sin caracteres de control, de hasta 255 caracteres.
func CleanFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." {
		name = "archivo"
	}
	for utf8.RuneCountInString(name) > 255 {
		r := []rune(name)
		name = string(r[:255])
	}
	return name
}

func randomName() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// InlineType indica si el navegador puede mostrar el archivo en lugar de descargarlo.
func InlineType(mime string) bool {
	return mime == "application/pdf" || strings.HasPrefix(mime, "image/") || mime == "video/mp4"
}
