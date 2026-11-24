package eventos

import (
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	mx, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		t.Skip("sin base de zonas horarias:", err)
	}
	// 03:00 UTC del 24 de noviembre = 21:00 del 23 en Ciudad de México.
	now := time.Date(2026, 11, 24, 3, 0, 0, 0, time.UTC)
	if got := Today(now, mx); got != "2026-11-23" {
		t.Fatalf("Today = %s, se esperaba 2026-11-23", got)
	}
	if got := Today(now, time.UTC); got != "2026-11-24" {
		t.Fatalf("Today UTC = %s", got)
	}
}

func TestVisibleState(t *testing.T) {
	cases := []struct{ estado, today, want string }{
		{EstEnCurso, "2026-11-30", VisProximo},
		{EstEnCurso, "2026-12-01", VisActivo},
		{EstEnCurso, "2026-12-05", VisActivo},
		{EstEnCurso, "2026-12-06", VisFinalizado},
		{EstConcluido, "2026-11-01", VisFinalizado},
		{EstBorrador, "2026-12-02", EstBorrador},
		{EstCancelado, "2026-12-02", EstCancelado},
	}
	for _, c := range cases {
		if got := VisibleState(c.estado, "2026-12-01", "2026-12-05", c.today); got != c.want {
			t.Errorf("VisibleState(%s, %s) = %s, se esperaba %s", c.estado, c.today, got, c.want)
		}
	}
}

func TestRegistrationOpen(t *testing.T) {
	cases := []struct {
		estado, today string
		want          bool
	}{
		{EstEnCurso, "2026-11-09", false},
		{EstEnCurso, "2026-11-10", true},
		{EstEnCurso, "2026-11-30", true},
		{EstEnCurso, "2026-12-01", false},
		{EstBorrador, "2026-11-20", false},
		{EstConcluido, "2026-11-20", false},
		{EstCancelado, "2026-11-20", false},
	}
	for _, c := range cases {
		if got := RegistrationOpen(c.estado, "2026-11-10", "2026-11-30", c.today); got != c.want {
			t.Errorf("RegistrationOpen(%s, %s) = %v", c.estado, c.today, got)
		}
	}
}

func TestCanTransition(t *testing.T) {
	ok := [][2]string{{EstBorrador, EstEnCurso}, {EstBorrador, EstCancelado}, {EstEnCurso, EstConcluido}, {EstEnCurso, EstCancelado}}
	bad := [][2]string{{EstEnCurso, EstBorrador}, {EstConcluido, EstEnCurso}, {EstCancelado, EstEnCurso}, {EstBorrador, EstConcluido}, {EstBorrador, EstBorrador}}
	for _, c := range ok {
		if !CanTransition(c[0], c[1]) {
			t.Errorf("%s → %s debería permitirse", c[0], c[1])
		}
	}
	for _, c := range bad {
		if CanTransition(c[0], c[1]) {
			t.Errorf("%s → %s no debería permitirse", c[0], c[1])
		}
	}
}
