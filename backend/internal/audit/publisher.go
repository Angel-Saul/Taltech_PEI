package audit

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Outbox es el origen de los eventos (tabla bitacora).
type Outbox interface {
	// Process toma hasta limit eventos pendientes, los bloquea y llama a handle.
	// Si handle termina bien, los marca publicados; si falla, suma un intento y
	// guarda el error. En ambos casos confirma la transacción. Devuelve cuántos
	// eventos se publicaron y el error de handle.
	Process(ctx context.Context, limit int, handle func(ctx context.Context, recs []Record) error) (int, error)
	// Page devuelve eventos con id > afterID (publicados o no), para reconstruir MongoDB.
	Page(ctx context.Context, afterID int64, limit int) ([]Record, error)
	// MarkPublished marca como publicados los ids indicados que aún no lo estén.
	MarkPublished(ctx context.Context, ids []int64) error
	// Pending cuenta los eventos sin publicar.
	Pending(ctx context.Context) (int64, error)
}

// Sink es el destino (colección audit_events).
type Sink interface {
	// Upsert inserta los documentos que no existan (por event_id). Debe ser idempotente.
	Upsert(ctx context.Context, docs []Doc) error
}

// PublisherOptions configura el publicador.
type PublisherOptions struct {
	Interval   time.Duration // espera entre ciclos cuando todo va bien (p. ej. 2 s)
	BatchSize  int           // eventos por lote (p. ej. 100)
	MaxBackoff time.Duration // espera máxima entre reintentos si MongoDB falla (p. ej. 5 min)
	OpTimeout  time.Duration // tiempo máximo por lote
}

// Publisher copia los eventos del outbox de MySQL a MongoDB en segundo plano.
type Publisher struct {
	outbox Outbox
	sink   Sink
	opts   PublisherOptions
	log    *slog.Logger
	now    func() time.Time

	mu          sync.Mutex
	published   int64
	lastSuccess time.Time
	lastError   string
	lastErrorAt time.Time
	failures    int
}

// NewPublisher crea el publicador.
func NewPublisher(o Outbox, s Sink, opts PublisherOptions, log *slog.Logger) *Publisher {
	if opts.Interval <= 0 {
		opts.Interval = 2 * time.Second
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 100
	}
	if opts.MaxBackoff < opts.Interval {
		opts.MaxBackoff = 5 * time.Minute
	}
	if opts.OpTimeout <= 0 {
		opts.OpTimeout = 15 * time.Second
	}
	return &Publisher{outbox: o, sink: s, opts: opts, log: log, now: time.Now}
}

// PublishOnce procesa un lote. Devuelve cuántos eventos publicó.
func (p *Publisher) PublishOnce(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, p.opts.OpTimeout)
	defer cancel()
	n, err := p.outbox.Process(ctx, p.opts.BatchSize, func(ctx context.Context, recs []Record) error {
		docs := make([]Doc, len(recs))
		for i, r := range recs {
			docs[i] = ToDoc(r)
		}
		return p.sink.Upsert(ctx, docs)
	})
	p.record(n, err)
	return n, err
}

// Drain publica lotes hasta vaciar el outbox o encontrar un error.
func (p *Publisher) Drain(ctx context.Context) (int, error) {
	total := 0
	for ctx.Err() == nil {
		n, err := p.PublishOnce(ctx)
		total += n
		if err != nil || n < p.opts.BatchSize {
			return total, err
		}
	}
	return total, ctx.Err()
}

// Run ejecuta el ciclo hasta que ctx se cancele. Si MongoDB falla, espera cada vez
// más (2 s, 4 s, 8 s... hasta MaxBackoff) para no saturar el log ni la red; al
// primer éxito vuelve al intervalo normal.
func (p *Publisher) Run(ctx context.Context) {
	p.log.Info("publicador de auditoría iniciado", "intervalo", p.opts.Interval, "lote", p.opts.BatchSize)
	timer := time.NewTimer(0) // primer ciclo inmediato: publica lo acumulado al arrancar
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			p.log.Info("publicador de auditoría detenido")
			return
		case <-timer.C:
		}
		n, err := p.Drain(ctx)
		if errors.Is(err, context.Canceled) {
			continue // ctx.Done se atiende en la siguiente vuelta
		}
		if n > 0 {
			p.log.Debug("auditoría publicada en MongoDB", "eventos", n)
		}
		timer.Reset(p.nextDelay(err))
	}
}

func (p *Publisher) nextDelay(err error) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		if p.failures > 0 {
			p.log.Info("MongoDB disponible de nuevo: se reanuda la publicación de auditoría",
				"fallos_previos", p.failures)
		}
		p.failures = 0
		return p.opts.Interval
	}
	p.failures++
	delay := p.opts.Interval
	for i := 1; i < p.failures && delay < p.opts.MaxBackoff; i++ {
		delay *= 2
	}
	if delay > p.opts.MaxBackoff {
		delay = p.opts.MaxBackoff
	}
	// Se registra el primer fallo y luego uno de cada 10 para no llenar el log.
	if p.failures == 1 || p.failures%10 == 0 {
		p.log.Warn("no se pudo publicar la auditoría en MongoDB; los eventos siguen seguros en MySQL",
			"fallos_seguidos", p.failures, "reintento_en", delay, "error", err)
	}
	return delay
}

func (p *Publisher) record(n int, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.published += int64(n)
	if err != nil {
		p.lastError = err.Error()
		p.lastErrorAt = p.now().UTC()
	} else {
		p.lastSuccess = p.now().UTC()
	}
}

// Stats devuelve el estado del publicador para /health.
func (p *Publisher) Stats() map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := map[string]any{"publicados_desde_arranque": p.published, "fallos_seguidos": p.failures}
	if !p.lastSuccess.IsZero() {
		s["ultima_publicacion"] = p.lastSuccess
	}
	if p.lastError != "" && p.failures > 0 {
		s["ultimo_error"] = p.lastError
		s["ultimo_error_en"] = p.lastErrorAt
	}
	return s
}

// Replay vuelve a enviar a MongoDB TODOS los eventos de bitacora (publicados o no).
// Sirve para reconstruir la colección si se perdió. Gracias al upsert por event_id
// no crea duplicados. Devuelve cuántos eventos recorrió.
func Replay(ctx context.Context, o Outbox, s Sink, batch int, progress func(done int)) (int, error) {
	var after int64
	total := 0
	for {
		recs, err := o.Page(ctx, after, batch)
		if err != nil {
			return total, err
		}
		if len(recs) == 0 {
			return total, nil
		}
		docs := make([]Doc, len(recs))
		ids := make([]int64, len(recs))
		for i, r := range recs {
			docs[i] = ToDoc(r)
			ids[i] = r.ID
		}
		if err := s.Upsert(ctx, docs); err != nil {
			return total, err
		}
		if err := o.MarkPublished(ctx, ids); err != nil {
			return total, err
		}
		total += len(recs)
		after = recs[len(recs)-1].ID
		if progress != nil {
			progress(total)
		}
	}
}
