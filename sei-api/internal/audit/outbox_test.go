package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

type captureExec struct {
	query string
	args  []any
}

func (c *captureExec) ExecContext(_ context.Context, q string, args ...any) (sql.Result, error) {
	c.query, c.args = q, args
	return nil, nil
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewUUID(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		id, err := NewUUID()
		if err != nil || !uuidRe.MatchString(id) || seen[id] {
			t.Fatalf("uuid inválido o repetido: %q %v", id, err)
		}
		seen[id] = true
	}
}

func TestInsert(t *testing.T) {
	var c captureExec
	id, err := Insert(context.Background(), &c, Event{
		Category: CatAutenticacion, Action: "login", Entity: "usuarios", EntityID: Int64(7),
		Actor: Actor{UserID: 7, Email: "a@pei.demo", Rol: "docente"},
		After: map[string]any{"estado": "ok"},
		Extra: map[string]any{"evento_id": 1},
		Meta:  Meta{RequestID: "r1", IP: "10.0.0.1", Method: "POST", Path: "/api/v1/auth/login"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.query, "INSERT INTO bitacora") || len(c.args) != 10 {
		t.Fatalf("consulta=%q args=%d", c.query, len(c.args))
	}
	if c.args[0] != id || c.args[1] != int64(7) || c.args[2] != CatAutenticacion || c.args[5] != "login" {
		t.Errorf("args = %v", c.args)
	}
	if c.args[6] != nil {
		t.Errorf("valores_anteriores debe ser NULL si no se indican: %v", c.args[6])
	}
	var ctxJSON map[string]any
	if err := json.Unmarshal([]byte(c.args[8].(string)), &ctxJSON); err != nil {
		t.Fatal(err)
	}
	if ctxJSON["actor"] == nil || ctxJSON["request"] == nil || ctxJSON["evento_id"] != float64(1) {
		t.Errorf("contexto = %v", ctxJSON)
	}
}

func TestInsertWithoutActor(t *testing.T) {
	var c captureExec
	if _, err := Insert(context.Background(), &c, Event{Category: CatAutenticacion, Action: "login_fallido", Entity: "usuarios"}); err != nil {
		t.Fatal(err)
	}
	if c.args[1] != nil || c.args[4] != nil {
		t.Errorf("usuario_id y entidad_id deben ser NULL: %v %v", c.args[1], c.args[4])
	}
}

func TestInsertRequiresFields(t *testing.T) {
	if _, err := Insert(context.Background(), &captureExec{}, Event{Action: "x"}); err == nil {
		t.Error("se esperaba error sin categoría ni entidad")
	}
}
