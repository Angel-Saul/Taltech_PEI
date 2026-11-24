package audit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"sync"
	"testing"
	"time"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// fakeOutbox imita la tabla bitacora.
type fakeOutbox struct {
	mu       sync.Mutex
	recs     []Record
	pub      map[int64]bool
	attempts map[int64]int
	lastErr  map[int64]string
}

func newFakeOutbox(n int) *fakeOutbox {
	o := &fakeOutbox{pub: map[int64]bool{}, attempts: map[int64]int{}, lastErr: map[int64]string{}}
	o.add(n)
	return o
}

func (o *fakeOutbox) add(n int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	start := int64(len(o.recs))
	for i := int64(1); i <= int64(n); i++ {
		id := start + i
		o.recs = append(o.recs, Record{ID: id, UUID: fmt.Sprintf("00000000-0000-4000-8000-%012d", id),
			Categoria: CatAutenticacion, Entidad: "usuarios", Accion: "login", CreadoEn: time.Unix(id, 0)})
	}
}

func (o *fakeOutbox) Process(ctx context.Context, limit int, handle func(context.Context, []Record) error) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var batch []Record
	for _, r := range o.recs {
		if !o.pub[r.ID] && len(batch) < limit {
			batch = append(batch, r)
		}
	}
	if len(batch) == 0 {
		return 0, nil
	}
	if err := handle(ctx, batch); err != nil {
		for _, r := range batch {
			o.attempts[r.ID]++
			o.lastErr[r.ID] = err.Error()
		}
		return 0, err
	}
	for _, r := range batch {
		o.pub[r.ID] = true
		delete(o.lastErr, r.ID)
	}
	return len(batch), nil
}

func (o *fakeOutbox) Page(_ context.Context, after int64, limit int) ([]Record, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []Record
	for _, r := range o.recs {
		if r.ID > after && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}

func (o *fakeOutbox) MarkPublished(_ context.Context, ids []int64) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, id := range ids {
		o.pub[id] = true
	}
	return nil
}

func (o *fakeOutbox) Pending(context.Context) (int64, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	var n int64
	for _, r := range o.recs {
		if !o.pub[r.ID] {
			n++
		}
	}
	return n, nil
}

// fakeSink imita audit_events con índice único por event_id.
type fakeSink struct {
	mu    sync.Mutex
	docs  map[string]Doc
	down  bool
	calls int
}

func newFakeSink() *fakeSink { return &fakeSink{docs: map[string]Doc{}} }

func (s *fakeSink) setDown(v bool) { s.mu.Lock(); s.down = v; s.mu.Unlock() }

func (s *fakeSink) Upsert(_ context.Context, docs []Doc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.down {
		return errors.New("server selection error: connection refused")
	}
	for _, d := range docs {
		if _, ok := s.docs[d.EventID]; !ok { // $setOnInsert
			s.docs[d.EventID] = d
		}
	}
	return nil
}

func (s *fakeSink) Find(_ context.Context, q Query) ([]Doc, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.down {
		return nil, 0, errors.New("mongo caído")
	}
	var out []Doc
	for _, d := range s.docs {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MySQLID > out[j].MySQLID })
	return out, int64(len(out)), nil
}

func (s *fakeSink) count() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.docs) }

func newPub(o Outbox, s Sink, batch int) *Publisher {
	return NewPublisher(o, s, PublisherOptions{Interval: 10 * time.Millisecond, BatchSize: batch, MaxBackoff: 80 * time.Millisecond}, quiet)
}

func TestPublishOnceAndDrain(t *testing.T) {
	o, s := newFakeOutbox(250), newFakeSink()
	p := newPub(o, s, 100)

	n, err := p.PublishOnce(context.Background())
	if err != nil || n != 100 {
		t.Fatalf("PublishOnce = %d, %v", n, err)
	}
	n, err = p.Drain(context.Background())
	if err != nil || n != 150 {
		t.Fatalf("Drain = %d, %v", n, err)
	}
	if pend, _ := o.Pending(context.Background()); pend != 0 || s.count() != 250 {
		t.Errorf("pendientes=%d en_mongo=%d", pend, s.count())
	}
	if st := p.Stats(); st["publicados_desde_arranque"] != int64(250) {
		t.Errorf("stats = %v", st)
	}
}

