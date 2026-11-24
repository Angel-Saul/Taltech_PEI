// Package mail envía correos del sistema (recuperación de contraseña).
//
// SMTPSender usa solo la biblioteca estándar (net/smtp): STARTTLS en el puerto 587 y TLS
// directo en el 465. LogSender no envía nada: escribe el mensaje en el log y sirve solo
// en desarrollo, cuando no hay servidor de correo configurado.
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Message es un correo de texto plano.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender envía correos.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// SMTPConfig son los datos del servidor de correo.
type SMTPConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string // "PEI <no-responder@utxj.edu.mx>" o solo la dirección
	Timeout  time.Duration
}

// SMTPSender envía por SMTP.
type SMTPSender struct{ cfg SMTPConfig }

// NewSMTP crea el remitente SMTP.
func NewSMTP(cfg SMTPConfig) *SMTPSender {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	return &SMTPSender{cfg: cfg}
}

// ErrInvalidHeader se devuelve si un encabezado trae saltos de línea (inyección de encabezados).
var ErrInvalidHeader = errors.New("mail: encabezado con saltos de línea")

func clean(s string) (string, error) {
	if strings.ContainsAny(s, "\r\n") {
		return "", ErrInvalidHeader
	}
	return s, nil
}

// Build arma el mensaje RFC 5322 (UTF-8, texto plano). Se exporta para probarlo.
func Build(from, to, subject, body string, now time.Time) ([]byte, error) {
	for _, h := range []string{from, to, subject} {
		if _, err := clean(h); err != nil {
			return nil, err
		}
	}
	idb := make([]byte, 12)
	if _, err := rand.Read(idb); err != nil {
		return nil, err
	}
	domain := "localhost"
	if a, err := mail.ParseAddress(from); err == nil {
		if i := strings.LastIndex(a.Address, "@"); i >= 0 {
			domain = a.Address[i+1:]
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&b, "Date: %s\r\n", now.Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(idb), domain)
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	// Líneas con CRLF y sin un "." solo al inicio (lo hace net/smtp con DotWriter).
	b.WriteString(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n"))
	if !strings.HasSuffix(body, "\n") {
		b.WriteString("\r\n")
	}
	return []byte(b.String()), nil
}

// Send entrega el mensaje. El contexto limita la espera total.
func (s *SMTPSender) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(s.cfg.From)
	if err != nil {
		return fmt.Errorf("mail: remitente inválido: %w", err)
	}
	to, err := mail.ParseAddress(m.To)
	if err != nil {
		return fmt.Errorf("mail: destinatario inválido: %w", err)
	}
	msg, err := Build(s.cfg.From, to.Address, m.Subject, m.Body, time.Now())
	if err != nil {
		return err
	}

	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	dialer := &net.Dialer{Timeout: s.cfg.Timeout}
	deadline := time.Now().Add(s.cfg.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	tlsCfg := &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	if s.cfg.Port == 465 {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("mail: conectar a %s: %w", addr, err)
	}
	_ = conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("mail: saludo SMTP: %w", err)
	}
	defer c.Close()
	if s.cfg.Port != 465 {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("mail: STARTTLS: %w", err)
			}
		} else if s.cfg.User != "" {
			return errors.New("mail: el servidor no ofrece STARTTLS; no se envían credenciales sin cifrar")
		}
	}
	if s.cfg.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("mail: autenticación: %w", err)
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return fmt.Errorf("mail: MAIL FROM: %w", err)
	}
	if err := c.Rcpt(to.Address); err != nil {
		return fmt.Errorf("mail: RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: DATA: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("mail: escribir mensaje: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: cerrar mensaje: %w", err)
	}
	return c.Quit()
}

// LogSender escribe el correo en el log en lugar de enviarlo (solo desarrollo).
type LogSender struct{ Log *slog.Logger }

// Send registra el mensaje completo, incluido el enlace.
func (l LogSender) Send(_ context.Context, m Message) error {
	l.Log.Warn("correo NO enviado (SEI_SMTP_HOST vacío, modo desarrollo); contenido:",
		"para", m.To, "asunto", m.Subject, "cuerpo", m.Body)
	return nil
}
