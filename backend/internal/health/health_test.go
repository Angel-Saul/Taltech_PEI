package health

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func okCheck(name string, critical bool) Check {
	return Check{Name: name, Critical: critical, Run: func(context.Context) (map[string]any, error) {
		return map[string]any{"x": 1}, nil
	}}
}

func failCheck(name string, critical bool) Check {
	return Check{Name: name, Critical: critical, Run: func(context.Context) (map[string]any, error) {
		return nil, errors.New("conexión rechazada en 127.0.0.1:40343")
	}}
}

func TestOverallStatus(t *testing.T) {
	cases := []struct {
		name   string
		checks []Check
		want   string
		code   int
	}{
		{"todo bien", []Check{okCheck("mysql", true), okCheck("mongodb", false)}, StatusOK, 200},
		{"falla no crítica", []Check{okCheck("mysql", true), failCheck("mongodb", false)}, StatusDegraded, 200},
		{"falla crítica", []Check{failCheck("mysql", true), okCheck("mongodb", false)}, StatusDown, 503},
		{"ambas fallan", []Check{failCheck("mysql", true), failCheck("mongodb", false)}, StatusDown, 503},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := New("test", "test", time.Second, false, c.checks...)
			rec := httptest.NewRecorder()
			s.Handler(discard).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

			if rec.Code != c.code {
				t.Errorf("HTTP %d, se esperaba %d", rec.Code, c.code)
			}
			var rep Report
			if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
				t.Fatal(err)
			}
			if rep.Status != c.want {
				t.Errorf("estado = %q, se esperaba %q", rep.Status, c.want)
			}
			if len(rep.Checks) != len(c.checks) {
				t.Errorf("se esperaban %d dependencias, hay %d", len(c.checks), len(rep.Checks))
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("/health no debe cachearse")
			}
		})
	}
}

func TestCheckTimeout(t *testing.T) {
	slow := Check{Name: "lenta", Critical: true, Run: func(ctx context.Context) (map[string]any, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(5 * time.Second):
			return nil, nil
		}
	}}
	s := New("test", "test", 50*time.Millisecond, false, slow)

	start := time.Now()
	rep := s.Run(context.Background())
	if time.Since(start) > time.Second {
		t.Fatalf("el timeout por comprobación no se respetó")
	}
	if rep.Checks["lenta"].Status != StatusDown {
		t.Errorf("una comprobación que excede el tiempo debe fallar")
	}
}

func TestPanicInCheckDoesNotCrash(t *testing.T) {
	bad := Check{Name: "rota", Critical: false, Run: func(context.Context) (map[string]any, error) {
		panic("boom")
	}}
	rep := New("test", "test", time.Second, false, bad, okCheck("mysql", true)).Run(context.Background())
	if rep.Status != StatusDegraded || rep.Checks["rota"].Status != StatusDown {
		t.Errorf("rep = %+v", rep)
	}
}

func TestHideErrorsInProduction(t *testing.T) {
	rep := New("test", "production", time.Second, true, failCheck("mysql", true)).Run(context.Background())
	if got := rep.Checks["mysql"].Error; got != "no disponible" {
		t.Errorf("en producción no se deben mostrar errores técnicos, se obtuvo %q", got)
	}
}

func TestChecksRunInParallel(t *testing.T) {
	sleepy := func(name string) Check {
		return Check{Name: name, Run: func(ctx context.Context) (map[string]any, error) {
			time.Sleep(150 * time.Millisecond)
			return nil, nil
		}}
	}
	s := New("test", "test", time.Second, false, sleepy("a"), sleepy("b"), sleepy("c"))
	start := time.Now()
	s.Run(context.Background())
	if d := time.Since(start); d > 400*time.Millisecond {
		t.Errorf("las comprobaciones no corren en paralelo: tardaron %s", d)
	}
}
