package admin

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

func flete() CreatePlantillaInput {
	var in CreatePlantillaInput
	_ = json.Unmarshal([]byte(`{"clave":"flete","clave_prod_serv":"78101800","clave_unidad":"E48","unidad":"Servicio",
	 "descripcion":"Servicio de transporte de carga","objeto_imp":"02","impuestos":[
	 {"tipo":"traslado","impuesto":"002","tipo_factor":"Tasa","tasa_o_cuota":"0.16"},
	 {"tipo":"retencion","impuesto":"002","tipo_factor":"Tasa","tasa_o_cuota":"0.040000"}]}`), &in)
	return in
}

func TestCreatePlantilla(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	p, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", flete())
	if err != nil {
		t.Fatal(err)
	}
	if p.Impuestos[0].TasaOCuota.String() != "0.160000" || p.Version != 1 || !p.Active {
		t.Errorf("tasa normalizada: %+v", p.Impuestos[0].TasaOCuota)
	}
	if f.audit.Last().Resource != "plantilla/EKU9003173C9/flete" {
		t.Error("auditoría")
	}
	if _, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", flete()); apperr.As(err).Type != apperr.Conflict {
		t.Errorf("duplicada: %v", err)
	}
	if _, err := f.CreatePlantilla(ctx, actor, "XIQB891116QE4", flete()); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
	renta := CreatePlantillaInput{Clave: "renta", ClaveProdServ: "80131500", ClaveUnidad: "E48", Descripcion: "Renta", ObjetoImp: "01"}
	if p, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", renta); err != nil || p.Impuestos == nil {
		t.Errorf("objeto 01 sin impuestos: %v", err)
	}
	exento := CreatePlantillaInput{Clave: "exento", ClaveProdServ: "01010101", ClaveUnidad: "ACT", Descripcion: "x", ObjetoImp: "02",
		Impuestos: []Impuesto{{Tipo: Traslado, Impuesto: "002", TipoFactor: "Exento"}}}
	if _, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", exento); err != nil {
		t.Errorf("exento: %v", err)
	}
}

func dec(s string) *money.Decimal { d := money.MustParse(s); return &d }

func TestPlantillaValidation(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	cases := map[string]struct {
		mut  func(*CreatePlantillaInput)
		want []string
	}{
		"clave":       {func(i *CreatePlantillaInput) { i.Clave = "Flete!" }, []string{"clave"}},
		"catálogos":   {func(i *CreatePlantillaInput) { i.ClaveProdServ, i.ClaveUnidad = "1", "XX" }, []string{"clave_prod_serv", "clave_unidad"}},
		"textos":      {func(i *CreatePlantillaInput) { i.Unidad, i.Descripcion = ptr(""), "" }, []string{"unidad", "descripcion"}},
		"02 vacío":    {func(i *CreatePlantillaInput) { i.Impuestos = nil }, []string{"impuestos"}},
		"01 con imp":  {func(i *CreatePlantillaInput) { i.ObjetoImp = "01" }, []string{"impuestos"}},
		"tipo":        {func(i *CreatePlantillaInput) { i.Impuestos[0].Tipo = "otro" }, []string{"impuestos[0].tipo"}},
		"impuesto":    {func(i *CreatePlantillaInput) { i.Impuestos[0].Impuesto = "009" }, []string{"impuestos[0].impuesto"}},
		"tasa falta":  {func(i *CreatePlantillaInput) { i.Impuestos[0].TasaOCuota = nil }, []string{"impuestos[0].tasa_o_cuota"}},
		"tasa 7 dec":  {func(i *CreatePlantillaInput) { i.Impuestos[0].TasaOCuota = dec("0.1600001") }, []string{"impuestos[0].tasa_o_cuota"}},
		"tasa neg":    {func(i *CreatePlantillaInput) { i.Impuestos[0].TasaOCuota = dec("-0.16") }, []string{"impuestos[0].tasa_o_cuota"}},
		"tasa no sat": {func(i *CreatePlantillaInput) { i.Impuestos[0].TasaOCuota = dec("0.15") }, []string{"impuestos[0].tasa_o_cuota"}},
		"ret exenta": {func(i *CreatePlantillaInput) {
			i.Impuestos[1].TipoFactor, i.Impuestos[1].TasaOCuota = "Exento", nil
		}, []string{"impuestos[1].tipo_factor"}},
		"exento con tasa": {func(i *CreatePlantillaInput) { i.Impuestos[0].TipoFactor = "Exento" }, []string{"impuestos[0].tasa_o_cuota"}},
	}
	for name, c := range cases {
		in := flete()
		c.mut(&in)
		_, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", in)
		if got := fieldPaths(err); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v (%v)", name, got, err)
		}
	}
	f.cat.Err = errors.New("db")
	if _, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", flete()); apperr.As(err).Code != "catalog_unavailable" {
		t.Error(err)
	}
}

func TestPlantillaCatalogErrorsInImpuestos(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	delete(f.cat.Entries, "c_Impuesto")
	if _, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", flete()); apperr.As(err).Code != "catalog_unavailable" {
		t.Error(err)
	}
	f = newFixture()
	f.seedEmisor()
	delete(f.cat.Entries, "c_TipoFactor")
	if _, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", flete()); apperr.As(err).Code != "catalog_unavailable" {
		t.Error(err)
	}
	f = newFixture()
	f.seedEmisor()
	delete(f.cat.Entries, "c_TasaOCuota")
	if _, err := f.CreatePlantilla(ctx, actor, "EKU9003173C9", flete()); apperr.As(err).Code != "catalog_unavailable" {
		t.Error(err)
	}
}

func TestGetListUpdatePlantilla(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	f.CreatePlantilla(ctx, actor, "EKU9003173C9", flete())
	if _, err := f.GetPlantilla(ctx, "EKU9003173C9", "nada"); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
	if items, err := f.ListPlantillas(ctx, "EKU9003173C9"); err != nil || len(items) != 1 {
		t.Error(err)
	}
	if _, err := f.ListPlantillas(ctx, "XIQB891116QE4"); err == nil {
		t.Error("no existe")
	}
	var in UpdatePlantillaInput
	json.Unmarshal([]byte(`{"version":1,"objeto_imp":"01","impuestos":[],"unidad":null,"descripcion":"Flete local",
	  "clave_prod_serv":"84111506","clave_unidad":"ACT","active":false}`), &in)
	p, err := f.UpdatePlantilla(ctx, actor, "EKU9003173C9", "flete", in)
	if err != nil || p.Version != 2 || p.Unidad != nil || p.Active || len(p.Impuestos) != 0 || p.ClaveUnidad != "ACT" {
		t.Errorf("%+v %v", p, err)
	}
	if _, err := f.UpdatePlantilla(ctx, actor, "EKU9003173C9", "flete", in); apperr.As(err).Code != "version_conflict" {
		t.Error(err)
	}
	if _, err := f.UpdatePlantilla(ctx, actor, "EKU9003173C9", "flete", UpdatePlantillaInput{}); err == nil {
		t.Error("sin versión")
	}
	if _, err := f.UpdatePlantilla(ctx, actor, "EKU9003173C9", "nada", UpdatePlantillaInput{Version: ptr(int64(1))}); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
	if _, err := f.UpdatePlantilla(ctx, actor, "EKU9003173C9", "flete", UpdatePlantillaInput{Version: ptr(int64(2)), ObjetoImp: ptr("02")}); err == nil {
		t.Error("02 sin impuestos")
	}
}