func TestMongoDownKeepsEventsAndRecovers(t *testing.T) {
	o, s := newFakeOutbox(5), newFakeSink()
	p := newPub(o, s, 100)
	s.setDown(true)

	if _, err := p.PublishOnce(context.Background()); err == nil {
		t.Fatal("con MongoDB caído debe fallar")
	}
	if pend, _ := o.Pending(context.Background()); pend != 5 {
		t.Errorf("los eventos deben seguir pendientes en MySQL: %d", pend)
	}
	if o.attempts[1] != 1 || o.lastErr[1] == "" {
		t.Errorf("debe registrarse el intento fallido: intentos=%d error=%q", o.attempts[1], o.lastErr[1])
	}

	s.setDown(false)
	if n, err := p.Drain(context.Background()); err != nil || n != 5 {
		t.Fatalf("al volver MongoDB debe publicar todo: %d %v", n, err)
	}
	if o.lastErr[1] != "" {
		t.Error("el error debe limpiarse tras publicar")
	}
}

func TestUpsertIsIdempotent(t *testing.T) {
	o, s := newFakeOutbox(3), newFakeSink()
	_, _ = newPub(o, s, 100).Drain(context.Background())

	// Reenviar los mismos eventos (p. ej. si MySQL no alcanzó a marcarlos) no duplica.
	n, err := Replay(context.Background(), o, s, 2, nil)
	if err != nil || n != 3 {
		t.Fatalf("Replay = %d, %v", n, err)
	}
	if s.count() != 3 {
		t.Errorf("hay %d documentos, se esperaban 3 (sin duplicados)", s.count())
	}
}

func TestReplayRebuildsLostCollection(t *testing.T) {
	o, s := newFakeOutbox(7), newFakeSink()
	_, _ = newPub(o, s, 100).Drain(context.Background())

	lost := newFakeSink() // la colección se perdió
	var progress []int
	n, err := Replay(context.Background(), o, lost, 3, func(done int) { progress = append(progress, done) })
	if err != nil || n != 7 || lost.count() != 7 {
		t.Fatalf("Replay = %d, %v, docs=%d", n, err, lost.count())
	}
	if fmt.Sprint(progress) != "[3 6 7]" {
		t.Errorf("progreso = %v", progress)
	}
}

func TestBackoffGrowsAndResets(t *testing.T) {
	p := newPub(newFakeOutbox(0), newFakeSink(), 10)
	boom := errors.New("caído")
	var got []time.Duration
	for i := 0; i < 6; i++ {
		got = append(got, p.nextDelay(boom))
	}
	want := []time.Duration{10, 20, 40, 80, 80, 80}
	for i := range want {
		if got[i] != want[i]*time.Millisecond {
			t.Fatalf("esperas = %v, se esperaba %v ms", got, want)
		}
	}
	if d := p.nextDelay(nil); d != 10*time.Millisecond {
		t.Errorf("tras un éxito debe volver al intervalo normal: %v", d)
	}
}

func TestRunPublishesInBackgroundAndStops(t *testing.T) {
	o, s := newFakeOutbox(4), newFakeSink()
	p := newPub(o, s, 100)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()

	waitFor(t, func() bool { return s.count() == 4 })
	o.add(2) // llegan eventos nuevos mientras corre
	waitFor(t, func() bool { return s.count() == 6 })

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run no se detuvo al cancelar el contexto")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("la condición no se cumplió a tiempo")
}

func TestQueryFallsBackToMySQL(t *testing.T) {
	o, mongo := newFakeOutbox(3), newFakeSink()
	_, _ = newPub(o, mongo, 100).Drain(context.Background())
	o.add(2) // dos aún sin publicar
	mysql := &fakeReader{docs: []Doc{{EventID: "desde-mysql"}}}
	svc := NewQueryService(mongo, mysql, o, quiet)

	res, err := svc.Find(context.Background(), Query{Page: 1, Limit: 50})
	if err != nil || res.Fuente != "mongodb" || res.Total != 3 {
		t.Fatalf("con MongoDB: %+v %v", res, err)
	}
	if res.PendientesDePublicar == nil || *res.PendientesDePublicar != 2 {
		t.Errorf("debe avisar de los eventos pendientes: %+v", res.PendientesDePublicar)
	}

	mongo.setDown(true)
	res, err = svc.Find(context.Background(), Query{Page: 1, Limit: 50})
	if err != nil || res.Fuente != "mysql" || res.Items[0].EventID != "desde-mysql" || res.Aviso == "" {
		t.Fatalf("sin MongoDB debe responder MySQL: %+v %v", res, err)
	}

	// Sin MongoDB configurado también funciona, y una lista vacía es [] y no null.
	res, _ = NewQueryService(nil, &fakeReader{}, o, quiet).Find(context.Background(), Query{Page: 1, Limit: 50})
	if res.Fuente != "mysql" || res.Items == nil {
		t.Errorf("res = %+v", res)
	}
}

type fakeReader struct{ docs []Doc }

func (f *fakeReader) Find(context.Context, Query) ([]Doc, int64, error) {
	return f.docs, int64(len(f.docs)), nil
}
