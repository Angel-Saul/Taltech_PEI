package mail

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBuild(t *testing.T) {
	now := time.Date(2026, 11, 23, 20, 0, 0, 0, time.UTC)
	msg, err := Build("PEI <no-responder@utxj.edu.mx>", "ana@utxj.edu.mx", "Recupera tu contraseña", "Hola\nAbre este enlace.", now)
	if err != nil {
		t.Fatal(err)
	}
	s := string(msg)
	for _, want := range []string{
		"From: PEI <no-responder@utxj.edu.mx>\r\n",
		"To: ana@utxj.edu.mx\r\n",
		"Subject: =?utf-8?q?Recupera_tu_contrase=C3=B1a?=\r\n",
		"Content-Type: text/plain; charset=UTF-8\r\n",
		"@utxj.edu.mx>\r\n",
		"\r\n\r\nHola\r\nAbre este enlace.\r\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %q en:\n%s", want, s)
		}
	}
	if strings.Contains(strings.ReplaceAll(s, "\r\n", ""), "\n") {
		t.Error("hay saltos de línea sin CR")
	}
}

func TestBuildRejectsHeaderInjection(t *testing.T) {
	for _, c := range [][3]string{
		{"a@b.c", "x@y.z\r\nBcc: espia@mal.com", "Asunto"},
		{"a@b.c", "x@y.z", "Asunto\nBcc: espia@mal.com"},
	} {
		if _, err := Build(c[0], c[1], c[2], "cuerpo", time.Now()); !errors.Is(err, ErrInvalidHeader) {
			t.Errorf("inyección aceptada: %q / %q (%v)", c[1], c[2], err)
		}
	}
}
