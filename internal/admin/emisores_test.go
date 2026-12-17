package admin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

func fieldPaths(err error) []string {
	var out []string
	for _, f := range apperr.As(err).Fields {
		out = append(out, f.Path)
	}
	return out
}

func TestCreateEmisor(t *testing.T) {
	f := newFixture()
	v := f.seedEmisor()
	if v.Persona != "moral" || v.Version != 1 || !v.Active || v.Certificados == nil {
		t.Errorf("%+v", v.Emisor)
	}
	c := v.Completitud
	if c[emisor.Ingreso].Completo || !slices.Equal(c[emisor.Ingreso].Motivos, []string{emisor.MotivoSinCSD}) {
		t.Errorf("sin CSD: %+v", c[emisor.Ingreso])
	}
	if !slices.Contains(c[emisor.Egreso].Motivos, emisor.MotivoSinSerie) {
		t.Errorf("egreso sin serie: %+v", c[emisor.Egreso])
	}
	rec := f.audit.Last()
	if rec.Action != "emisor.create" || rec.Resource != "emisor/EKU9003173C9" || rec.Actor != actor.ARN ||
		rec.CorrelationID != "c-1" || rec.Before != nil || rec.After == nil {
		t.Errorf("auditoría: %+v", rec)
	}
	_, err := f.CreateEmisor(ctx, actor, CreateEmisorInput{RFC: "eku9003173c9", Nombre: "X", CodigoPostal: "42501"})
	if e := apperr.As(err); e.Type != apperr.Conflict || e.Code != "already_exists" {
		t.Errorf("duplicado (RFC normalizado): %+v", e)
	}
}

func TestCreateEmisorValidation(t *testing.T) {
	f := newFixture()
	_, err := f.CreateEmisor(ctx, actor, CreateEmisorInput{RFC: "NO-ES-RFC"})
	if !slices.Equal(fieldPaths(err), []string{"rfc"}) {
		t.Errorf("rfc: %v", err)
	}
	// Persona física con régimen de moral, CP inexistente, serie inválida y nombre vacío.
	_, err = f.CreateEmisor(ctx, actor, CreateEmisorInput{
		RFC: "XIQB891116QE4", Nombre: " ", RegimenFiscal: ptr("601"), CodigoPostal: "99999",
		Series: emisor.Series{Ingreso: ptr("F-1")}, RegistroPatronal: ptr(""),
	})
	want := []string{"nombre", "regimen_fiscal", "codigo_postal", "series.ingreso", "registro_patronal"}
	if got := fieldPaths(err); !slices.Equal(got, want) {
		t.Errorf("campos: %v", got)
	}
	_, err = f.CreateEmisor(ctx, actor, CreateEmisorInput{RFC: "XIQB891116QE4", Nombre: "A", RegimenFiscal: ptr("999"), CodigoPostal: "123"})
	if got := fieldPaths(err); !slices.Equal(got, []string{"regimen_fiscal", "codigo_postal"}) {
		t.Errorf("régimen inexistente y CP corto: %v", got)
	}
	if len(f.audit.Records) != 0 {
		t.Error("un rechazo de validación no crea recurso ni auditoría de cambio")
	}
	f.cat.Err = errors.New("db")
	_, err = f.CreateEmisor(ctx, actor, CreateEmisorInput{RFC: "XIQB891116QE4", Nombre: "A", RegimenFiscal: ptr("612"), CodigoPostal: "42501"})
	if apperr.As(err).Code != "catalog_unavailable" {
		t.Errorf("catálogo caído: %v", err)
	}
	f.cat.Err = nil
	delete(f.cat.Entries, "c_CodigoPostal")
	_, err = f.CreateEmisor(ctx, actor, CreateEmisorInput{RFC: "XIQB891116QE4", Nombre: "A", CodigoPostal: "42501"})
	if apperr.As(err).Code != "catalog_unavailable" {
		t.Errorf("CP no cargado: %v", err)
	}
}

func TestGetAndListEmisores(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	if _, err := f.GetEmisor(ctx, "eku9003173c9"); err != nil {
		t.Error(err)
	}
	if _, err := f.GetEmisor(ctx, "XIQB891116QE4"); apperr.As(err).Type != apperr.NotFound {
		t.Errorf("no existe: %v", err)
	}
	items, next, err := f.ListEmisores(ctx, EmisorFilter{Active: ptr(true)}, Page{})
	if err != nil || len(items) != 1 || next != "" {
		t.Errorf("%v %q %v", len(items), next, err)
	}
	if _, _, err := f.ListEmisores(ctx, EmisorFilter{}, Page{Limit: 500}); apperr.As(err).Type != apperr.Validation {
		t.Errorf("limit: %v", err)
	}
	f.emisores.Fail = errors.New("db")
	if _, _, err := f.ListEmisores(ctx, EmisorFilter{}, Page{}); apperr.As(err).Type != apperr.Unavailable {
		t.Errorf("db: %v", err)
	}
}

