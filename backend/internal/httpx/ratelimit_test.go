package httpx

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	l := NewRateLimiter(3)
	l.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("10.0.0.1"); !ok {
			t.Fatalf("petición %d debió permitirse", i+1)
		}
	}
	ok, retry := l.Allow("10.0.0.1")
	if ok || retry < 1 || retry > 60 {
		t.Errorf("4.ª petición: ok=%v retry=%d", ok, retry)
	}
	if ok, _ := l.Allow("10.0.0.2"); !ok {
		t.Error("otra IP no debe verse afectada")
	}

	now = now.Add(61 * time.Second)
	if ok, _ := l.Allow("10.0.0.1"); !ok {
		t.Error("tras la ventana debe permitirse de nuevo")
	}
	if len(l.buckets) != 1 {
		t.Errorf("las entradas viejas deben limpiarse: %d", len(l.buckets))
	}
}
