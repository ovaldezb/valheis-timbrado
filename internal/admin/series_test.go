package admin

import (
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

func TestListSeries(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	used := time.Now()
	f.folios.M["EKU9003173C9:FA"] = Folio{RFC: "EKU9003173C9", Serie: "FA", Siguiente: 120, Asignados: 119, UltimoUso: &used}
	f.folios.M["EKU9003173C9:VIEJA"] = Folio{RFC: "EKU9003173C9", Serie: "VIEJA", Siguiente: 9, Asignados: 8}
	items, err := f.ListSeries(ctx, "EKU9003173C9")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]SerieView{}
	for _, s := range items {
		got[s.Serie] = s
	}
	if len(items) != 4 || items[0].Serie != "CP" || got["FA"].Siguiente != 120 || got["CP"].Siguiente != 1 ||
		got["FA"].Tipos[0] != emisor.Ingreso || len(got["VIEJA"].Tipos) != 0 {
		t.Errorf("%+v", items)
	}
	if _, err := f.ListSeries(ctx, "XIQB891116QE4"); err == nil {
		t.Error("no existe")
	}
	f.folios.Fail = errors.New("db")
	if _, err := f.ListSeries(ctx, "EKU9003173C9"); apperr.As(err).Type != apperr.Unavailable {
		t.Error(err)
	}
}

func TestSetFolioInicial(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	fo, err := f.SetFolioInicial(ctx, actor, "EKU9003173C9", "CP", 1500)
	if err != nil || fo.Siguiente != 1500 || f.audit.Last().Action != "serie.set_folio" {
		t.Errorf("%+v %v", fo, err)
	}
	f.folios.M["EKU9003173C9:FA"] = Folio{RFC: "EKU9003173C9", Serie: "FA", Siguiente: 2, Asignados: 1}
	if _, err := f.SetFolioInicial(ctx, actor, "EKU9003173C9", "FA", 10); apperr.As(err).Code != "folios_assigned" {
		t.Errorf("con folios asignados: %v", err)
	}
	if _, err := f.SetFolioInicial(ctx, actor, "EKU9003173C9", "ZZ", 10); apperr.As(err).Type != apperr.NotFound {
		t.Errorf("serie no configurada: %v", err)
	}
	for _, n := range []int64{0, MaxFolio + 1} {
		if _, err := f.SetFolioInicial(ctx, actor, "EKU9003173C9", "CP", n); apperr.As(err).Type != apperr.Validation {
			t.Errorf("%d: %v", n, err)
		}
	}
	if _, err := f.SetFolioInicial(ctx, actor, "XIQB891116QE4", "CP", 1); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
	f.folios.Fail = errors.New("db")
	if _, err := f.SetFolioInicial(ctx, actor, "EKU9003173C9", "CP", 1); apperr.As(err).Type != apperr.Unavailable {
		t.Error(err)
	}
}