func decodePatch(t *testing.T, s string) UpdateEmisorInput {
	t.Helper()
	var in UpdateEmisorInput
	if err := json.Unmarshal([]byte(s), &in); err != nil {
		t.Fatal(err)
	}
	return in
}

func TestUpdateEmisor(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	in := decodePatch(t, `{"version":1,"nombre":"ESCUELA KEMPER","regimen_fiscal":"626","series":{"pago":null,"egreso":"NC","traslado_carta_porte":"T"},"registro_patronal":"B5510768108","active":false,"codigo_postal":"50130"}`)
	v, err := f.UpdateEmisor(ctx, actor, "EKU9003173C9", in)
	if err != nil {
		t.Fatal(err)
	}
	if v.Version != 2 || v.Nombre != "ESCUELA KEMPER" || *v.RegimenFiscal != "626" || v.Series.Pago != nil ||
		*v.Series.Egreso != "NC" || *v.Series.TrasladoCartaPorte != "T" || *v.Series.Ingreso != "FA" || v.Active || v.CodigoPostal != "50130" {
		t.Errorf("%+v", v.Emisor)
	}
	rec := f.audit.Last()
	if rec.Action != "emisor.update" || rec.Before.(emisor.Emisor).Version != 1 || rec.After.(emisor.Emisor).Version != 2 {
		t.Errorf("auditoría: %+v", rec)
	}
	// Quitar el régimen con null.
	v, err = f.UpdateEmisor(ctx, actor, "EKU9003173C9", decodePatch(t, `{"version":2,"regimen_fiscal":null}`))
	if err != nil || v.RegimenFiscal != nil {
		t.Errorf("null: %+v %v", v.RegimenFiscal, err)
	}
	// Versión vieja → conflicto sin cambios.
	_, err = f.UpdateEmisor(ctx, actor, "EKU9003173C9", decodePatch(t, `{"version":1,"nombre":"Z"}`))
	if apperr.As(err).Code != "version_conflict" {
		t.Errorf("versión: %v", err)
	}
	if _, err = f.UpdateEmisor(ctx, actor, "EKU9003173C9", decodePatch(t, `{"nombre":"Z"}`)); !slices.Equal(fieldPaths(err), []string{"version"}) {
		t.Errorf("sin versión: %v", err)
	}
	if _, err = f.UpdateEmisor(ctx, actor, "EKU9003173C9", decodePatch(t, `{"version":3,"regimen_fiscal":"612"}`)); !slices.Equal(fieldPaths(err), []string{"regimen_fiscal"}) {
		t.Errorf("régimen de física en moral: %v", err)
	}
	if _, err = f.UpdateEmisor(ctx, actor, "XIQB891116QE4", decodePatch(t, `{"version":1}`)); apperr.As(err).Type != apperr.NotFound {
		t.Errorf("no existe: %v", err)
	}
	var bad UpdateEmisorInput
	if err := json.Unmarshal([]byte(`{"regimen_fiscal":5}`), &bad); err == nil {
		t.Error("Opt debe rechazar tipos incorrectos")
	}
}

func TestUpdateEmisorRace(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	// Otro operador cambia el emisor entre la lectura y la escritura.
	f.emisores.M["EKU9003173C9"] = func() emisor.Emisor { e := f.emisores.M["EKU9003173C9"]; return e }()
	real := f.emisores
	f.Emisores = &racingRepo{MemEmisores: real}
	_, err := f.UpdateEmisor(ctx, actor, "EKU9003173C9", decodePatch(t, `{"version":1,"nombre":"Z"}`))
	if apperr.As(err).Code != "version_conflict" {
		t.Errorf("%v", err)
	}
}

// racingRepo sube la versión guardada justo antes de cada Update.
type racingRepo struct{ *MemEmisores }

func (r *racingRepo) Update(c context.Context, e emisor.Emisor, expected int64) error {
	cur := r.M[e.RFC]
	cur.Version++
	r.M[e.RFC] = cur
	return r.MemEmisores.Update(c, e, expected)
}
