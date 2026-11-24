package server

import (
	"context"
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
	log.Info("servidor escuchando", "direccion", ln.Addr().String())

	serveErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
