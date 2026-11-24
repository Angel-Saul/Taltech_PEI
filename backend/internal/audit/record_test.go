package audit

import (
	"testing"
	"time"
)

func i64(v int64) *int64 { return &v }

func TestToDocFull(t *testing.T) {
	r := Record{
		ID: 9, UUID: "8f1c2e4a-0000-4000-8000-000000000009", UsuarioID: i64(3),
		Categoria: CatEvaluacion, Entidad: "evaluaciones", EntidadID: i64(42), Accion: "completar",
		Antes:    []byte(`{"estado":"en_proceso"}`),
		Despues:  []byte(`{"estado":"completada","puntaje_obtenido":88.75}`),
		Contexto: []byte(`{"actor":{"usuario_id":3,"email":"evaluador1@pei.demo","rol":"docente"},"request":{"request_id":"r1","ip":"10.0.0.5","metodo":"POST"},"evento_id":1,"proyecto_id":7}`),
		IP:       "10.0.0.5",
		CreadoEn: time.Date(2026, 12, 2, 16, 41, 7, 0, time.UTC),
	}
	d := ToDoc(r)

	if d.EventID != r.UUID || d.MySQLID != 9 || d.Categoria != CatEvaluacion || d.Accion != "completar" {
		t.Errorf("campos base: %+v", d)
	}
	if d.Actor == nil || *d.Actor.UsuarioID != 3 || d.Actor.Email != "evaluador1@pei.demo" || d.Actor.Rol != "docente" {
		t.Errorf("actor: %+v", d.Actor)
	}
	if d.Entidad.Tipo != "evaluaciones" || *d.Entidad.ID != 42 {
		t.Errorf("entidad: %+v", d.Entidad)
	}
	// Los IDs deben ser int64 (long en MongoDB), no float64: lo exige el validador y los filtros.
	if v, ok := d.Contexto["evento_id"].(int64); !ok || v != 1 {
		t.Errorf("contexto.evento_id = %#v, se esperaba int64(1)", d.Contexto["evento_id"])
	}
	if _, has := d.Contexto["actor"]; has {
		t.Error("actor no debe repetirse dentro de contexto")
	}
	if d.Request["request_id"] != "r1" || d.Request["ip"] != "10.0.0.5" {
		t.Errorf("request: %v", d.Request)
	}
	despues := d.Cambios.Despues.(map[string]any)
	if despues["puntaje_obtenido"] != 88.75 || despues["estado"] != "completada" {
		t.Errorf("cambios: %+v", d.Cambios)
	}
	if !d.OcurridoEn.Equal(r.CreadoEn) || d.OcurridoEn.Location() != time.UTC {
		t.Errorf("ocurrido_en: %v", d.OcurridoEn)
	}
}

// La fila de pei_datos_demo.sql se creó antes de la migración: sin contexto.
func TestToDocLegacyRow(t *testing.T) {
	d := ToDoc(Record{
		ID: 1, UUID: "u", UsuarioID: i64(2), Categoria: "general", Entidad: "proyectos", EntidadID: i64(1),
		Accion: "cambiar_estado", Antes: []byte(`{"estatus":"registrado"}`), Despues: []byte(`{"estatus":"evaluado"}`),
	})
	if d.Actor == nil || *d.Actor.UsuarioID != 2 || d.Contexto != nil || d.Request != nil {
		t.Errorf("doc = %+v", d)
	}
	if d.Cambios == nil {
		t.Error("deben conservarse los cambios")
	}
}

func TestToDocNeverFails(t *testing.T) {
	d := ToDoc(Record{ID: 2, UUID: "u", Categoria: "general", Entidad: "x", Accion: "y",
		Contexto: []byte(`{esto no es json`), Despues: []byte(`[1, 2.5, "a"]`)})
	if d.Contexto["_raw"] != "{esto no es json" {
		t.Errorf("un JSON dañado debe conservarse como texto: %v", d.Contexto)
	}
	arr := d.Cambios.Despues.([]any)
	if arr[0] != int64(1) || arr[1] != 2.5 {
		t.Errorf("arreglo: %#v", arr)
	}
	if d.Actor != nil {
		t.Error("sin usuario no hay actor")
	}
}
