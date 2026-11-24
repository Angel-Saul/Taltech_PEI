package proyectos

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sei-api/internal/apperr"
)

var pngHeader = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func TestStorageSaveOpenRemove(t *testing.T) {
	s := Storage{Root: t.TempDir(), MaxBytes: 1 << 20}
	data := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), 2000)...)
	saved, err := s.Save(7, "informe.pdf", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if saved.Mime != "application/pdf" || saved.Size != int64(len(data)) || len(saved.SHA256) != 64 {
		t.Fatalf("resultado inesperado: %+v", saved)
	}
	if !strings.HasPrefix(saved.RelPath, "proyectos/7/") || !strings.HasSuffix(saved.RelPath, ".pdf") {
		t.Fatalf("ruta inesperada: %s", saved.RelPath)
	}
	f, err := s.Open(saved.RelPath)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	// sin temporales sobrantes
	entries, _ := os.ReadDir(filepath.Join(s.Root, "proyectos", "7"))
	if len(entries) != 1 {
		t.Fatalf("se esperaba 1 archivo, hay %d", len(entries))
	}
	if err := s.Remove(saved.RelPath); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(saved.RelPath); err != nil {
		t.Fatal("borrar dos veces no debe fallar:", err)
	}
}

func TestStorageRejectsTypes(t *testing.T) {
	s := Storage{Root: t.TempDir(), MaxBytes: 1 << 20}
	for name, data := range map[string][]byte{
		"script.html": []byte("<html><script>alert(1)</script></html>"),
		"a.exe":       append([]byte("MZ\x90\x00"), make([]byte, 100)...),
		"datos.zip":   append([]byte("PK\x03\x04"), make([]byte, 100)...), // ZIP sin extensión Office
		"vacio.pdf":   {},
	} {
		_, err := s.Save(1, name, bytes.NewReader(data))
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Status != http.StatusUnprocessableEntity && ae.Status != http.StatusBadRequest {
			t.Errorf("%s: se esperaba error de validación, se obtuvo %v", name, err)
		}
	}
	// ZIP con extensión .docx sí se acepta como Word
	saved, err := s.Save(1, "reporte.docx", bytes.NewReader(append([]byte("PK\x03\x04"), make([]byte, 100)...)))
	if err != nil || !strings.HasSuffix(saved.RelPath, ".docx") {
		t.Fatalf("docx: %v %+v", err, saved)
	}
	if _, err := s.Save(1, "foto.png", bytes.NewReader(append(pngHeader, make([]byte, 50)...))); err != nil {
		t.Fatalf("png: %v", err)
	}
}

func TestStorageSizeLimit(t *testing.T) {
	s := Storage{Root: t.TempDir(), MaxBytes: 1024}
	data := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), 2000)...)
	_, err := s.Save(3, "grande.pdf", bytes.NewReader(data))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("se esperaba 413, se obtuvo %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(s.Root, "proyectos", "3"))
	if len(entries) != 0 {
		t.Fatalf("no deben quedar archivos a medias: %d", len(entries))
	}
	// exactamente el límite sí se acepta
	exact := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("x"), 1024-9)...)
	if _, err := s.Save(3, "justo.pdf", bytes.NewReader(exact)); err != nil {
		t.Fatalf("tamaño exacto: %v", err)
	}
}

func TestStoragePathTraversal(t *testing.T) {
	root := t.TempDir()
	secret := filepath.Join(filepath.Dir(root), "secreto.txt")
	os.WriteFile(secret, []byte("x"), 0o600)
	defer os.Remove(secret)
	s := Storage{Root: root, MaxBytes: 1 << 20}
	for _, rel := range []string{"../secreto.txt", "/etc/passwd", "proyectos/../../secreto.txt", `..\secreto.txt`, "", "proyectos//1/a.pdf", "./a.pdf"} {
		if f, err := s.Open(rel); err == nil {
			f.Close()
			t.Errorf("Open(%q) debió rechazarse", rel)
		}
		if err := s.Remove(rel); err == nil && rel != "" {
			// Remove de ruta inválida también debe fallar
			t.Errorf("Remove(%q) debió rechazarse", rel)
		}
	}
	if _, err := os.Stat(secret); err != nil {
		t.Fatal("el archivo fuera de la carpeta fue borrado")
	}
}

func TestCleanFileName(t *testing.T) {
	cases := map[string]string{
		"informe.pdf":              "informe.pdf",
		`C:\Users\a\Desktop\x.pdf`: "x.pdf",
		"../../etc/passwd":         "passwd",
		"a\x00b<>.pdf":             "ab.pdf",
		"":                         "archivo",
		"   ":                      "archivo",
		strings.Repeat("ñ", 300):   strings.Repeat("ñ", 255),
	}
	for in, want := range cases {
		if got := CleanFileName(in); got != want {
			t.Errorf("CleanFileName(%q) = %q, se esperaba %q", in, got, want)
		}
	}
}

func TestInlineType(t *testing.T) {
	for m, want := range map[string]bool{"application/pdf": true, "image/png": true, "video/mp4": true,
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": false} {
		if InlineType(m) != want {
			t.Errorf("InlineType(%s) != %v", m, want)
		}
	}
}
