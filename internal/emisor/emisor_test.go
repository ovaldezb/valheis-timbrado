package emisor

import (
	"slices"
	"testing"
	"time"
)

func ptr(s string) *string { return &s }

var now = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

func cert(desde, hasta time.Time) Certificado {
	return Certificado{Numero: "30001000000500003416", ValidoDesde: desde, ValidoHasta: hasta}
}

func completo() Emisor {
	return Emisor{
		RFC: "EKU9003173C9", Active: true, RegimenFiscal: ptr("601"), CodigoPostal: "42501",
		Series: Series{IngresoCartaPorte: ptr("CP"), Ingreso: ptr("FA"), Pago: ptr("RP"),
			Egreso: ptr("NC"), Nomina: ptr("NO"), TrasladoCartaPorte: ptr("T")},
		RegistroPatronal: ptr("B5510768108"),
		Certificados:     []Certificado{cert(now.AddDate(-1, 0, 0), now.AddDate(3, 0, 0))},
	}
}

func TestEvaluarCompleto(t *testing.T) {
	c, adv := completo().Evaluar(now)
	for _, tipo := range Tipos {
		if !c[tipo].Completo || len(c[tipo].Motivos) != 0 {
			t.Errorf("%s: %+v", tipo, c[tipo])
		}
	}
	if len(adv) != 0 {
		t.Errorf("advertencias: %v", adv)
	}
}

func TestEvaluarMotivos(t *testing.T) {
	e := completo()
	e.RegimenFiscal = nil
	e.Series.Pago = nil
	e.Series.Egreso = ptr("")
	e.RegistroPatronal = nil
	e.Active = false
	c, _ := e.Evaluar(now)
	if c[Ingreso].Completo || !slices.Equal(c[Ingreso].Motivos, []string{MotivoInactivo, MotivoSinRegimen}) {
		t.Errorf("ingreso: %+v", c[Ingreso])
	}
	if !slices.Contains(c[Pago].Motivos, MotivoSinSerie) || !slices.Contains(c[Egreso].Motivos, MotivoSinSerie) {
		t.Errorf("series: %+v %+v", c[Pago], c[Egreso])
	}
	// Sin registro patronal la nómina sigue habilitada: los asimilados (TipoContrato 09, 10, 99) no
	// lo usan y el validador lo exige solo con TipoContrato 01 a 08 (D-023).
	if !slices.Equal(c[Nomina].Motivos, []string{MotivoInactivo, MotivoSinRegimen}) {
		t.Errorf("nomina: %+v", c[Nomina])
	}
}

func TestEvaluarCSD(t *testing.T) {
	e := completo()
	e.Certificados = nil
	c, _ := e.Evaluar(now)
	if !slices.Contains(c[Ingreso].Motivos, MotivoSinCSD) {
		t.Errorf("sin csd: %+v", c[Ingreso])
	}
	e.Certificados = []Certificado{cert(now.AddDate(-4, 0, 0), now.AddDate(0, 0, -1))}
	c, _ = e.Evaluar(now)
	if !slices.Contains(c[Ingreso].Motivos, MotivoCSDVencido) {
		t.Errorf("vencido: %+v", c[Ingreso])
	}
	e.Certificados = append(e.Certificados, cert(now.AddDate(-1, 0, 0), now.AddDate(0, 0, 10)))
	c, adv := e.Evaluar(now)
	if !c[Ingreso].Completo || !slices.Equal(adv, []string{AdvertenciaCSDPorVencer}) {
		t.Errorf("por vencer: %+v %v", c[Ingreso], adv)
	}
	e.Certificados = append(e.Certificados, cert(now.AddDate(0, 0, -1), now.AddDate(4, 0, 0)))
	got, _ := e.CertificadoVigente(now)
	if !got.ValidoHasta.Equal(now.AddDate(4, 0, 0)) {
		t.Errorf("debe elegir el que vence más tarde: %v", got.ValidoHasta)
	}
	if (Series{}).Get(TipoDoc("otro")) != nil {
		t.Error("tipo desconocido")
	}
}
