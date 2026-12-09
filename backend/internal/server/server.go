package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"sei-api/internal/config"
)

// New crea el *http.Server con los timeouts de la configuración.
func New(cfg config.Config, h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// LoadTLS carga el certificado y la llave de HTTPS y devuelve una configuración con
// TLS 1.2 como mínimo (TLS 1.0 y 1.1 están obsoletos, RFC 8996). En TLS 1.2 solo se
// permiten suites con intercambio de llaves efímero (secreto hacia adelante) y AEAD.
func LoadTLS(certFile, keyFile string) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("no se pudo cargar el certificado HTTPS (SEI_TLS_CERT / SEI_TLS_KEY): %w", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		CipherSuites: []uint16{ // solo aplica a TLS 1.2; las de TLS 1.3 ya son seguras
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256,
			tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256,
		},
	}, nil
}

// Run escucha hasta que ctx se cancela (Ctrl+C o señal de terminación) y luego
// apaga el servidor de forma controlada: deja de aceptar conexiones y espera a que
// terminen las peticiones en curso, como máximo shutdownTimeout.
//
// Devuelve error si no pudo escuchar (p. ej. puerto ocupado) o si el apagado excedió el tiempo.
func Run(ctx context.Context, srv *http.Server, shutdownTimeout time.Duration, log *slog.Logger) error {
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("no se pudo escuchar en %s (¿otro proceso usa el puerto?): %w", srv.Addr, err)
	}
	return Serve(ctx, srv, ln, shutdownTimeout, log)
}

// Serve atiende en un listener ya abierto (permite usar el puerto 0 en pruebas).
func Serve(ctx context.Context, srv *http.Server, ln net.Listener, shutdownTimeout time.Duration, log *slog.Logger) error {
	useTLS := srv.TLSConfig != nil && len(srv.TLSConfig.Certificates) > 0
	scheme := "http"
	if useTLS {
		scheme = "https"
	}
	log.Info("servidor escuchando", "direccion", ln.Addr().String(), "protocolo", scheme)

	serveErr := make(chan error, 1)
	go func() {
		var err error
		if useTLS {
			err = srv.ServeTLS(ln, "", "") // usa srv.TLSConfig.Certificates
		} else {
			err = srv.Serve(ln)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
		close(serveErr)
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("el servidor se detuvo: %w", err)
	case <-ctx.Done():
	}

	log.Info("apagando servidor: se esperan las peticiones en curso", "limite", shutdownTimeout)
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("apagado incompleto: %w", err)
	}
	log.Info("servidor HTTP detenido")
	return nil
}
